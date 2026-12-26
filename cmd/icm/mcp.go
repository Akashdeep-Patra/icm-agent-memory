package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
)

const mcpDefaultProtocolVersion = "2025-06-18"

// mcpSupportedProtocolVersions lists the MCP protocol revisions this server
// understands. initialize echoes a requested version only when it is in this
// list; otherwise it answers with the newest supported version, as the MCP
// specification requires.
var mcpSupportedProtocolVersions = []string{"2025-06-18", "2025-03-26", "2024-11-05"}

func negotiateMCPProtocolVersion(requested string) string {
	for _, v := range mcpSupportedProtocolVersions {
		if requested == v {
			return v
		}
	}
	return mcpDefaultProtocolVersion
}

type mcpRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

type mcpError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

type mcpResponse struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Result  any             `json:"result,omitempty"`
	Error   *mcpError       `json:"error,omitempty"`
}

type mcpTool struct {
	Name        string         `json:"name"`
	Description string         `json:"description"`
	InputSchema map[string]any `json:"inputSchema"`
}

func mcpTools() []mcpTool {
	return []mcpTool{
		{
			Name:        "recall_lessons",
			Description: "Read the saved ICM lessons for this repository from graphify-out/memory/LESSONS.md.",
			InputSchema: map[string]any{
				"type":       "object",
				"properties": map[string]any{},
			},
		},
		{
			Name:        "remember_lesson",
			Description: "Save a one-line lesson to graphify-out/memory/LESSONS.md. Use pin for critical lessons that must survive trimming.",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"text": map[string]any{
						"type":        "string",
						"description": "The lesson text. Keep it to one line.",
					},
					"stage": map[string]any{
						"type":        "string",
						"description": "Optional ICM stage, for example 01-problem, 02-planning, 03-implementation, 04-testing, or 05-reflection.",
					},
					"pin": map[string]any{
						"type":        "boolean",
						"description": "When true, mark the lesson as pinned so trimming keeps it.",
					},
				},
				"required": []string{"text"},
			},
		},
		{
			Name:        "graph_query",
			Description: "Query the local code and docs graph in graphify-out/graph.json. Run 'icm graph update .' first.",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"query": map[string]any{
						"type":        "string",
						"description": "The question or symbol to search for.",
					},
					"budget": map[string]any{
						"type":        "integer",
						"description": "Optional token budget for the answer. Default is 2000.",
					},
				},
				"required": []string{"query"},
			},
		},
	}
}

// cmdMCP runs an optional local MCP server on stdin/stdout. Messages are
// newline-delimited JSON-RPC 2.0. It makes no network calls.
func (a *app) cmdMCP(root string, args []string) int {
	if len(args) > 0 {
		if args[0] == "help" || args[0] == "-h" || args[0] == "--help" {
			fmt.Fprintln(a.stdout, "usage: icm mcp")
			fmt.Fprintln(a.stdout)
			fmt.Fprintln(a.stdout, "Run a local MCP server on stdin/stdout (newline-delimited JSON-RPC 2.0).")
			fmt.Fprintln(a.stdout, "Tools: recall_lessons, remember_lesson, graph_query. No network calls.")
			return 0
		}
		fmt.Fprintf(a.stderr, "error: unknown argument: %s\n", args[0])
		fmt.Fprintln(a.stderr, "usage: icm mcp")
		return 2
	}
	in := a.stdin
	if in == nil {
		in = strings.NewReader("")
	}
	scanner := bufio.NewScanner(in)
	scanner.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		resp := a.mcpHandleLine(root, line)
		if resp == nil {
			continue
		}
		data, err := json.Marshal(resp)
		if err != nil {
			fmt.Fprintln(a.stderr, "error:", err)
			return 1
		}
		fmt.Fprintln(a.stdout, string(data))
	}
	if err := scanner.Err(); err != nil {
		fmt.Fprintln(a.stderr, "error:", err)
		return 1
	}
	return 0
}

func (a *app) mcpHandleLine(root, line string) *mcpResponse {
	var req mcpRequest
	if err := json.Unmarshal([]byte(line), &req); err != nil {
		return &mcpResponse{
			JSONRPC: "2.0",
			ID:      json.RawMessage("null"),
			Error:   &mcpError{Code: -32700, Message: "parse error"},
		}
	}
	if len(req.ID) == 0 || string(req.ID) == "null" {
		// Notifications get no response.
		return nil
	}
	resp := &mcpResponse{JSONRPC: "2.0", ID: req.ID}
	switch req.Method {
	case "initialize":
		pv := mcpDefaultProtocolVersion
		var params struct {
			ProtocolVersion string `json:"protocolVersion"`
		}
		if len(req.Params) > 0 && json.Unmarshal(req.Params, &params) == nil {
			pv = negotiateMCPProtocolVersion(params.ProtocolVersion)
		}
		resp.Result = map[string]any{
			"protocolVersion": pv,
			"capabilities":    map[string]any{"tools": map[string]any{}},
			"serverInfo":      map[string]any{"name": "icm", "version": effectiveVersion()},
		}
	case "ping":
		resp.Result = map[string]any{}
	case "tools/list":
		resp.Result = map[string]any{"tools": mcpTools()}
	case "tools/call":
		result, rpcErr := a.mcpCallTool(root, req.Params)
		if rpcErr != nil {
			resp.Error = rpcErr
		} else {
			resp.Result = result
		}
	default:
		resp.Error = &mcpError{Code: -32601, Message: "method not found: " + req.Method}
	}
	return resp
}

func (a *app) mcpCallTool(root string, raw json.RawMessage) (any, *mcpError) {
	var params struct {
		Name      string          `json:"name"`
		Arguments json.RawMessage `json:"arguments"`
	}
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &params); err != nil {
			return nil, &mcpError{Code: -32602, Message: "invalid params"}
		}
	}
	switch params.Name {
	case "recall_lessons":
		return mcpTextResult(a.mcpRecall(root), false), nil
	case "remember_lesson":
		return a.mcpRemember(root, params.Arguments)
	case "graph_query":
		return a.mcpGraphQuery(root, params.Arguments)
	default:
		return nil, &mcpError{Code: -32602, Message: "unknown tool: " + params.Name}
	}
}

func mcpTextResult(text string, isError bool) map[string]any {
	return map[string]any{
		"content": []map[string]any{{"type": "text", "text": text}},
		"isError": isError,
	}
}

func (a *app) mcpRecall(root string) string {
	data, err := a.fs.ReadFile(lessonsPath(root))
	if err != nil {
		return "(no lessons yet)"
	}
	return strings.TrimRight(string(data), "\n")
}

func (a *app) mcpRemember(root string, raw json.RawMessage) (any, *mcpError) {
	var args struct {
		Text  string `json:"text"`
		Stage string `json:"stage"`
		Pin   bool   `json:"pin"`
	}
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &args); err != nil {
			return mcpTextResult("error: arguments must be a JSON object", true), nil
		}
	}
	if strings.TrimSpace(args.Text) == "" {
		return mcpTextResult("error: text is required", true), nil
	}
	text := args.Text
	if args.Pin {
		text = pinLessonText(text)
	}
	p, err := a.saveLesson(root, text, args.Stage)
	if err != nil {
		return mcpTextResult("error: "+err.Error(), true), nil
	}
	return mcpTextResult("Saved lesson to "+p, false), nil
}

func (a *app) mcpGraphQuery(root string, raw json.RawMessage) (any, *mcpError) {
	var args struct {
		Query  string `json:"query"`
		Budget int    `json:"budget"`
	}
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &args); err != nil {
			return mcpTextResult("error: arguments must be a JSON object", true), nil
		}
	}
	query := strings.TrimSpace(args.Query)
	if query == "" {
		return mcpTextResult("error: query is required", true), nil
	}
	sub := *a
	var out, errOut bytes.Buffer
	sub.stdout = &out
	sub.stderr = &errOut
	cmdArgs := []string{query}
	if args.Budget > 0 {
		cmdArgs = append(cmdArgs, "--budget", strconv.Itoa(args.Budget))
	}
	if code := sub.cmdGraphQuery(root, cmdArgs); code != 0 {
		msg := strings.TrimSpace(errOut.String())
		if msg == "" {
			msg = strings.TrimSpace(out.String())
		}
		if msg == "" {
			msg = fmt.Sprintf("graph query failed (exit %d)", code)
		}
		return mcpTextResult(msg, true), nil
	}
	return mcpTextResult(strings.TrimSpace(out.String()), false), nil
}
