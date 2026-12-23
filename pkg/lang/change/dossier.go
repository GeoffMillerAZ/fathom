package change

import (
	"bytes"
	"cmp"
	"encoding/json"
	"slices"

	"github.com/geoffmilleraz/fathom/pkg/lang/coverage"
)

// dossierSectionBytes is the largest report a section carries.
const dossierSectionBytes = 16 << 20

// DossierFile is one tracked entry of the tree. Skip says why no reader takes
// it, and is empty for a regular file. A Withheld path is counted in each section
// as skipped, path-withheld, and is not written. Provisional.
type DossierFile struct {
	Path     string
	Skip     string
	Withheld bool
}

// DossierInput is the finished report of one verb and what it did with the
// tracked files. A file in neither Skipped nor NotApplicable was read. Unknown
// says why there is no report. Provisional.
type DossierInput struct {
	Name, Schema  string
	Report        []byte
	Unknown       string
	Coverage      []coverage.Record
	Skipped       map[string]string
	NotApplicable map[string]bool
}

type dossierSkip struct {
	Path   string `json:"path"`
	Reason string `json:"reason"`
}

type dossierSection struct {
	Name          string          `json:"name"`
	Schema        string          `json:"schema"`
	Coverage      coverage.Record `json:"coverage"`
	Unknown       string          `json:"unknown,omitempty"`
	Read          []string        `json:"read"`
	Skipped       []dossierSkip   `json:"skipped"`
	NotApplicable []string        `json:"not_applicable"`
}

// ComposeDossier joins the reports into one JSON document with one section per
// input, in input order. Each section counts every file once, and carries its
// report byte for byte less the final newline. It reads nothing. Provisional.
func ComposeDossier(header json.RawMessage, files []DossierFile, inputs []DossierInput) ([]byte, error) {
	files = slices.Clone(files)
	slices.SortFunc(files, func(a, b DossierFile) int { return cmp.Compare(a.Path, b.Path) })
	head, err := json.Marshal(header)
	if err != nil {
		return nil, err
	}
	var out bytes.Buffer
	out.WriteString(`{"schema_version":1,"provenance":`)
	out.Write(head)
	out.WriteString(`,"sections":[`)
	for i, in := range inputs {
		section, report := composeSection(files, in)
		data, err := json.Marshal(section)
		if err != nil {
			return nil, err
		}
		if i > 0 {
			out.WriteByte(',')
		}
		out.WriteByte('\n')
		out.Write(data[:len(data)-1])
		out.WriteString(`,"report":`)
		out.Write(report)
		out.WriteByte('}')
	}
	out.WriteString("\n]}\n")
	return out.Bytes(), nil
}

func composeSection(files []DossierFile, in DossierInput) (dossierSection, []byte) {
	report := bytes.TrimSuffix(in.Report, []byte("\n"))
	switch {
	case in.Unknown != "":
	case len(in.Report) > dossierSectionBytes:
		in.Unknown = "section-byte-limit"
	case !json.Valid(report):
		in.Unknown = "report-not-json"
	}
	section := dossierSection{Name: in.Name, Schema: in.Schema, Unknown: in.Unknown,
		Read: []string{}, Skipped: []dossierSkip{}, NotApplicable: []string{}}
	whole := coverage.Record{Scope: coverage.ScopeTree, Family: coverage.Family(in.Name), State: coverage.Vouched, Grounds: []coverage.Code{}}
	meet := func(grounds ...coverage.Code) {
		next := whole
		next.Grounds = grounds
		whole = coverage.MeetCoverage(whole, next)
	}
	meet()
	for _, record := range in.Coverage {
		// The families of the readers differ: the section speaks for its own.
		record.Family = whole.Family
		whole = coverage.MeetCoverage(whole, record)
	}
	if in.Unknown != "" {
		meet(coverage.CodeUnrecognized)
		report = []byte("null")
	}
	for _, f := range files {
		reason := cmp.Or(f.Skip, in.Unknown, in.Skipped[f.Path])
		name := f.Path
		if f.Withheld {
			name, reason = "", "path-withheld"
		}
		switch {
		case reason != "":
			section.Skipped = append(section.Skipped, dossierSkip{name, reason})
			meet(skipCode(reason))
		case in.NotApplicable[f.Path]:
			section.NotApplicable = append(section.NotApplicable, f.Path)
		default:
			section.Read = append(section.Read, f.Path)
		}
	}
	section.Coverage = whole
	return section, report
}

// skipCode is the ground of a skip reason. A reason with no code of its own
// reads unrecognized, the weakest.
func skipCode(reason string) coverage.Code {
	switch reason {
	case "binary":
		return coverage.CodeBinary
	case "generated":
		return coverage.CodeGenerated
	case "oversize", "file-byte-limit":
		return coverage.CodeOversize
	case "byte-limit", "file-limit", "inventory-limit":
		return coverage.CodeReadLimit
	case "busy":
		return coverage.CodeBusy
	case "not-linked":
		return coverage.CodeNotLinked
	case "read-deadline", "time-limit":
		return coverage.CodeReadDeadline
	}
	return coverage.CodeUnrecognized
}
