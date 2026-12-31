package adapter_test

import (
	"testing"

	"github.com/atreus-go/tools/isy/internal/adapter"
)

func TestAdapterRegistrySupportsBuiltinAndGeneric(t *testing.T) {
	reg := adapter.NewDefaultRegistry()

	for _, id := range []string{"claude", "codex", "antigravity", "workbuddy"} {
		a, err := reg.Resolve(id, nil)
		if err != nil {
			t.Fatalf("expected built-in adapter %q, got error: %v", id, err)
		}
		if a.ID() != id {
			t.Fatalf("expected id %q, got %q", id, a.ID())
		}
	}

	genericSpec := &adapter.GenericSpec{
		ID:            "gemini-cli",
		PromptField:   "prompt",
		ResponseField: "output",
		ToolField:     "toolName",
		CommandField:  "args.cmd",
	}
	ga, err := reg.Resolve("gemini-cli", genericSpec)
	if err != nil {
		t.Fatalf("expected generic adapter resolution, got %v", err)
	}
	ev, err := ga.ParseEvent("prompt", []byte(`{"prompt":"help me debug k8s and golang"}`))
	if err != nil {
		t.Fatalf("ParseEvent failed: %v", err)
	}
	if ev.Origin != "user_prompt" || ev.Text != "help me debug k8s and golang" {
		t.Fatalf("unexpected event: %+v", ev)
	}
}

func TestAntigravityHookPayloadContract(t *testing.T) {
	reg := adapter.NewDefaultRegistry()
	a, err := reg.Resolve("antigravity", nil)
	if err != nil {
		t.Fatalf("resolve antigravity: %v", err)
	}

	// PreInvocation on invocationNum == 0 extracts lastUserInput.
	evPrompt, err := a.ParseEvent("prompt", []byte(`{"invocationNum":0,"lastUserInput":"帮我写一个 go grpc 微服务"}`))
	if err != nil || evPrompt.Origin != "user_prompt" || evPrompt.Text != "帮我写一个 go grpc 微服务" {
		t.Fatalf("unexpected prompt event: %+v err=%v", evPrompt, err)
	}

	// Follow-up PreInvocation in the same turn is skipped to avoid double-counting.
	evFollowup, err := a.ParseEvent("prompt", []byte(`{"invocationNum":2,"lastUserInput":"帮我写一个 go grpc 微服务"}`))
	if err != nil || evFollowup.Text != "" {
		t.Fatalf("expected follow-up prompt to be empty, got %+v err=%v", evFollowup, err)
	}

	// PostToolUse extracts toolCall.name and toolCall.args.CommandLine.
	evTool, err := a.ParseEvent("tool", []byte(`{"toolCall":{"name":"run_command","args":{"CommandLine":"go test -race ./..."}}}`))
	if err != nil || evTool.Origin != "tool_action" || evTool.Text != "run_command go test -race ./..." {
		t.Fatalf("unexpected tool event: %+v err=%v", evTool, err)
	}

	// PostToolUse on edit_file maps extension only (never persists full path).
	evEdit, err := a.ParseEvent("tool", []byte(`{"toolCall":{"name":"edit_file","args":{"Path":"/secret/project/main.tsx"}}}`))
	if err != nil || evEdit.Text != "edit_file typescript" {
		t.Fatalf("unexpected edit tool event: %+v err=%v", evEdit, err)
	}
}
