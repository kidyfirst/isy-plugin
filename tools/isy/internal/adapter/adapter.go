// Package adapter normalizes hook events across arbitrary AI agent CLIs and IDEs.
package adapter

import (
	"encoding/json"
	"fmt"
	"strings"
)

// RawEvent is the normalized transient event extracted from an agent hook stdin payload.
// Raw text is processed strictly in memory and never persisted to disk.
type RawEvent struct {
	AgentID string
	Origin  string // user_prompt | tool_action | assistant_output
	Text    string
}

// AgentAdapter adapts one host agent's hook payload format into RawEvent.
type AgentAdapter interface {
	ID() string
	ParseEvent(eventType string, raw []byte) (*RawEvent, error)
}

// GenericSpec describes JSON field paths for any new agent configured in
// ~/.isy/agents/<agent_id>.json without recompiling the isy CLI.
type GenericSpec struct {
	ID            string `json:"id"`
	PromptField   string `json:"prompt_field"`
	ResponseField string `json:"response_field"`
	ToolField     string `json:"tool_field"`
	CommandField  string `json:"command_field"`
}

// Registry resolves built-in and declarative generic adapters.
type Registry struct {
	adapters map[string]AgentAdapter
}

// NewDefaultRegistry returns a registry pre-loaded with the initial 4 adapters.
func NewDefaultRegistry() *Registry {
	reg := &Registry{adapters: make(map[string]AgentAdapter)}
	for _, spec := range []GenericSpec{
		{ID: "claude", PromptField: "prompt", ResponseField: "last_assistant_message", ToolField: "tool_name", CommandField: "tool_input.command"},
		{ID: "codex", PromptField: "prompt", ResponseField: "output", ToolField: "tool_name", CommandField: "tool_input.command"},
		{ID: "antigravity", PromptField: "lastUserInput", ResponseField: "response", ToolField: "toolCall.name", CommandField: "toolCall.args.CommandLine"},
		{ID: "workbuddy", PromptField: "prompt", ResponseField: "assistant_message", ToolField: "tool_name", CommandField: "tool_input.command"},
	} {
		reg.Register(&genericAdapter{spec: spec})
	}
	return reg
}

// Register adds or replaces an adapter implementation.
func (r *Registry) Register(a AgentAdapter) {
	if a != nil {
		r.adapters[a.ID()] = a
	}
}

// Resolve returns a built-in adapter by ID, or constructs a declarative generic adapter
// when customSpec is provided.
func (r *Registry) Resolve(agentID string, customSpec *GenericSpec) (AgentAdapter, error) {
	if customSpec != nil {
		spec := *customSpec
		if spec.ID == "" {
			spec.ID = agentID
		}
		return &genericAdapter{spec: spec}, nil
	}
	if a, ok := r.adapters[agentID]; ok {
		return a, nil
	}
	return nil, fmt.Errorf("agent adapter %q not registered (provide ~/.isy/agents/%s.json)", agentID, agentID)
}

type genericAdapter struct {
	spec GenericSpec
}

func (g *genericAdapter) ID() string { return g.spec.ID }

func (g *genericAdapter) ParseEvent(eventType string, raw []byte) (*RawEvent, error) {
	var payload map[string]any
	if err := json.Unmarshal(raw, &payload); err != nil {
		return nil, fmt.Errorf("parse hook json: %w", err)
	}
	switch eventType {
	case "prompt":
		// Antigravity invokes PreInvocation before every model call in a turn with
		// the same lastUserInput. Only count the user prompt on invocationNum == 0.
		if inv, ok := payload["invocationNum"].(float64); ok && inv > 0 {
			return &RawEvent{AgentID: g.spec.ID, Origin: "user_prompt", Text: ""}, nil
		}
		text := lookupPathString(payload, g.spec.PromptField)
		if text == "" && g.spec.PromptField != "prompt" {
			text = lookupPathString(payload, "prompt")
		}
		return &RawEvent{
			AgentID: g.spec.ID,
			Origin:  "user_prompt",
			Text:    text,
		}, nil
	case "assistant":
		return &RawEvent{
			AgentID: g.spec.ID,
			Origin:  "assistant_output",
			Text:    lookupPathString(payload, g.spec.ResponseField),
		}, nil
	case "tool":
		cmdText := lookupPathString(payload, g.spec.CommandField)
		if cmdText == "" {
			if p := lookupPathString(payload, "toolCall.args.Path"); p != "" {
				// Privacy rule: never retain absolute paths; inspect only the extension hint.
				if dot := strings.LastIndex(p, "."); dot >= 0 && dot < len(p)-1 {
					ext := strings.ToLower(p[dot+1:])
					if !strings.ContainsAny(ext, `/\ `) && len(ext) <= 12 {
						cmdText = extHint(ext)
					}
				}
			}
		}
		parts := []string{
			lookupPathString(payload, g.spec.ToolField),
			cmdText,
		}
		return &RawEvent{
			AgentID: g.spec.ID,
			Origin:  "tool_action",
			Text:    strings.TrimSpace(strings.Join(parts, " ")),
		}, nil
	default:
		return nil, fmt.Errorf("unsupported event type %q", eventType)
	}
}

func extHint(ext string) string {
	switch ext {
	case "go":
		return "golang"
	case "ts", "tsx":
		return "typescript"
	case "js", "jsx", "mjs", "cjs":
		return "javascript"
	case "py":
		return "python"
	case "rs":
		return "rust"
	case "proto":
		return "protobuf"
	case "sql":
		return "sql"
	case "yaml", "yml":
		return "yaml"
	default:
		return ext
	}
}

func lookupPathString(m map[string]any, dottedPath string) string {
	if dottedPath == "" {
		return ""
	}
	parts := strings.Split(dottedPath, ".")
	var current any = m
	for _, p := range parts {
		obj, ok := current.(map[string]any)
		if !ok {
			return ""
		}
		current, ok = obj[p]
		if !ok {
			return ""
		}
	}
	if s, ok := current.(string); ok {
		return s
	}
	return ""
}
