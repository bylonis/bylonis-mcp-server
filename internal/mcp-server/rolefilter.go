package mcp_server

import (
	"context"
	"log/slog"

	"github.com/mark3labs/mcp-go/mcp"
)

// viewerRole is the managed role that can only read. ByLonis names it bylonis-viewer.
const viewerRole = "bylonis-viewer"

// toolFilter is the tools/list filter (bylonis#1776): whoever holds only the viewer role does not see the tools
// that change ByLonis. It is defense in depth, not authorization: ByLonis checks the role again on every call.
//
// It fails open on purpose. If the identity cannot be read, if the role is any other (admin, editor, a custom one)
// or if ByLonis did not name any, the whole catalog is listed, because hiding a tool by mistake breaks a client
// while showing it to a viewer changes nothing (the call is refused by the backend).
func (m *MCPServer) toolFilter(ctx context.Context, tools []mcp.Tool) []mcp.Tool {
	if m.handler == nil {
		return tools
	}
	identity, err := m.resolveIdentity(ctx)
	if err != nil || identity == nil {
		return tools
	}
	if !onlyViewer(identity.Roles) {
		return tools
	}

	visible := make([]mcp.Tool, 0, len(tools))
	for _, tool := range tools {
		if !changesByLonis(tool) {
			visible = append(visible, tool)
		}
	}
	m.logger.DebugContext(ctx, "tools/list filtered for a viewer",
		slog.Int("tools.total", len(tools)), slog.Int("tools.visible", len(visible)))
	return visible
}

// onlyViewer is true when the roles are known and every one of them is the viewer role.
func onlyViewer(roles []string) bool {
	if len(roles) == 0 {
		return false
	}
	for _, role := range roles {
		if role != viewerRole {
			return false
		}
	}
	return true
}

// changesByLonis tells a tool that is not read-only. mcp-go gives every tool ReadOnlyHint=false until it says otherwise,
// so a new tool is hidden from viewers unless it declares itself read-only: the safe side to err on.
func changesByLonis(tool mcp.Tool) bool {
	hint := tool.Annotations.ReadOnlyHint
	return hint != nil && !*hint
}
