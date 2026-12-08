// Package mcp implements a minimal Model Context Protocol server
// (streamable HTTP transport) so agents can print via tools instead of
// hand-rolling curl calls. Only the JSON-RPC methods needed by tool
// clients are supported: initialize, ping, tools/list, tools/call.
package mcp

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"

	"littleprinter/internal/bridge"
	"littleprinter/internal/config"
	"littleprinter/internal/htmlr"
	"littleprinter/internal/nonogram"
	"littleprinter/internal/pixels"
	"littleprinter/internal/sudoku"
)

const protocolVersion = "2025-06-18"

// Server serves MCP on POST /mcp. It reuses the same hub as the HTTP
// API, so queued prints and personality handling behave identically.
type Server struct {
	cfg *config.Config
	hub *bridge.Hub
}

func New(cfg *config.Config, hub *bridge.Hub) *Server {
	return &Server{cfg: cfg, hub: hub}
}

// --- JSON-RPC plumbing ---

type rpcRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

func rpcResult(id json.RawMessage, result any) map[string]any {
	return map[string]any{"jsonrpc": "2.0", "id": id, "result": result}
}

func rpcErr(id json.RawMessage, code int, msg string) map[string]any {
	return map[string]any{"jsonrpc": "2.0", "id": id, "error": rpcError{Code: code, Message: msg}}
}

// toolDefinition is the schema advertised in tools/list.
type toolDefinition struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	InputSchema any    `json:"inputSchema"`
}

func toolDefs() []toolDefinition {
	return []toolDefinition{
		{
			Name:        "print_text",
			Description: "Print plain text on the Little Printer. Long text is wrapped automatically.",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"text":   map[string]any{"type": "string", "description": "The text to print"},
					"bubble": map[string]any{"type": "boolean", "description": "Wrap the text in a speech balloon"},
					"face":   map[string]any{"type": "boolean", "description": "Print the stored personality face (default true)"},
				},
				"required": []string{"text"},
			},
		},
		{
			Name:        "print_html",
			Description: "Print HTML on the Little Printer. Supports a pragmatic subset: h1-h4, p, br, hr, lists, blockquote, pre, tables, bold/italic, emoji.",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"html": map[string]any{"type": "string", "description": "The HTML to print"},
					"face": map[string]any{"type": "boolean", "description": "Print the stored personality face (default true)"},
				},
				"required": []string{"html"},
			},
		},
		{
			Name:        "print_sudoku",
			Description: "Print the daily sudoku. The puzzle is deterministic per date and difficulty.",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"difficulty": map[string]any{"type": "string", "enum": []string{"easy", "medium", "hard"}, "description": "Puzzle difficulty (default easy)"},
					"date":       map[string]any{"type": "string", "description": "Puzzle date as YYYY-MM-DD (default today)"},
					"solution":   map[string]any{"type": "boolean", "description": "Print the solved grid instead of the puzzle"},
					"face":       map[string]any{"type": "boolean", "description": "Print the stored personality face (default true)"},
				},
			},
		},
		{
			Name:        "print_nonogram",
			Description: "Print the daily nonogram (picross). The puzzle is deterministic per date and difficulty. Sizes: easy 5x5, medium 6x6, hard 7x7.",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"difficulty": map[string]any{"type": "string", "enum": []string{"easy", "medium", "hard"}, "description": "Puzzle difficulty (default medium)"},
					"date":       map[string]any{"type": "string", "description": "Puzzle date as YYYY-MM-DD (default today)"},
					"solution":   map[string]any{"type": "boolean", "description": "Print the solved grid instead of the puzzle"},
					"face":       map[string]any{"type": "boolean", "description": "Print the stored personality face (default true)"},
				},
			},
		},
		{
			Name:        "printer_status",
			Description: "Get the Little Printer connection status (bridge connected, device connected, queued prints).",
			InputSchema: map[string]any{"type": "object", "properties": map[string]any{}},
		},
		{
			Name:        "set_quip",
			Description: "Set the quip printed when the Little Printer's button is pressed (stored in the printer's flash alongside the personality face). A short one-liner works best.",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"text": map[string]any{"type": "string", "description": "The quip text"},
				},
				"required": []string{"text"},
			},
		},
		{
			Name:        "get_quip",
			Description: "Get the currently stored button-press quip.",
			InputSchema: map[string]any{"type": "object", "properties": map[string]any{}},
		},
		{
			Name:        "rotate_quip",
			Description: "Push a random quip from the stored quip pool (quips.txt in the personality dir) as the button-press quip, immediately.",
			InputSchema: map[string]any{"type": "object", "properties": map[string]any{}},
		},
	}
}

// HandleMCP is the streamable-HTTP endpoint: single JSON-RPC request in,
// single response out. SSE streaming and batching are not needed for
// this tool set, so GET returns 405 per the transport spec.
func (s *Server) HandleMCP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", "POST")
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(rpcErr(nil, -32600, "MCP endpoint accepts POST only"))
		return
	}

	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 1<<20))
	if err != nil {
		http.Error(w, "read body: "+err.Error(), http.StatusBadRequest)
		return
	}
	var req rpcRequest
	if err := json.Unmarshal(body, &req); err != nil || req.Method == "" {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(rpcErr(nil, -32700, "parse error"))
		return
	}

	result, rpcErrCode := s.dispatch(&req)
	w.Header().Set("Content-Type", "application/json")
	if rpcErrCode != nil {
		_ = json.NewEncoder(w).Encode(rpcErr(req.ID, rpcErrCode.Code, rpcErrCode.Message))
		return
	}
	// Notifications (no id) get an empty 202 acknowledgement.
	if req.ID == nil {
		w.WriteHeader(http.StatusAccepted)
		return
	}
	_ = json.NewEncoder(w).Encode(rpcResult(req.ID, result))
}

func (s *Server) dispatch(req *rpcRequest) (any, *rpcError) {
	switch req.Method {
	case "initialize":
		return map[string]any{
			"protocolVersion": protocolVersion,
			"capabilities":    map[string]any{"tools": map[string]any{}},
			"serverInfo":      map[string]any{"name": "littleprinter", "version": "1.0.0"},
		}, nil
	case "notifications/initialized":
		return nil, nil
	case "ping":
		return map[string]any{}, nil
	case "tools/list":
		return map[string]any{"tools": toolDefs()}, nil
	case "tools/call":
		var params struct {
			Name      string          `json:"name"`
			Arguments json.RawMessage `json:"arguments"`
		}
		if err := json.Unmarshal(req.Params, &params); err != nil {
			return nil, &rpcError{Code: -32602, Message: "invalid params: " + err.Error()}
		}
		content, isErr := s.callTool(params.Name, params.Arguments)
		return map[string]any{
			"content": []map[string]any{{"type": "text", "text": content}},
			"isError": isErr,
		}, nil
	default:
		return nil, &rpcError{Code: -32601, Message: "method not found: " + req.Method}
	}
}

// --- tools ---

// callTool runs one tool and returns its text result. The bool is the
// MCP isError flag (tool-level failure, not a protocol error).
func (s *Server) callTool(name string, args json.RawMessage) (string, bool) {
	var a map[string]any
	if len(args) > 0 {
		if err := json.Unmarshal(args, &a); err != nil {
			return "invalid arguments: " + err.Error(), true
		}
	}
	str := func(key string) string { v, _ := a[key].(string); return v }
	b := func(key string) bool { v, _ := a[key].(bool); return v }

	switch name {
	case "print_text":
		text := str("text")
		if text == "" {
			return "text is required", true
		}
		pix, width, err := pixels.FromTextSize(text, s.cfg.TextSize)
		if b("bubble") {
			pix, width, err = pixels.FromTextBubble(text, s.cfg.TextSize)
		}
		if err != nil {
			return "render: " + err.Error(), true
		}
		return s.printPixels(pix, width, b("face"))
	case "print_html":
		html := str("html")
		if html == "" {
			return "html is required", true
		}
		pix, width, err := htmlr.FromHTML([]byte(html))
		if err != nil {
			return "render: " + err.Error(), true
		}
		return s.printPixels(pix, width, b("face"))
	case "print_sudoku":
		diffName := str("difficulty")
		if diffName == "" {
			diffName = "easy"
		}
		diff, err := sudoku.DifficultyByName(diffName)
		if err != nil {
			return err.Error(), true
		}
		date := str("date")
		if date == "" {
			date = time.Now().Format("2006-01-02")
		} else if _, err := time.Parse("2006-01-02", date); err != nil {
			return "invalid date (want YYYY-MM-DD): " + err.Error(), true
		}
		puzzle, solved := sudoku.Generate(sudoku.SeedFor(date, diff.Name), diff.Givens)
		grid := puzzle
		if b("solution") {
			grid = solved
		}
		pix, width, err := pixels.FromImage(sudoku.RenderPNG(&grid, date, diff.Name, b("solution")))
		if err != nil {
			return "render: " + err.Error(), true
		}
		res, _ := s.printPixels(pix, width, b("face"))
		return fmt.Sprintf("%s (puzzle #%d, %s)", res, sudoku.PuzzleNumber(date), diff.Name), false
	case "print_nonogram":
		diffName := str("difficulty")
		if diffName == "" {
			diffName = "medium"
		}
		diff, err := nonogram.DifficultyByName(diffName)
		if err != nil {
			return err.Error(), true
		}
		date := str("date")
		if date == "" {
			date = time.Now().Format("2006-01-02")
		} else if _, err := time.Parse("2006-01-02", date); err != nil {
			return "invalid date (want YYYY-MM-DD): " + err.Error(), true
		}
		p := nonogram.Generate(nonogram.SeedFor(date, diff.Name), diff.Size)
		pix, width, err := pixels.FromImage(nonogram.RenderPNG(p, date, diff.Name, b("solution")))
		if err != nil {
			return "render: " + err.Error(), true
		}
		res, _ := s.printPixels(pix, width, b("face"))
		return fmt.Sprintf("%s (puzzle #%d, %s %dx%d)", res, nonogram.PuzzleNumber(date), diff.Name, diff.Size, diff.Size), false
	case "set_quip":
		text := str("text")
		if text == "" {
			return "text is required", true
		}
		if err := s.hub.SetQuip(text); err != nil {
			return "set quip: " + err.Error(), true
		}
		return "Quip set. The button now prints: " + text, false
	case "get_quip":
		text, err := s.hub.CurrentQuip()
		if err != nil {
			return "no stored quip: " + err.Error(), true
		}
		return text, false
	case "rotate_quip":
		if !s.hub.RotateQuip() {
			return "no quip pool (quips.txt in the personality dir) or printer offline", true
		}
		text, _ := s.hub.CurrentQuip()
		return "Quip rotated. The button now prints: " + text, false
	case "printer_status":
		st := s.hub.Status()
		out := map[string]any{
			"bridge_connected": st.BridgeConnected,
			"device_connected": st.DeviceAddress != "",
			"queued_print":     st.QueuedPrint,
		}
		if st.DeviceAddress != "" {
			out["device_address"] = st.DeviceAddress
		}
		if st.LastSeen != "" {
			out["last_seen"] = st.LastSeen
		}
		data, _ := json.Marshal(out)
		return string(data), false
	default:
		return "unknown tool: " + name, true
	}
}

// printPixels sends a rendered buffer to the printer and describes the
// outcome (sent now vs queued until reconnect).
func (s *Server) printPixels(pix []bool, width int, withFace bool) (string, bool) {
	sent, id, err := s.hub.Print(pix, width, withFace)
	if err != nil {
		return "send: " + err.Error(), true
	}
	if sent {
		return fmt.Sprintf("Printed (job %d).", id), false
	}
	return fmt.Sprintf("Printer offline; job %d queued until it reconnects.", id), false
}
