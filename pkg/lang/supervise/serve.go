package supervise

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"maps"
	"slices"
	"unicode/utf8"

	"github.com/geoffmilleraz/fathom/pkg/lang"
)

// This file serves verbs as JSON-RPC 2.0, one JSON object per line. Provisional. The verbs are the caller's:
// this package carries the protocol and the tree digest every request must name.

// maxRequestBytes is the longest request line. A longer one ends the session.
const maxRequestBytes = 1 << 20

// describeMethod is the built-in method. It needs no tree and is how a client learns the digest.
const describeMethod = "describe"

// ServeAnswer is what a verb printed: its exit status, its standard output and the typed reason of a failure.
type ServeAnswer struct {
	Exit   int
	Output []byte
	Error  string
}

// ServeMethod answers one verb from its arguments. A *ServeRefusal or any other error is invalid params.
type ServeMethod func(ctx context.Context, args []string) (ServeAnswer, error)

// ServeRefusal is arguments a method will not run, with a typed reason.
type ServeRefusal struct{ Reason string }

func (r *ServeRefusal) Error() string { return "refused: " + r.Reason }

// ServeOptions is one session: the base tree it opens, the tool table describe returns and the verbs.
type ServeOptions struct {
	Tree    fs.FS
	Tools   []byte
	Methods map[string]ServeMethod
}

type serveRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params"`
}

type serveResponse struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Result  any             `json:"result,omitempty"`
	Error   *serveError     `json:"error,omitempty"`
}

type serveError struct {
	Code    int             `json:"code"`
	Message string          `json:"message"`
	Data    *serveErrorData `json:"data,omitempty"`
}

type serveErrorData struct {
	Reason string `json:"reason"`
	// Argument names the tool argument that was missing, unknown or of the wrong shape.
	Argument string `json:"argument,omitempty"`
}

type serveResult struct {
	Tree   string `json:"tree"`
	Exit   int    `json:"exit"`
	Output string `json:"output"`
	Error  string `json:"error,omitempty"`
}

type serveOverlay struct {
	Tree string `json:"tree"`
}

type serveDescription struct {
	Tree    string          `json:"tree"`
	Methods []string        `json:"methods"`
	Tools   json.RawMessage `json:"tools,omitempty"`
}

func refused(reason string) *serveError {
	return &serveError{Code: -32001, Message: "request refused", Data: &serveErrorData{Reason: reason}}
}

func invalidParams(reason string) *serveError {
	return &serveError{Code: -32602, Message: "invalid params", Data: &serveErrorData{Reason: reason}}
}

// ServeStdio digests o.Tree, then answers one request per line of in until it ends. Requests run one at a time.
// A request that does not name that digest is refused, and so is one for which the tree no longer has it, before
// or after the verb ran. The tree is not copied: a change that is undone while a verb runs is not seen.
// Notifications get no response and run nothing.
//
// The built-in overlay method applies OverlayChanges to the tree it names and returns the digest of the result,
// which later requests of this session may name (OverlayTree).
func ServeStdio(ctx context.Context, in io.Reader, out io.Writer, o ServeOptions) error {
	base, err := lang.DigestTree(o.Tree)
	if err != nil {
		return err
	}
	overlays := &overlaySet{trees: map[string]fs.FS{}}
	return serveLines(ctx, in, out, func(req serveRequest) (any, *serveError) { return o.answer(ctx, base, overlays, req) })
}

// serveLines answers each request line of in with handle until in ends.
func serveLines(ctx context.Context, in io.Reader, out io.Writer, handle func(serveRequest) (any, *serveError)) error {
	lines := bufio.NewScanner(in)
	lines.Buffer(make([]byte, 0, 64<<10), maxRequestBytes+2) // allow a trailing CRLF
	enc := json.NewEncoder(out)
	enc.SetEscapeHTML(false) // the tool table is returned as written
	tooLong := func() error {
		// We have no complete request from which to recover an ID. Do not
		// dispatch the remaining bytes as the start of a new request.
		if err := enc.Encode(serveResponse{JSONRPC: "2.0", Error: &serveError{Code: -32600, Message: "invalid request"}}); err != nil {
			return err
		}
		return bufio.ErrTooLong
	}
	for lines.Scan() {
		if err := ctx.Err(); err != nil {
			return err
		}
		if len(lines.Bytes()) > maxRequestBytes {
			return tooLong()
		}
		line := bytes.TrimSpace(lines.Bytes())
		if len(line) == 0 {
			continue
		}
		res := serveResponse{JSONRPC: "2.0"}
		var req serveRequest
		switch {
		case !json.Valid(line):
			res.Error = &serveError{Code: -32700, Message: "parse error"}
		case json.Unmarshal(line, &req) != nil || req.JSONRPC != "2.0" || req.Method == "":
			res.Error = &serveError{Code: -32600, Message: "invalid request"}
		case req.ID == nil:
			continue
		default:
			res.ID = req.ID
			res.Result, res.Error = handle(req)
		}
		if err := enc.Encode(res); err != nil {
			return err
		}
	}
	if errors.Is(lines.Err(), bufio.ErrTooLong) {
		return tooLong()
	}
	return lines.Err()
}

func (o ServeOptions) answer(ctx context.Context, base string, overlays *overlaySet, req serveRequest) (any, *serveError) {
	if req.Method == describeMethod {
		methods := append(slices.Collect(maps.Keys(o.Methods)), describeMethod)
		if overlays != nil {
			methods = append(methods, overlayMethod)
		}
		slices.Sort(methods)
		return serveDescription{base, methods, o.Tools}, nil
	}
	method, ok := o.Methods[req.Method]
	overlaying := overlays != nil && req.Method == overlayMethod
	if !ok && !overlaying {
		return nil, &serveError{Code: -32601, Message: "method not found"}
	}
	var params struct {
		Tree string   `json:"tree"`
		Args []string `json:"args"`
		OverlayChanges
	}
	if len(req.Params) != 0 {
		dec := json.NewDecoder(bytes.NewReader(req.Params))
		dec.DisallowUnknownFields()
		if dec.Decode(&params) != nil {
			return nil, invalidParams("malformed")
		}
	}
	c := params.OverlayChanges
	changes := c.Files != nil || c.Delete != nil || c.Diff != ""
	if overlaying && params.Args != nil || !overlaying && changes {
		return nil, invalidParams("malformed")
	}
	var tree fs.FS
	if overlays != nil {
		tree = overlays.trees[params.Tree]
	}
	if params.Tree != base && tree == nil {
		return nil, refused("unknown_tree")
	}
	unchanged := func() bool {
		now, err := lang.DigestTree(o.Tree)
		return err == nil && now == base
	}
	if !unchanged() {
		return nil, refused("tree_changed")
	}
	if overlaying {
		if tree == nil {
			tree = o.Tree
		}
		next, err := ApplyOverlay(tree, c)
		if err != nil {
			return nil, overlayError(err)
		}
		digest, err := lang.DigestTree(next)
		if !unchanged() {
			return nil, refused("tree_changed")
		}
		if err != nil {
			return nil, overlayError(err)
		}
		if digest != base && !overlays.keep(digest, next) {
			return nil, refused("overlay-limit")
		}
		return serveOverlay{digest}, nil
	}
	if tree != nil {
		ctx = context.WithValue(ctx, overlayKey{}, tree)
	}
	got, err := method(ctx, params.Args)
	if !unchanged() {
		return nil, refused("tree_changed")
	}
	var refusal *ServeRefusal
	switch {
	case errors.As(err, &refusal):
		return nil, invalidParams(refusal.Reason)
	case err != nil:
		return nil, invalidParams("usage")
	case !utf8.Valid(got.Output):
		return nil, &serveError{Code: -32603, Message: "internal error", Data: &serveErrorData{Reason: "output_not_utf8"}}
	}
	return serveResult{params.Tree, got.Exit, string(got.Output), got.Error}, nil
}
