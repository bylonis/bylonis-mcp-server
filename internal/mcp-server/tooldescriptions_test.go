package mcp_server

import (
	"context"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/bylonis/bylonis-mcp-server/internal/config"
	"github.com/bylonis/bylonis-mcp-server/internal/handler/tools"
	logpkg "github.com/bylonis/bylonis-mcp-server/pkg/log"
	"github.com/bylonis/bylonis-mcp-server/pkg/version"
	mcpclient "github.com/mark3labs/mcp-go/client"
	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
)

// listEveryTool lists the tools as the real server registers them, IA OPS included.
func listEveryTool(t *testing.T) []mcp.Tool {
	t.Helper()
	cfg := &config.Config{ClientCacheSize: 8, ClientCacheTTL: 5 * time.Minute, IAOpsURL: "http://ia-ops.example"}
	m := &MCPServer{handler: tools.NewHandler(logpkg.New("error"), cfg), config: cfg}
	s := server.NewMCPServer("ByLoniSMCP", version.Version, server.WithToolCapabilities(false))
	m.registerHandlers(s)

	c, err := mcpclient.NewInProcessClient(s)
	if err != nil {
		t.Fatalf("in-process client: %v", err)
	}
	ctx := context.Background()
	if _, err := c.Initialize(ctx, mcp.InitializeRequest{Params: mcp.InitializeParams{
		ProtocolVersion: mcp.LATEST_PROTOCOL_VERSION,
		ClientInfo:      mcp.Implementation{Name: "test-client", Version: version.Version},
	}}); err != nil {
		t.Fatalf("initialize: %v", err)
	}
	result, err := c.ListTools(ctx, mcp.ListToolsRequest{})
	if err != nil {
		t.Fatalf("tools/list: %v", err)
	}
	return result.Tools
}

// Every parameter says what it is: the docs of the tools are generated from tools/list. The alert tools are
// checked down to their nested fields; the nested fields of a dashboard are its JSON as the web app saves it,
// many of them undescribed, so only its top level is checked.
func TestEveryToolParameterIsDescribed(t *testing.T) {
	var missing []string
	nested := false
	var walk func(path string, schema map[string]any)
	walk = func(path string, schema map[string]any) {
		properties, _ := schema["properties"].(map[string]any)
		for name, raw := range properties {
			property, _ := raw.(map[string]any)
			description, _ := property["description"].(string)
			description = strings.TrimSpace(description)
			if description == "" || strings.EqualFold(strings.Trim(description, "()."), "required") {
				missing = append(missing, fmt.Sprintf("%s.%s (%q)", path, name, description))
			}
			if !nested {
				continue
			}
			if items, ok := property["items"].(map[string]any); ok {
				walkTyped(path+"."+name+"[]", items, walk)
			}
			walkTyped(path+"."+name, property, walk)
		}
	}
	for _, tool := range listEveryTool(t) {
		nested = strings.HasSuffix(tool.Name, "_alert")
		walk(tool.Name, inputSchema(t, tool))
	}
	sort.Strings(missing)
	if len(missing) > 0 {
		t.Errorf("%d parameters without a description:\n%s", len(missing), strings.Join(missing, "\n"))
	}
}

// walkTyped descends only into the objects whose fields the MCP declares itself (they have properties); the
// free-form objects (additionalProperties) have nothing to describe.
func walkTyped(path string, schema map[string]any, walk func(string, map[string]any)) {
	if _, ok := schema["properties"].(map[string]any); ok {
		walk(path, schema)
	}
}

// The descriptions are in English, with the paths of the interface as it shows them in English, and do not
// cite internal issues.
func TestToolTextsHaveNoSpanishPathsNorIssues(t *testing.T) {
	spanish := regexp.MustCompile(`Inventario|Observar|Capacidad|Flotas|Alertas|Ajustes|Permisos|Versiones|Desplegar`)
	issue := regexp.MustCompile(`bylonis#\d+`)
	for _, tool := range listEveryTool(t) {
		raw, err := tool.MarshalJSON()
		if err != nil {
			t.Fatalf("marshal %s: %v", tool.Name, err)
		}
		text := string(raw)
		if found := spanish.FindAllString(text, -1); len(found) > 0 {
			t.Errorf("%s has Spanish paths of the interface: %v", tool.Name, found)
		}
		if found := issue.FindAllString(text, -1); len(found) > 0 {
			t.Errorf("%s cites internal issues: %v", tool.Name, found)
		}
	}
}

type hints struct{ readOnly, destructive, idempotent, openWorld bool }

func (h hints) String() string {
	return fmt.Sprintf("readOnly=%v destructive=%v idempotent=%v openWorld=%v", h.readOnly, h.destructive, h.idempotent, h.openWorld)
}

// The annotations of the tools that write. Every other tool is read-only and not destructive. Creating is not
// destructive; updating replaces the whole object (destructive, idempotent); deleting is destructive and
// idempotent. Only the tools that act beyond ByLonis are open-world.
var writeHints = map[string]hints{
	"bylonis_acknowledge_alert":           {false, false, true, false},
	"bylonis_check_playbook":              {false, false, false, true},
	"bylonis_create_alert":                {false, false, false, false},
	"bylonis_create_dashboard":            {false, false, false, false},
	"bylonis_create_maintenance_window":   {false, false, false, false},
	"bylonis_create_notification_channel": {false, false, false, true},
	"bylonis_create_view":                 {false, false, false, false},
	"bylonis_delete_alert":                {false, true, true, false},
	"bylonis_delete_dashboard":            {false, true, true, false},
	"bylonis_delete_maintenance_window":   {false, true, true, false},
	"bylonis_delete_notification_channel": {false, true, true, false},
	"bylonis_delete_view":                 {false, true, true, false},
	"bylonis_pause_synthetic_check":       {false, false, true, false},
	"bylonis_propose_fleet_config":        {false, false, false, false},
	"bylonis_propose_playbook":            {false, false, false, false},
	"bylonis_resume_synthetic_check":      {false, false, true, false},
	"bylonis_run_synthetic_check":         {false, false, false, false},
	"bylonis_save_theme":                  {false, true, false, false},
	"bylonis_update_alert":                {false, true, true, false},
	"bylonis_update_dashboard":            {false, true, true, false},
	"bylonis_update_notification_channel": {false, true, true, true},
	"bylonis_update_view":                 {false, true, true, false},
}

func TestToolAnnotations(t *testing.T) {
	flag := func(name, hint string, value *bool) bool {
		if value == nil {
			t.Errorf("%s: %s is not set", name, hint)
			return false
		}
		return *value
	}
	seen := map[string]bool{}
	for _, tool := range listEveryTool(t) {
		a := tool.Annotations
		readOnly := flag(tool.Name, "readOnlyHint", a.ReadOnlyHint)
		destructive := flag(tool.Name, "destructiveHint", a.DestructiveHint)
		openWorld := flag(tool.Name, "openWorldHint", a.OpenWorldHint)
		want, writes := writeHints[tool.Name]
		if !writes {
			if !readOnly || destructive {
				t.Errorf("%s: readOnly=%v destructive=%v, want a read-only tool", tool.Name, readOnly, destructive)
			}
			if openWorld != (tool.Name == "bylonis_ask_ia_ops") {
				t.Errorf("%s: openWorld=%v", tool.Name, openWorld)
			}
			continue
		}
		seen[tool.Name] = true
		got := hints{readOnly, destructive, flag(tool.Name, "idempotentHint", a.IdempotentHint), openWorld}
		if got != want {
			t.Errorf("%s: %v, want %v", tool.Name, got, want)
		}
	}
	for name := range writeHints {
		if !seen[name] {
			t.Errorf("%s is not registered", name)
		}
	}
}
