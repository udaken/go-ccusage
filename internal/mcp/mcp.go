// Package mcp implements a minimal MCP (Model Context Protocol) server over
// stdio that exposes ccusage usage tools (daily, monthly, session, blocks).
//
// The protocol is JSON-RPC 2.0 newline-delimited on stdio. This implementation
// handles the subset needed by Claude Desktop / Code to list and call tools.
package mcp

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"time"

	"github.com/udaken/go-ccusage/internal/aggregate"
	"github.com/udaken/go-ccusage/internal/blocks"
	"github.com/udaken/go-ccusage/internal/dateutil"
	"github.com/udaken/go-ccusage/internal/loader"
	"github.com/udaken/go-ccusage/internal/pricing"
	"github.com/udaken/go-ccusage/internal/types"
)

// ServerName / ServerVersion are advertised during initialize.
const (
	ServerName    = "go-ccusage"
	ServerVersion = "0.1.0"
)

// ServeStdio runs the MCP server on stdin/stdout until EOF.
func ServeStdio() error {
	return serve(os.Stdin, os.Stdout)
}

func serve(in io.Reader, out io.Writer) error {
	r := bufio.NewReader(in)
	enc := json.NewEncoder(out)
	for {
		line, err := r.ReadBytes('\n')
		if err != nil {
			if err == io.EOF {
				return nil
			}
			return err
		}
		if len(line) == 0 {
			continue
		}
		var req rpcRequest
		if err := json.Unmarshal(line, &req); err != nil {
			continue
		}
		resp := handle(req)
		if resp == nil {
			continue // notification
		}
		if err := enc.Encode(resp); err != nil {
			return err
		}
	}
}

type rpcRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

type rpcResponse struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Result  any             `json:"result,omitempty"`
	Error   *rpcError       `json:"error,omitempty"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

func handle(req rpcRequest) *rpcResponse {
	isNotification := len(req.ID) == 0 || string(req.ID) == "null"

	switch req.Method {
	case "initialize":
		return &rpcResponse{JSONRPC: "2.0", ID: req.ID, Result: map[string]any{
			"protocolVersion": "2024-11-05",
			"capabilities":    map[string]any{"tools": map[string]any{}},
			"serverInfo":      map[string]any{"name": ServerName, "version": ServerVersion},
		}}
	case "notifications/initialized", "notifications/cancelled":
		return nil
	case "tools/list":
		return &rpcResponse{JSONRPC: "2.0", ID: req.ID, Result: map[string]any{"tools": toolDefs()}}
	case "tools/call":
		return handleToolCall(req)
	default:
		if isNotification {
			return nil
		}
		return &rpcResponse{JSONRPC: "2.0", ID: req.ID, Error: &rpcError{Code: -32601, Message: "method not found: " + req.Method}}
	}
}

func toolDefs() []map[string]any {
	schema := map[string]any{
		"type": "object",
		"properties": map[string]any{
			"since":    map[string]any{"type": "string", "pattern": `^\d{8}$`},
			"until":    map[string]any{"type": "string", "pattern": `^\d{8}$`},
			"mode":     map[string]any{"type": "string", "enum": []string{"auto", "calculate", "display"}},
			"timezone": map[string]any{"type": "string"},
			"locale":   map[string]any{"type": "string"},
		},
	}
	return []map[string]any{
		{"name": "daily", "description": "Show usage report grouped by date", "inputSchema": schema},
		{"name": "monthly", "description": "Show usage report grouped by month", "inputSchema": schema},
		{"name": "session", "description": "Show usage report grouped by conversation session", "inputSchema": schema},
		{"name": "blocks", "description": "Show usage report grouped by 5-hour billing blocks", "inputSchema": schema},
	}
}

type toolCallParams struct {
	Name      string         `json:"name"`
	Arguments map[string]any `json:"arguments"`
}

type toolArgs struct {
	Since, Until, Mode, Timezone, Locale string
}

func parseArgs(raw map[string]any) toolArgs {
	a := toolArgs{}
	if s, ok := raw["since"].(string); ok {
		a.Since = s
	}
	if s, ok := raw["until"].(string); ok {
		a.Until = s
	}
	if s, ok := raw["mode"].(string); ok {
		a.Mode = s
	}
	if s, ok := raw["timezone"].(string); ok {
		a.Timezone = s
	}
	if s, ok := raw["locale"].(string); ok {
		a.Locale = s
	}
	if a.Mode == "" {
		a.Mode = "auto"
	}
	return a
}

func handleToolCall(req rpcRequest) *rpcResponse {
	var p toolCallParams
	if err := json.Unmarshal(req.Params, &p); err != nil {
		return &rpcResponse{JSONRPC: "2.0", ID: req.ID, Error: &rpcError{Code: -32602, Message: "invalid params"}}
	}
	args := parseArgs(p.Arguments)
	loc, err := dateutil.LoadLocation(args.Timezone)
	if err != nil {
		loc = time.UTC
	}

	opts := loader.Options{
		Since:    args.Since,
		Until:    args.Until,
		Mode:     types.CostMode(args.Mode),
		Pricing:  pricing.New(false),
		Timezone: loc,
	}

	entries, err := loader.LoadAll(opts)
	if err != nil {
		entries = nil
	}

	var payload any
	switch p.Name {
	case "daily":
		rows := aggregate.Daily(entries, loc, false, types.SortAsc)
		if rows == nil {
			rows = []types.DailyUsage{}
		}
		payload = map[string]any{"daily": rows, "totals": summarizeDailyFlat(rows)}
	case "monthly":
		rows := aggregate.Monthly(entries, loc, false, types.SortAsc)
		if rows == nil {
			rows = []types.MonthlyUsage{}
		}
		payload = map[string]any{"monthly": rows, "totals": summarizeMonthlyFlat(rows)}
	case "session":
		rows := aggregate.Sessions(entries, loc, types.SortDesc)
		if rows == nil {
			rows = []types.SessionUsage{}
		}
		payload = map[string]any{"sessions": rows, "totals": summarizeSessionFlat(rows)}
	case "blocks":
		now := time.Now()
		bs := blocks.Identify(entries, now)
		payload = map[string]any{"blocks": bs}
	default:
		return &rpcResponse{JSONRPC: "2.0", ID: req.ID, Error: &rpcError{Code: -32602, Message: "unknown tool"}}
	}

	text, _ := json.Marshal(payload)
	return &rpcResponse{JSONRPC: "2.0", ID: req.ID, Result: map[string]any{
		"content": []map[string]any{{"type": "text", "text": string(text)}},
	}}
}

func summarizeDailyFlat(rows []types.DailyUsage) map[string]any {
	var in, out, cc, cr int
	var cost float64
	for _, r := range rows {
		in += r.InputTokens
		out += r.OutputTokens
		cc += r.CacheCreationTokens
		cr += r.CacheReadTokens
		cost += r.TotalCost
	}
	return map[string]any{
		"inputTokens":         in,
		"outputTokens":        out,
		"cacheCreationTokens": cc,
		"cacheReadTokens":     cr,
		"totalTokens":         in + out + cc + cr,
		"totalCost":           cost,
	}
}

func summarizeMonthlyFlat(rows []types.MonthlyUsage) map[string]any {
	var in, out, cc, cr int
	var cost float64
	for _, r := range rows {
		in += r.InputTokens
		out += r.OutputTokens
		cc += r.CacheCreationTokens
		cr += r.CacheReadTokens
		cost += r.TotalCost
	}
	return map[string]any{
		"inputTokens":         in,
		"outputTokens":        out,
		"cacheCreationTokens": cc,
		"cacheReadTokens":     cr,
		"totalTokens":         in + out + cc + cr,
		"totalCost":           cost,
	}
}

func summarizeSessionFlat(rows []types.SessionUsage) map[string]any {
	var in, out, cc, cr int
	var cost float64
	for _, r := range rows {
		in += r.InputTokens
		out += r.OutputTokens
		cc += r.CacheCreationTokens
		cr += r.CacheReadTokens
		cost += r.TotalCost
	}
	return map[string]any{
		"inputTokens":         in,
		"outputTokens":        out,
		"cacheCreationTokens": cc,
		"cacheReadTokens":     cr,
		"totalTokens":         in + out + cc + cr,
		"totalCost":           cost,
	}
}

var _ = fmt.Sprint
