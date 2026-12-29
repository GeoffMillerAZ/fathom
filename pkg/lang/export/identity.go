package export

import (
	"bytes"
	"encoding/json"
	"errors"
)

// IdentifyDocument adds the schema name and stability tier to a native JSON
// object without re-encoding its fields. The input may be compact or indented
// with two spaces. It must not already carry either field at the top level.
// Foreign interchange formats and headerless streams do not use this function.
func IdentifyDocument(doc []byte, schema, tier string) ([]byte, error) {
	if schema == "" || (tier != "stable" && tier != "provisional" && tier != "experimental") {
		return nil, errors.New("missing schema name or invalid stability tier")
	}
	obj := bytes.TrimSpace(doc)
	var fields struct{ Schema, Tier json.RawMessage }
	if len(obj) < 2 || obj[0] != '{' || json.Unmarshal(obj, &fields) != nil {
		return nil, errors.New("expected one JSON object")
	}
	if fields.Schema != nil || fields.Tier != nil {
		return nil, errors.New("document already contains schema or tier")
	}
	id := struct {
		Schema string `json:"schema"`
		Tier   string `json:"tier"`
	}{schema, tier}
	var encoded []byte
	var err error
	if bytes.HasPrefix(obj, []byte("{\n")) {
		encoded, err = json.MarshalIndent(id, "", "  ")
	} else {
		encoded, err = json.Marshal(id)
	}
	if err != nil {
		return nil, err
	}
	end := len(bytes.TrimRight(doc, " \n\r\t")) - 1
	head := bytes.TrimRight(doc[:end], " \n\r\t")
	out := make([]byte, 0, len(doc)+len(encoded))
	out = append(out, head...)
	if head[len(head)-1] != '{' {
		out = append(out, ',')
	}
	out = append(out, encoded[1:]...)
	return append(out, doc[end+1:]...), nil
}
