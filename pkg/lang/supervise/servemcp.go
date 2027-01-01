package supervise

import (
	"context"
	"encoding/json"
	"io"
	"maps"
	"regexp"
	"slices"

	"github.com/geoffmilleraz/fathom/pkg/lang"
)

// This file is the MCP mode of serve: initialize, ping, tools/list and tools/call over stdio. Provisional. It opens
// no socket. The tools are those of ServeOptions.Tools and each call runs through the same dispatcher as ServeStdio.

// mcpVersions are the protocol revisions initialize echoes. Any other request gets the first.
var mcpVersions = []string{"2025-06-18", "2025-03-26", "2024-11-05"}

// toolNotServed is the typed reason of a tool in the table whose command is not one of the session's methods.
const toolNotServed = "tool_not_served"

var mcpPlaceholder = regexp.MustCompile(`^\{([a-z_]+)\}$`)

type mcpTool struct {
	Name        string
	Description string
	InputSchema json.RawMessage
	command     []string
}

type mcpListedTool struct {
	Name        string          `json:"name"`
	Description string          `json:"description"`
	InputSchema json.RawMessage `json:"inputSchema"`
}

type mcpContent struct {
	Type string `json:"type"`
	Text string `json:"text"`
}

type mcpCallResult struct {
	Content []mcpContent `json:"content"`
	IsError bool         `json:"isError"`
}

func parseMCPTools(table []byte) ([]mcpTool, error) {
	var doc struct {
		Tools []struct {
			Name        string          `json:"name"`
			Description string          `json:"description"`
			InputSchema json.RawMessage `json:"input_schema"`
			Command     []string        `json:"command"`
		} `json:"tools"`
	}
	if err := json.Unmarshal(table, &doc); err != nil {
		return nil, err
	}
	tools := make([]mcpTool, len(doc.Tools))
	for i, t := range doc.Tools {
		tools[i] = mcpTool{t.Name, t.Description, t.InputSchema, t.Command}
	}
	return tools, nil
}

// serves reports whether a tool's command is one of the session's methods.
func (o ServeOptions) serves(t mcpTool) bool {
	return len(t.command) >= 2 && t.command[0] == "fathom-lang" && o.Methods[t.command[1]] != nil
}

// servedTools are the tools the session can run, in the table's order.
func (o ServeOptions) servedTools(tools []mcpTool) []mcpTool {
	return slices.DeleteFunc(slices.Clone(tools), func(t mcpTool) bool { return !o.serves(t) })
}

// ServeMCP digests o.Tree, then answers MCP requests on in until it ends. The tool list is the tools of o.Tools it can run, in their order.
// A tool call runs the method its command names, on the session's tree, with the refusals of ServeStdio. Its first
// content is the verb's output, and a failed verb adds its typed reason.
func ServeMCP(ctx context.Context, in io.Reader, out io.Writer, o ServeOptions) error {
	tools, err := parseMCPTools(o.Tools)
	if err != nil {
		return err
	}
	base, err := lang.DigestTree(o.Tree)
	if err != nil {
		return err
	}
	return serveLines(ctx, in, out, func(req serveRequest) (any, *serveError) {
		switch req.Method {
		case "initialize":
			var params struct {
				ProtocolVersion string `json:"protocolVersion"`
			}
			if len(req.Params) != 0 && json.Unmarshal(req.Params, &params) != nil {
				return nil, invalidParams("malformed")
			}
			version := mcpVersions[0]
			if slices.Contains(mcpVersions, params.ProtocolVersion) {
				version = params.ProtocolVersion
			}
			return map[string]any{
				"protocolVersion": version,
				"capabilities":    map[string]any{"tools": map[string]any{}},
				"serverInfo":      map[string]any{"name": "fathom-lang", "version": "provisional"},
			}, nil
		case "ping":
			return struct{}{}, nil
		case "tools/list":
			listed := []mcpListedTool{}
			for _, t := range o.servedTools(tools) {
				listed = append(listed, mcpListedTool{t.Name, t.Description, t.InputSchema})
			}
			return map[string]any{"tools": listed}, nil
		case "tools/call":
			return o.call(ctx, base, tools, req.Params)
		}
		return nil, &serveError{Code: -32601, Message: "method not found"}
	})
}

func (o ServeOptions) call(ctx context.Context, base string, tools []mcpTool, raw json.RawMessage) (any, *serveError) {
	var params struct {
		Name      string                     `json:"name"`
		Arguments map[string]json.RawMessage `json:"arguments"`
	}
	if json.Unmarshal(raw, &params) != nil {
		return nil, invalidParams("malformed")
	}
	i := slices.IndexFunc(tools, func(t mcpTool) bool { return t.Name == params.Name })
	if i < 0 {
		return nil, invalidParams("unknown_tool")
	}
	command := tools[i].command
	if !o.serves(tools[i]) {
		return mcpCallResult{[]mcpContent{{"text", toolNotServed}}, true}, nil
	}
	args, wrong := expandArgs(command[2:], params.Arguments)
	if wrong != "" {
		refusal := invalidParams("arguments")
		refusal.Data.Argument = wrong
		return nil, refusal
	}
	encoded, err := json.Marshal(map[string]any{"tree": base, "args": args})
	if err != nil {
		return nil, invalidParams("malformed")
	}
	got, refusal := o.answer(ctx, base, nil, serveRequest{Method: command[1], Params: encoded})
	if refusal != nil {
		return nil, refusal
	}
	answer := got.(serveResult)
	result := mcpCallResult{Content: []mcpContent{{"text", answer.Output}}, IsError: answer.Exit != 0}
	if answer.Error != "" {
		result.Content = append(result.Content, mcpContent{"text", answer.Error})
	}
	return result, nil
}

// expandArgs fills a command template. An element that is exactly {name} becomes that argument: one value for a
// string, one per item for an array. Every placeholder needs a non-empty value and every argument a placeholder.
// The second result names the first argument that breaks this, or is "".
func expandArgs(template []string, given map[string]json.RawMessage) ([]string, string) {
	var args, used []string
	for _, element := range template {
		m := mcpPlaceholder.FindStringSubmatch(element)
		if m == nil {
			args = append(args, element)
			continue
		}
		raw, ok := given[m[1]]
		if !ok {
			return nil, m[1]
		}
		used = append(used, m[1])
		var one string
		var many []string
		switch {
		case json.Unmarshal(raw, &one) == nil:
			many = []string{one}
		case json.Unmarshal(raw, &many) != nil:
			return nil, m[1]
		}
		if len(many) == 0 || slices.Contains(many, "") {
			return nil, m[1]
		}
		args = append(args, many...)
	}
	for _, name := range slices.Sorted(maps.Keys(given)) {
		if !slices.Contains(used, name) {
			return nil, name
		}
	}
	return args, ""
}
