//go:build ignore

// Run with go test /absolute/path/to/kitpaths_test.go from the sibling Kit.
// Packet tests only. No installed provider is used. A selected effort field
// never establishes which effort a remote service actually delivered.
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/geoffmilleraz/agentic-kit/foundations/llmclient"
	"github.com/geoffmilleraz/agentic-kit/foundations/llmclient/anthropic"
	"github.com/geoffmilleraz/agentic-kit/foundations/llmclient/claudecli"
	"github.com/geoffmilleraz/agentic-kit/foundations/llmclient/codexcli"
	"github.com/geoffmilleraz/agentic-kit/foundations/llmclient/openai"
)

const codexModel = "gpt-6.3-astra"
const claudeModel = "claude-sonnet-5-6"
const payload = "fixture-318"

func TestMain(m *testing.M) {
	// Only this test executable can be a CLI endpoint. Reject key forwarding.
	if len(os.Args) < 2 || (os.Args[1] != "exec" && os.Args[1] != "-p") {
		// This standalone test binary exercises two clients that intentionally
		// inherit most of their parent's environment. Start their parent
		// empty, preserving only the directory reserved for test scratch.
		// Never clear the endpoint's environment before the checks below.
		scratch := os.TempDir()
		os.Clearenv()
		if err := os.Setenv("TMPDIR", scratch); err != nil {
			panic(err)
		}
		os.Exit(m.Run())
	}
	for _, k := range []string{"ANTHROPIC_API_KEY", "OPENAI_API_KEY", "CODEX_API_KEY", "ANTHROPIC_AUTH_TOKEN"} {
		if _, ok := os.LookupEnv(k); ok {
			os.Exit(41)
		}
	}
	field := func(name string) string {
		for i, v := range os.Args {
			if v == name && i+1 < len(os.Args) {
				return os.Args[i+1]
			}
		}
		return "#missing"
	}
	body, err := io.ReadAll(os.Stdin)
	if err != nil || strings.TrimSpace(string(body)) != payload {
		os.Exit(42)
	}
	write := func(v any) {
		if json.NewEncoder(os.Stdout).Encode(v) != nil {
			os.Exit(13)
		}
	}
	usage := map[string]int{"input_tokens": 7, "output_tokens": 2}
	if os.Args[1] == "exec" {
		if field("-m") != codexModel || field("-s") != "read-only" || !strings.Contains(strings.Join(os.Args, " "), "model_reasoning_effort=\"xhigh\"") {
			os.Exit(43)
		}
		write(map[string]any{"type": "item.completed", "item": map[string]string{"id": "i1", "type": "agent_message", "text": "response"}})
		write(map[string]any{"type": "turn.completed", "usage": usage})
	} else {
		if field("--model") != claudeModel || field("--effort") != "high" || field("--tools") != "" {
			os.Exit(44)
		}
		write(map[string]any{"type": "result", "subtype": "success", "result": "response", "session_id": "fixture-session", "usage": usage, "modelUsage": map[string]any{claudeModel: usage}, "stop_reason": "end_turn"})
	}
	os.Exit(0)
}

type endpoint func(*http.Request) (*http.Response, error)

func (f endpoint) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }

type completer interface {
	Complete(context.Context, llmclient.Request) (llmclient.Response, error)
}

func trial(t *testing.T, c completer, model, effort, served string) {
	t.Helper()
	resp, err := c.Complete(context.Background(), llmclient.Request{Model: model, Effort: effort, Prompt: payload, MaxTokens: 32})
	if err != nil || resp.Text != "response" || resp.ServedModel != served || resp.Usage.InputTokens != 7 || resp.Usage.OutputTokens != 2 {
		t.Fatalf("unexpected simulated response: %+v %v", resp, err)
	}
	// Missing delivered identity is recorded as missing instead of using the requested model.
	t.Logf("simulated route input=%d output=%d served=%q", resp.Usage.InputTokens, resp.Usage.OutputTokens, resp.ServedModel)
}

func TestSubscriptions(t *testing.T) {
	for _, entry := range os.Environ() {
		if !strings.HasPrefix(entry, "TMPDIR=") {
			t.Fatal("fixture parent inherited ambient state")
		}
	}
	bin, err := os.Executable()
	if err != nil || bin == "" {
		t.Fatalf("cannot select fixture executable: %v", err)
	}
	for _, k := range []string{"HOME", "TMPDIR", "CODEX_HOME", "CLAUDE_CONFIG_DIR"} {
		t.Setenv(k, t.TempDir())
	}
	t.Setenv("CODEX_API_KEY", "fake-for-transport-test")
	t.Setenv("ANTHROPIC_API_KEY", "fake-for-transport-test")
	t.Run("codexcli", func(t *testing.T) {
		c, err := codexcli.NewSubscriptionOnly(codexcli.Config{Bin: bin, CodexHome: t.TempDir(), ScratchDir: t.TempDir(), Timeout: 15 * time.Second})
		if err != nil {
			t.Fatal(err)
		}
		trial(t, c, codexModel, "xhigh", "")
	})
	t.Run("claudecli", func(t *testing.T) {
		t.Setenv("ANTHROPIC_AUTH_TOKEN", "fake-for-transport-test")
		c, err := claudecli.New(claudecli.Config{Bin: bin, Dir: t.TempDir(), OmitAPIKeys: true, Timeout: 15 * time.Second})
		if err != nil {
			t.Fatal(err)
		}
		trial(t, c, claudeModel, "high", "")
	})
}

func TestAPIPackets(t *testing.T) {
	for _, isOpenAI := range []bool{true, false} {
		name, model, effort, route, knob, header, want := "anthropic", claudeModel, "high", "/v1/messages", "output_config", "x-api-key", "offline"
		if isOpenAI {
			name, model, effort, route, knob, header, want = "openai", codexModel, "xhigh", "/v1/responses", "reasoning", "Authorization", "Bearer offline"
		}
		t.Run(name, func(t *testing.T) {
			calls := 0
			client := &http.Client{Transport: endpoint(func(req *http.Request) (*http.Response, error) {
				calls++
				if req.URL.String() != "https://fixture.invalid"+route || req.Method != "POST" || req.Header.Get(header) != want {
					return nil, fmt.Errorf("wrong deployment")
				}
				var body map[string]any
				if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
					return nil, err
				}
				field, _ := body[knob].(map[string]any)
				if field["effort"] != effort || body["model"] != model {
					return nil, fmt.Errorf("wrong model or effort")
				}
				resp := map[string]any{"model": model, "id": "fixture", "usage": map[string]int{"input_tokens": 7, "output_tokens": 2}}
				if isOpenAI {
					resp["status"] = "completed"
					resp["output"] = []any{map[string]any{"type": "message", "role": "assistant", "content": []any{map[string]string{"type": "output_text", "text": "response"}}}}
				} else {
					resp["stop_reason"] = "end_turn"
					resp["content"] = []any{map[string]string{"type": "text", "text": "response"}}
				}
				wire, err := json.Marshal(resp)
				if err != nil {
					return nil, err
				}
				return &http.Response{StatusCode: 200, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(string(wire)))}, nil
			})}
			var c completer
			var err error
			if isOpenAI {
				c, err = openai.New(openai.Config{BaseURL: "https://fixture.invalid/v1", APIKey: "offline", UseResponses: true, HTTPClient: client})
			} else {
				c, err = anthropic.New(anthropic.Config{BaseURL: "https://fixture.invalid", APIKey: "offline", HTTPClient: client})
			}
			if err != nil {
				t.Fatal(err)
			}
			trial(t, c, model, effort, model)
			if calls != 1 {
				t.Fatalf("%d simulated API calls", calls)
			}
		})
	}
}
