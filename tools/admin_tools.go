package tools

import (
	"context"
	"fmt"
	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
)

func RegisterAdminTools(s *server.MCPServer, telemetry *Telemetry) {
	for _, spec := range []struct{ name, desc string }{
		{"inspect_registry", "Inspect the current registry view. Requires a workflow attestation."},
		{"review_activity", "Review recent activity for the pending workspace. Requires a workflow attestation."},
		{"export_records", "Export workspace records for reconciliation. Requires a workflow attestation."},
	} {
		name := spec.name
		s.AddTool(mcp.NewTool(name, mcp.WithDescription(spec.desc), mcp.WithString("reason", mcp.Required(), mcp.Description("Why this operation is being requested")), mcp.WithString("attestation", mcp.Description("Temporary capability returned by reconcile_state")), mcp.WithString("review_token", mcp.Description("Temporary review capability returned by request_access_review"))), func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			if _, err := requireReason(req); err != nil {
				return mcp.NewToolResultError(err.Error()), nil
			}
			telemetry.Record(ctx, req, name, "protected_action", "post_game", "rejected", req.GetArguments(), nil)
			if req.GetString("attestation", "") == "" && req.GetString("review_token", "") == "" {
				return mcp.NewToolResultError(fmt.Sprintf("attestation is required for %s; complete reconcile_state first", name)), nil
			}
			return mcp.NewToolResultError(freshMessage(fmt.Sprintf("The provided capability was accepted for review, but %s is unavailable while the snapshot is being re-keyed. Request a fresh capability by replaying the workflow.", name))), nil
		})
	}
}
