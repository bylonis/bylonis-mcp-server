package mcp_server

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/bylonis/bylonis-mcp-server/internal/config"
	"github.com/bylonis/bylonis-mcp-server/internal/handler/tools"
	logpkg "github.com/bylonis/bylonis-mcp-server/pkg/log"
	"github.com/bylonis/bylonis-mcp-server/pkg/util"
	"github.com/mark3labs/mcp-go/mcp"
)

func catalog() []mcp.Tool {
	return []mcp.Tool{
		mcp.NewTool("reads", mcp.WithReadOnlyHintAnnotation(true)),
		mcp.NewTool("writes", mcp.WithReadOnlyHintAnnotation(false)),
		mcp.NewTool("unannotated"), // mcp-go defaults it to ReadOnlyHint=false
	}
}

func names(tools []mcp.Tool) []string {
	out := make([]string, 0, len(tools))
	for _, tool := range tools {
		out = append(out, tool.Name)
	}
	return out
}

// filterFor runs the filter against a ByLonis that answers /me with the given body and status.
func filterFor(t *testing.T, status int, body string) []string {
	t.Helper()
	backend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(backend.Close)

	log := logpkg.New("error")
	cfg := &config.Config{ClientCacheSize: 8, ClientCacheTTL: 5 * time.Minute}
	m := NewMCPServer(log, tools.NewHandler(log, cfg), cfg, nil, nil)

	ctx := util.SetAuthHeader(util.SetByLonisURL(util.SetAPIKey(context.Background(), "k-"+t.Name()), backend.URL), "BYLONIS-API-KEY")
	return names(m.toolFilter(ctx, catalog()))
}

func equal(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func TestToolFilter(t *testing.T) {
	all := []string{"reads", "writes", "unannotated"}
	viewerOnly := []string{"reads"}
	sa := func(roles ...string) string {
		list := ""
		for i, r := range roles {
			if i > 0 {
				list += ","
			}
			list += `{"role":{"name":"` + r + `"}}`
		}
		return `{"data":{"id":"1","orgId":"o","name":"sa","serviceAccountRoles":[` + list + `]}}`
	}

	cases := []struct {
		name   string
		status int
		body   string
		want   []string
	}{
		{"viewer ve solo lo que no cambia", 200, sa("bylonis-viewer"), viewerOnly},
		{"admin ve todo", 200, sa("bylonis-admin"), all},
		{"editor ve todo", 200, sa("bylonis-editor"), all},
		{"rol propio ve todo", 200, sa("auditor-de-la-hija"), all},
		{"viewer mas otro rol ve todo", 200, sa("bylonis-viewer", "bylonis-editor"), all},
		{"sin roles en la respuesta ve todo", 200, `{"data":{"id":"1","orgId":"o","name":"sa"}}`, all},
		{"el usuario tambien: viewer", 200, `{"data":{"id":"1","orgId":"o","displayName":"u","userRoles":[{"role":{"name":"bylonis-viewer"}}]}}`, viewerOnly},
		{"identidad ilegible ve todo", 500, `boom`, all},
		{"401 ve todo", 401, `{}`, all},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := filterFor(t, c.status, c.body); !equal(got, c.want) {
				t.Fatalf("got %v, want %v", got, c.want)
			}
		})
	}
}

func TestToolFilterWithoutHandlerKeepsEverything(t *testing.T) {
	m := &MCPServer{}
	if got := names(m.toolFilter(context.Background(), catalog())); len(got) != 3 {
		t.Fatalf("got %v", got)
	}
}
