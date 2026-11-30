package agent

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/nsgo-dev/nsgo/automation"
	"github.com/nsgo-dev/nsgo/core"
)

// ToolDef describes one JSON Schema tool definition suitable for LLM function
// calling APIs and MCP servers.
type ToolDef struct {
	Name        string          `json:"name"`
	Description string          `json:"description"`
	InputSchema json.RawMessage `json:"inputSchema"`
}

var (
	snapshotSchema = json.RawMessage(`{"type":"object","properties":{},"additionalProperties":false}`)
	querySchema    = json.RawMessage(`{"type":"object","properties":{"text":{"type":"string","description":"Substring to match component labels, sections or item labels"},"kind":{"type":"string","description":"Component kind such as input, select, switch, button, dialog"},"within":{"type":"string","description":"Component ref or label whose items to list"},"from":{"type":"integer","minimum":0,"description":"Skip this many results, to read the next page"},"limit":{"type":"integer","minimum":1,"description":"Page size; 50 by default"}},"additionalProperties":false}`)
	actSchema      = json.RawMessage(`{"type":"object","required":["steps"],"properties":{"steps":{"type":"array","items":{"type":"object","required":["ref","action"],"properties":{"ref":{"type":"string","description":"Component ref ID, label, a path naming the place first ('Billing > Auto renew', 'dialog > Save') or kind"},"action":{"type":"string","description":"An action from the snapshot (setValue, setChecked, press, ...), a verb (open, close, toggle, select, clear, next, previous, first, last, increment, decrement, reset), or expect, which checks the value in args ([value] or [key, value]) without changing it"},"args":{"type":"array","description":"Positional arguments for the action"}},"additionalProperties":false}}},"additionalProperties":false}`)
)

// Tools returns JSON Schema tool definitions for Snapshot, Query and Act.
func (b *Bridge) Tools() []ToolDef {
	return []ToolDef{
		{
			Name:        "ui_snapshot",
			Description: "List visible semantic UI components (at most 100, then a \"more\" entry), their state, items, pending, error, disabled and confirmation notices, and available actions.",
			InputSchema: snapshotSchema,
		},
		{
			Name:        "ui_query",
			Description: "Search UI components by text or kind, including those off page or that left, or paginate items within a picker/list component.",
			InputSchema: querySchema,
		},
		{
			Name:        "ui_act",
			Description: "Run one or more semantic UI actions in order, stopping on the first failure, refusal or change that did not take; earlier steps stay applied.",
			InputSchema: actSchema,
		},
	}
}

// CallTool dispatches a JSON tool call ("ui_snapshot", "ui_query", "ui_act", or
// short names "snapshot", "query", "act") to the bridge.
func (b *Bridge) CallTool(ctx context.Context, name string, args json.RawMessage) (any, error) {
	switch name {
	case "ui_snapshot", "snapshot":
		return b.Snapshot(), nil
	case "ui_query", "query":
		var q QueryParams
		if len(args) > 0 {
			if err := json.Unmarshal(args, &q); err != nil {
				return nil, fmt.Errorf("agent: invalid query arguments: %w", err)
			}
		}
		return b.Query(q), nil
	case "ui_act", "act":
		var req struct {
			Steps []Step `json:"steps"`
		}
		if err := json.Unmarshal(args, &req); err != nil {
			return nil, fmt.Errorf("agent: invalid act arguments: %w", err)
		}
		return b.Act(ctx, req.Steps), nil
	default:
		return nil, fmt.Errorf("agent: unknown tool %q", name)
	}
}

// RegisterMCP exposes ui_snapshot, ui_query and ui_act through NSGo's
// automation package so `nsgo mcp` clients can operate semantic components.
func (b *Bridge) RegisterMCP(cx *core.Scope) error {
	for _, def := range b.Tools() {
		name := def.Name
		err := automation.Register(cx, automation.Tool{
			Name:        name,
			Description: def.Description,
			InputSchema: def.InputSchema,
			Handler: func(ctx context.Context, args json.RawMessage) (any, error) {
				return b.CallTool(ctx, name, args)
			},
		})
		if err != nil {
			return err
		}
	}
	return nil
}
