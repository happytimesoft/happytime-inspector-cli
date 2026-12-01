package mcp

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"github.com/happytimesoft/happytime-inspector-cli/internal/api"
	"github.com/happytimesoft/happytime-inspector-cli/internal/engine"
)

const protocolVersion = "2024-11-05"

type rpcRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

type Server struct {
	Manager *engine.Manager
}

func Serve(ctx context.Context, manager *engine.Manager) error {
	server := &Server{Manager: manager}
	scanner := bufio.NewScanner(os.Stdin)
	scanner.Buffer(make([]byte, 64*1024), 8*1024*1024)

	for scanner.Scan() {
		line := scanner.Bytes()
		if len(line) == 0 {
			continue
		}
		var request rpcRequest
		if err := json.Unmarshal(line, &request); err != nil {
			continue
		}
		if request.ID == nil {
			continue
		}
		server.handle(ctx, request)
	}
	return scanner.Err()
}

func (s *Server) handle(ctx context.Context, request rpcRequest) {
	switch request.Method {
	case "initialize":
		s.respond(request.ID, map[string]any{
			"protocolVersion": protocolVersion,
			"capabilities": map[string]any{
				"tools": map[string]any{},
			},
			"serverInfo": map[string]any{
				"name":    "htinspector",
				"version": "0.1.0",
			},
		})
	case "ping":
		s.respond(request.ID, map[string]any{})
	case "tools/list":
		s.respond(request.ID, map[string]any{"tools": tools()})
	case "tools/call":
		s.callTool(ctx, request)
	default:
		s.respondError(request.ID, -32601, "method not found: "+request.Method)
	}
}

func (s *Server) callTool(ctx context.Context, request rpcRequest) {
	var params struct {
		Name      string                     `json:"name"`
		Arguments map[string]json.RawMessage `json:"arguments"`
	}
	if err := json.Unmarshal(request.Params, &params); err != nil {
		s.respondError(request.ID, -32602, "invalid params")
		return
	}

	result, err := s.dispatch(ctx, params.Name, params.Arguments)
	if err != nil {
		s.respond(request.ID, map[string]any{
			"content": []map[string]any{{"type": "text", "text": err.Error()}},
			"isError": true,
		})
		return
	}
	s.respond(request.ID, map[string]any{
		"content": []map[string]any{{"type": "text", "text": result}},
		"isError": false,
	})
}

func (s *Server) dispatch(ctx context.Context, name string, args map[string]json.RawMessage) (string, error) {
	switch name {
	case "get_status":
		_, status, err := s.Manager.Ensure(ctx)
		if err != nil {
			return "", err
		}
		data, _ := json.MarshalIndent(status, "", "  ")
		return string(data), nil

	case "scan_network":
		client, _, err := s.Manager.Ensure(ctx)
		if err != nil {
			return "", err
		}
		streamProbe := boolArg(args, "streamProbe", true)
		user := stringArg(args, "user", "")
		probe := boolArg(args, "probe", user != "")
		req := api.ScanRequest{
			Host:        stringArg(args, "host", ""),
			Port:        intArg(args, "port", 80),
			HTTPS:       boolArg(args, "https", false),
			Interface:   stringArg(args, "interface", ""),
			User:        user,
			Pass:        stringArg(args, "pass", ""),
			RTSPUser:    stringArg(args, "rtspUser", ""),
			RTSPPass:    stringArg(args, "rtspPass", ""),
			Profile:     stringArg(args, "profile", ""),
			Lang:        stringArg(args, "lang", "en-US"),
			Timeout:     intArg(args, "timeout", 5),
			Duration:    intArg(args, "duration", 5),
			Jobs:        intArg(args, "jobs", 8),
			UDP:         boolArg(args, "udp", false),
			StreamProbe: &streamProbe,
			Probe:       &probe,
		}
		raw, err := client.Scan(ctx, req)
		if err != nil {
			return "", err
		}
		return string(raw), nil

	case "generate_report":
		client, _, err := s.Manager.Ensure(ctx)
		if err != nil {
			return "", err
		}
		scan, ok := args["scan"]
		if !ok || len(scan) == 0 {
			return "", fmt.Errorf("scan document is required")
		}
		payload := map[string]any{
			"scan":     scan,
			"project":  stringArg(args, "project", "Camera Acceptance"),
			"site":     stringArg(args, "site", ""),
			"engineer": stringArg(args, "engineer", ""),
			"lang":     stringArg(args, "lang", "en-US"),
		}
		resp, err := client.Report(ctx, payload)
		if err != nil {
			return "", err
		}

		dir := filepath.Join(os.TempDir(), "htinspector-reports")
		_ = os.MkdirAll(dir, 0o755)
		name := "report-" + strconv.FormatInt(time.Now().UnixMilli(), 10)
		var htmlPath, pdfPath string
		if resp.HTML != "" {
			data, err := client.Get(ctx, resp.HTML)
			if err != nil {
				return "", err
			}
			htmlPath = filepath.Join(dir, name+".html")
			if err := os.WriteFile(htmlPath, data, 0o644); err != nil {
				return "", err
			}
		}
		if resp.PDF != "" {
			data, err := client.Get(ctx, resp.PDF)
			if err == nil {
				candidate := filepath.Join(dir, name+".pdf")
				if writeErr := os.WriteFile(candidate, data, 0o644); writeErr == nil {
					pdfPath = candidate
				}
			}
		}
		out := map[string]any{
			"html_path": htmlPath,
			"pdf_path":  pdfPath,
			"html_url":  s.Manager.URL() + resp.HTML,
			"pdf_url":   s.Manager.URL() + resp.PDF,
			"warning":   resp.Warning,
		}
		data, _ := json.MarshalIndent(out, "", "  ")
		return string(data), nil

	default:
		return "", fmt.Errorf("unknown tool: %s", name)
	}
}

func (s *Server) respond(id json.RawMessage, result any) {
	message := map[string]any{
		"jsonrpc": "2.0",
		"id":      id,
		"result":  result,
	}
	data, _ := json.Marshal(message)
	fmt.Fprintln(os.Stdout, string(data))
}

func (s *Server) respondError(id json.RawMessage, code int, message string) {
	response := map[string]any{
		"jsonrpc": "2.0",
		"id":      id,
		"error": map[string]any{
			"code":    code,
			"message": message,
		},
	}
	data, _ := json.Marshal(response)
	fmt.Fprintln(os.Stdout, string(data))
}

func tools() []map[string]any {
	return []map[string]any{
		{
			"name":        "get_status",
			"description": "Return the Happytime Inspector engine version, edition, and links.",
			"inputSchema": map[string]any{"type": "object", "properties": map[string]any{}},
		},
		{
			"name":        "scan_network",
			"description": "Discover ONVIF devices and measure every RTSP profile. Omit host to scan the local segment.",
			"inputSchema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"host":        map[string]any{"type": "string"},
					"port":        map[string]any{"type": "integer", "default": 80},
					"interface":   map[string]any{"type": "string"},
					"user":        map[string]any{"type": "string"},
					"pass":        map[string]any{"type": "string"},
					"rtspUser":    map[string]any{"type": "string"},
					"rtspPass":    map[string]any{"type": "string"},
					"profile":     map[string]any{"type": "string"},
					"duration":    map[string]any{"type": "integer", "default": 5},
					"jobs":        map[string]any{"type": "integer", "default": 8},
					"udp":         map[string]any{"type": "boolean", "default": false},
					"streamProbe": map[string]any{"type": "boolean", "default": true},
					"probe":       map[string]any{"type": "boolean"},
				},
			},
		},
		{
			"name":        "generate_report",
			"description": "Render an HTML/PDF acceptance report from a scan document returned by scan_network.",
			"inputSchema": map[string]any{
				"type":     "object",
				"required": []string{"scan"},
				"properties": map[string]any{
					"scan":     map[string]any{"type": "object"},
					"project":  map[string]any{"type": "string"},
					"site":     map[string]any{"type": "string"},
					"engineer": map[string]any{"type": "string"},
					"lang":     map[string]any{"type": "string", "enum": []string{"en-US", "zh-CN"}},
				},
			},
		},
	}
}

func stringArg(args map[string]json.RawMessage, key, fallback string) string {
	raw, ok := args[key]
	if !ok {
		return fallback
	}
	var value string
	if json.Unmarshal(raw, &value) != nil {
		return fallback
	}
	return value
}

func intArg(args map[string]json.RawMessage, key string, fallback int) int {
	raw, ok := args[key]
	if !ok {
		return fallback
	}
	var value int
	if json.Unmarshal(raw, &value) != nil {
		return fallback
	}
	return value
}

func boolArg(args map[string]json.RawMessage, key string, fallback bool) bool {
	raw, ok := args[key]
	if !ok {
		return fallback
	}
	var value bool
	if json.Unmarshal(raw, &value) != nil {
		return fallback
	}
	return value
}
