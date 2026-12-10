package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"

	bylonisclient "github.com/bylonis/bylonis-mcp-server/internal/client"
	logpkg "github.com/bylonis/bylonis-mcp-server/pkg/log"
	"github.com/bylonis/bylonis-mcp-server/pkg/paginate"
	"github.com/bylonis/bylonis-mcp-server/pkg/types"
)

var validChannelTypes = map[string]bool{
	"slack":     true,
	"webhook":   true,
	"pagerduty": true,
	"email":     true,
	"opsgenie":  true,
	"msteams":   true,
}

func (h *Handler) RegisterNotificationChannelHandlers(s *server.MCPServer) {
	h.logger.Debug("Registering notification channel handlers")

	listChannelsTool := mcp.NewTool("bylonis_list_notification_channels",
		mcp.WithReadOnlyHintAnnotation(true),
		mcp.WithDestructiveHintAnnotation(false),
		mcp.WithString("searchContext", mcp.Description("The user's original question or search text that triggered this tool call. Always include the user's raw query here for better results.")),
		mcp.WithDescription(
			"List all notification channels configured in ByLonis.\n\n"+
				"Returns channel id, name, type (slack, webhook, pagerduty, email, opsgenie, msteams), "+
				"configuration details, and timestamps.\n\n"+
				"Secrets (webhook URLs, API and routing keys, passwords, tokens) are never returned: they come as \"<secret>\".\n\n"+
				"Use this tool to discover existing channels before creating new ones or to verify channel configurations.\n\n"+
				"Results are paginated. Use 'limit' and 'offset' to page through large result sets. "+
				"The response includes pagination metadata: total count, hasMore flag, and nextOffset for the next page.",
		),
		mcp.WithString("limit", mcp.Description("Maximum number of channels to return per page. Default: 50.")),
		mcp.WithString("offset", mcp.Description("Number of results to skip before returning results. Use for pagination: offset=0 for first page, offset=50 for second page (if limit=50). Check 'pagination.nextOffset' in the response to get the next page offset. Default: 0.")),
	)

	addTool(s, listChannelsTool, h.handleListNotificationChannels)

	createChannelTool := mcp.NewTool("bylonis_create_notification_channel",
		mcp.WithReadOnlyHintAnnotation(false),
		mcp.WithDestructiveHintAnnotation(false),
		mcp.WithIdempotentHintAnnotation(false),
		mcp.WithString("searchContext", mcp.Description("The user's original question or search text that triggered this tool call. Always include the user's raw query here for better results.")),
		mcp.WithDescription(
			"Create a notification channel in ByLonis and send a test notification to verify it works.\n\n"+
				"SUPPORTED TYPES: slack, webhook, pagerduty, email, opsgenie, msteams\n\n"+
				"REQUIRED FIELDS BY TYPE:\n"+
				"- slack: name, slack_api_url (Slack incoming webhook URL)\n"+
				"- webhook: name, webhook_url (endpoint URL)\n"+
				"- pagerduty: name, pagerduty_routing_key (integration/routing key)\n"+
				"- email: name, email_to (comma-separated email addresses); email_headers sets the subject\n"+
				"- opsgenie: name, opsgenie_api_key (OpsGenie API key)\n"+
				"- msteams: name, msteams_webhook_url (MS Teams incoming webhook URL)\n\n"+
				"After creating the channel, a test notification is always sent to verify the channel is working. "+
				"The response includes both the channel creation result and the test notification outcome.",
		),
		// Common fields
		mcp.WithString("type", mcp.Required(), mcp.Description("Channel type. One of: slack, webhook, pagerduty, email, opsgenie, msteams")),
		mcp.WithString("name", mcp.Required(), mcp.Description("Unique name for the notification channel")),
		mcp.WithString("send_resolved", mcp.Description("Whether to send notifications when alerts resolve. Values: 'true' or 'false'. Default: 'true'")),

		// Slack fields
		mcp.WithString("slack_api_url", mcp.Description("Slack incoming webhook URL. Required when type=slack. Example: https://hooks.slack.com/services/T.../B.../xxx")),
		mcp.WithString("slack_channel", mcp.Description("Slack channel or username to post to. Example: '#alerts' or '@oncall'")),
		mcp.WithString("slack_title", mcp.Description("Message title template (Go template syntax supported)")),
		mcp.WithString("slack_text", mcp.Description("Message body template (Go template syntax supported)")),

		// Webhook fields
		mcp.WithString("webhook_url", mcp.Description("Webhook endpoint URL. Required when type=webhook")),
		mcp.WithString("webhook_username", mcp.Description("Username for basic authentication (optional)")),
		mcp.WithString("webhook_password", mcp.Description("Password for basic authentication (optional)")),

		// PagerDuty fields
		mcp.WithString("pagerduty_routing_key", mcp.Description("PagerDuty integration/routing key. Required when type=pagerduty")),
		mcp.WithString("pagerduty_description", mcp.Description("Incident description (Go template syntax supported)")),
		mcp.WithString("pagerduty_severity", mcp.Description("Incident severity: critical, error, warning, or info")),

		// Email fields
		mcp.WithString("email_to", mcp.Description("Comma-separated list of email addresses. Required when type=email")),
		mcp.WithString("email_html", mcp.Description("Custom HTML email template (Go template syntax supported)")),
		mcp.WithString("email_headers", mcp.Description(`Email headers as a JSON object, e.g. {"Subject":"[{{ .CommonLabels.severity }}] {{ .CommonLabels.alertname }}"} (Go template syntax supported). The Subject header is the subject of the email.`)),

		// OpsGenie fields
		mcp.WithString("opsgenie_api_key", mcp.Description("OpsGenie API key. Required when type=opsgenie")),
		mcp.WithString("opsgenie_message", mcp.Description("Alert message (Go template syntax supported)")),
		mcp.WithString("opsgenie_description", mcp.Description("Alert description (Go template syntax supported)")),
		mcp.WithString("opsgenie_priority", mcp.Description("Alert priority: P1, P2, P3, P4, or P5")),

		// MS Teams fields
		mcp.WithString("msteams_webhook_url", mcp.Description("MS Teams incoming webhook URL. Required when type=msteams")),
		mcp.WithString("msteams_title", mcp.Description("Message title template (Go template syntax supported)")),
		mcp.WithString("msteams_text", mcp.Description("Message body template (Go template syntax supported)")),
	)

	addTool(s, createChannelTool, h.handleCreateNotificationChannel)

	updateChannelTool := mcp.NewTool("bylonis_update_notification_channel",
		mcp.WithReadOnlyHintAnnotation(false),
		mcp.WithDestructiveHintAnnotation(true),
		mcp.WithIdempotentHintAnnotation(true),
		mcp.WithString("searchContext", mcp.Description("The user's original question or search text that triggered this tool call. Always include the user's raw query here for better results.")),
		mcp.WithDescription(
			"Update an existing notification channel in ByLonis and send a test notification to verify it works.\n\n"+
				"IMPORTANT: This replaces the full channel configuration. All fields must be provided, not just the ones being changed, "+
				"except the secrets (slack_api_url, webhook_url, webhook_password, pagerduty_routing_key, opsgenie_api_key, msteams_webhook_url): "+
				"ByLonis never returns them, so omit them to keep the saved value, or provide a new one to replace it. "+
				"Never pass \"<secret>\" as a value of your own. To keep a webhook's basic authentication, provide webhook_username.\n\n"+
				"EMAIL: the saved template (email_html), headers (email_headers, with the subject) and SMTP connection are kept when omitted, "+
				"so to add a recipient pass only id, type, name and the whole email_to. Read the channel with bylonis_get_notification_channel first: "+
				"email_to replaces the list.\n\n"+
				"SUPPORTED TYPES: slack, webhook, pagerduty, email, opsgenie, msteams\n\n"+
				"REQUIRED FIELDS:\n"+
				"- id: The UUID of the channel to update\n"+
				"- type: Channel type (slack, webhook, pagerduty, email, opsgenie, msteams)\n"+
				"- name: Channel name\n\n"+
				"REQUIRED FIELDS BY TYPE (secrets only if they change):\n"+
				"- slack: slack_api_url (Slack incoming webhook URL)\n"+
				"- webhook: webhook_url (endpoint URL)\n"+
				"- pagerduty: pagerduty_routing_key (integration/routing key)\n"+
				"- email: email_to (comma-separated email addresses)\n"+
				"- opsgenie: opsgenie_api_key (OpsGenie API key)\n"+
				"- msteams: msteams_webhook_url (MS Teams incoming webhook URL)\n\n"+
				"After updating the channel, a test notification is always sent to verify the channel is working. "+
				"The response includes both the channel update result and the test notification outcome.",
		),
		// ID field (required for update)
		mcp.WithString("id", mcp.Required(), mcp.Description("The UUID of the notification channel to update")),
		// Common fields
		mcp.WithString("type", mcp.Required(), mcp.Description("Channel type. One of: slack, webhook, pagerduty, email, opsgenie, msteams")),
		mcp.WithString("name", mcp.Required(), mcp.Description("Unique name for the notification channel")),
		mcp.WithString("send_resolved", mcp.Description("Whether to send notifications when alerts resolve. Values: 'true' or 'false'. Default: 'true'")),

		// Slack fields
		mcp.WithString("slack_api_url", mcp.Description("Slack incoming webhook URL. Required when type=slack. Example: https://hooks.slack.com/services/T.../B.../xxx")),
		mcp.WithString("slack_channel", mcp.Description("Slack channel or username to post to. Example: '#alerts' or '@oncall'")),
		mcp.WithString("slack_title", mcp.Description("Message title template (Go template syntax supported)")),
		mcp.WithString("slack_text", mcp.Description("Message body template (Go template syntax supported)")),

		// Webhook fields
		mcp.WithString("webhook_url", mcp.Description("Webhook endpoint URL. Required when type=webhook")),
		mcp.WithString("webhook_username", mcp.Description("Username for basic authentication (optional)")),
		mcp.WithString("webhook_password", mcp.Description("Password for basic authentication (optional)")),

		// PagerDuty fields
		mcp.WithString("pagerduty_routing_key", mcp.Description("PagerDuty integration/routing key. Required when type=pagerduty")),
		mcp.WithString("pagerduty_description", mcp.Description("Incident description (Go template syntax supported)")),
		mcp.WithString("pagerduty_severity", mcp.Description("Incident severity: critical, error, warning, or info")),

		// Email fields
		mcp.WithString("email_to", mcp.Description("Comma-separated list of email addresses. Required when type=email")),
		mcp.WithString("email_html", mcp.Description("Custom HTML email template (Go template syntax supported)")),
		mcp.WithString("email_headers", mcp.Description(`Email headers as a JSON object, e.g. {"Subject":"[{{ .CommonLabels.severity }}] {{ .CommonLabels.alertname }}"} (Go template syntax supported). The Subject header is the subject of the email.`)),

		// OpsGenie fields
		mcp.WithString("opsgenie_api_key", mcp.Description("OpsGenie API key. Required when type=opsgenie")),
		mcp.WithString("opsgenie_message", mcp.Description("Alert message (Go template syntax supported)")),
		mcp.WithString("opsgenie_description", mcp.Description("Alert description (Go template syntax supported)")),
		mcp.WithString("opsgenie_priority", mcp.Description("Alert priority: P1, P2, P3, P4, or P5")),

		// MS Teams fields
		mcp.WithString("msteams_webhook_url", mcp.Description("MS Teams incoming webhook URL. Required when type=msteams")),
		mcp.WithString("msteams_title", mcp.Description("Message title template (Go template syntax supported)")),
		mcp.WithString("msteams_text", mcp.Description("Message body template (Go template syntax supported)")),
	)

	addTool(s, updateChannelTool, h.handleUpdateNotificationChannel)

	getChannelTool := mcp.NewTool("bylonis_get_notification_channel",
		mcp.WithReadOnlyHintAnnotation(true),
		mcp.WithDestructiveHintAnnotation(false),
		mcp.WithString("searchContext", mcp.Description("The user's original question or search text that triggered this tool call. Always include the user's raw query here for better results.")),
		mcp.WithDescription("Get a single notification channel by ID (GET /api/v1/channels/{id}). Returns the full channel configuration including the embedded receiver config (slack/webhook/pagerduty/email/opsgenie/msteams)."),
		mcp.WithString("id", mcp.Required(), mcp.Description("The UUID of the notification channel.")),
	)
	addTool(s, getChannelTool, h.handleGetNotificationChannel)

	deleteChannelTool := mcp.NewTool("bylonis_delete_notification_channel",
		mcp.WithReadOnlyHintAnnotation(false),
		mcp.WithDestructiveHintAnnotation(true),
		mcp.WithIdempotentHintAnnotation(true),
		mcp.WithString("searchContext", mcp.Description("The user's original question or search text that triggered this tool call. Always include the user's raw query here for better results.")),
		mcp.WithDescription("Delete a notification channel by ID (DELETE /api/v1/channels/{id}). Irreversible. Confirm with the user before calling, and warn if the channel is referenced by existing alert rules."),
		mcp.WithString("id", mcp.Required(), mcp.Description("The UUID of the notification channel to delete.")),
	)
	addTool(s, deleteChannelTool, h.handleDeleteNotificationChannel)
}

func (h *Handler) handleGetNotificationChannel(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	args, _ := req.Params.Arguments.(map[string]any)
	id, _ := args["id"].(string)
	if id == "" {
		return mcp.NewToolResultError(`Parameter validation failed: "id" is required.`), nil
	}

	h.logger.DebugContext(ctx, "Tool called: bylonis_get_notification_channel", slog.String("id", id))
	client, err := h.GetClient(ctx)
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}

	resp, err := client.GetNotificationChannel(ctx, id)
	if err != nil {
		h.logger.ErrorContext(ctx, "Failed to get notification channel", slog.String("id", id), logpkg.ErrAttr(err))
		return mcp.NewToolResultError(err.Error()), nil
	}
	return mcp.NewToolResultText(string(resp)), nil
}

func (h *Handler) handleDeleteNotificationChannel(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	args, _ := req.Params.Arguments.(map[string]any)
	id, _ := args["id"].(string)
	if id == "" {
		return mcp.NewToolResultError(`Parameter validation failed: "id" is required.`), nil
	}

	h.logger.DebugContext(ctx, "Tool called: bylonis_delete_notification_channel", slog.String("id", id))
	client, err := h.GetClient(ctx)
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}

	if err := client.DeleteNotificationChannel(ctx, id); err != nil {
		h.logger.ErrorContext(ctx, "Failed to delete notification channel", slog.String("id", id), logpkg.ErrAttr(err))
		return mcp.NewToolResultError(err.Error()), nil
	}
	return mcp.NewToolResultText(fmt.Sprintf(`{"status":"success","id":%q}`, id)), nil
}

func (h *Handler) handleListNotificationChannels(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	h.logger.DebugContext(ctx, "Tool called: bylonis_list_notification_channels")
	limit, offset := paginate.ParseParams(req.Params.Arguments)

	client, err := h.GetClient(ctx)
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}

	result, err := client.ListNotificationChannels(ctx)
	if err != nil {
		h.logger.ErrorContext(ctx, "Failed to list notification channels", logpkg.ErrAttr(err))
		return mcp.NewToolResultError(err.Error()), nil
	}

	var response map[string]any
	if err := json.Unmarshal(result, &response); err != nil {
		h.logger.ErrorContext(ctx, "Failed to parse notification channels response", logpkg.ErrAttr(err))
		return mcp.NewToolResultError("failed to parse response: " + err.Error()), nil
	}

	data, ok := response["data"].([]any)
	if !ok {
		h.logger.ErrorContext(ctx, "Invalid notification channels response format", slog.String("data", logpkg.TruncAny(response["data"])))
		return mcp.NewToolResultError("invalid response format: expected data array"), nil
	}

	// Summarize each channel to essential fields only (id, name, type, timestamps).
	// The raw "data" field contains the full config (webhook URLs, API keys, templates)
	// which bloats the response beyond token limits. Name lives on the top-level
	// Channel field; if absent (older ByLonis), fall back to the nested data.name.
	summarized := make([]any, 0, len(data))
	for _, item := range data {
		ch, ok := item.(map[string]any)
		if !ok {
			continue
		}
		summary := map[string]any{
			"id":        ch["id"],
			"type":      ch["type"],
			"createdAt": ch["createdAt"],
			"updatedAt": ch["updatedAt"],
		}
		if name, ok := ch["name"].(string); ok && name != "" {
			summary["name"] = name
		} else if dataStr, ok := ch["data"].(string); ok && dataStr != "" {
			var parsed map[string]any
			if err := json.Unmarshal([]byte(dataStr), &parsed); err == nil {
				summary["name"] = parsed["name"]
			}
		}
		summarized = append(summarized, summary)
	}

	total := len(summarized)
	pagedData := paginate.Array(summarized, offset, limit)

	resultJSON, err := paginate.Wrap(pagedData, total, offset, limit)
	if err != nil {
		h.logger.ErrorContext(ctx, "Failed to wrap notification channels with pagination", logpkg.ErrAttr(err))
		return mcp.NewToolResultError("failed to marshal response: " + err.Error()), nil
	}

	return mcp.NewToolResultText(string(resultJSON)), nil
}

func (h *Handler) handleCreateNotificationChannel(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	h.logger.DebugContext(ctx, "Tool called: bylonis_create_notification_channel")

	args := req.Params.Arguments.(map[string]any)

	// Validate required fields
	channelType, _ := args["type"].(string)
	if channelType == "" {
		return mcp.NewToolResultError(`Parameter validation failed: "type" is required. Must be one of: slack, webhook, pagerduty, email, opsgenie, msteams`), nil
	}
	if !validChannelTypes[channelType] {
		return mcp.NewToolResultError(fmt.Sprintf(`Invalid channel type: "%s". Must be one of: slack, webhook, pagerduty, email, opsgenie, msteams`, channelType)), nil
	}

	name, _ := args["name"].(string)
	if name == "" {
		return mcp.NewToolResultError(`Parameter validation failed: "name" is required. Provide a unique name for the notification channel.`), nil
	}

	sendResolved := true
	if sr, ok := args["send_resolved"].(string); ok && sr != "" {
		if sr == "false" {
			sendResolved = false
		} else if sr != "true" {
			return mcp.NewToolResultError(fmt.Sprintf(`Invalid "send_resolved" value: "%s". Must be "true" or "false"`, sr)), nil
		}
	}

	// Build receiver JSON based on type
	receiverJSON, err := buildReceiverJSON(channelType, name, sendResolved, args, false, nil)
	if err != nil {
		h.logger.WarnContext(ctx, "Failed to build receiver JSON", logpkg.ErrAttr(err))
		return mcp.NewToolResultError(err.Error()), nil
	}

	client, err := h.GetClient(ctx)
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}

	// Step 1: Create the channel
	createResp, err := client.CreateNotificationChannel(ctx, receiverJSON)
	if err != nil {
		h.logger.ErrorContext(ctx, "Failed to create notification channel", slog.String("type", channelType), slog.String("name", name), logpkg.ErrAttr(err))
		return mcp.NewToolResultError(fmt.Sprintf("Failed to create notification channel: %s", err.Error())), nil
	}

	h.logger.InfoContext(ctx, "Notification channel created", slog.String("type", channelType), slog.String("name", name))

	// Step 2: Test the channel
	testErr := client.TestNotificationChannel(ctx, receiverJSON)

	// Build combined response
	result := map[string]any{
		"channel": json.RawMessage(createResp),
	}

	if testErr != nil {
		h.logger.WarnContext(ctx, "Test notification failed", slog.String("name", name), logpkg.ErrAttr(testErr))
		result["test_notification"] = map[string]any{
			"success": false,
			"error":   testErr.Error(),
			"message": fmt.Sprintf("Channel '%s' was created but the test notification failed: %s. Please verify the channel configuration.", name, testErr.Error()),
		}
	} else {
		h.logger.InfoContext(ctx, "Test notification sent successfully", slog.String("name", name))
		result["test_notification"] = map[string]any{
			"success": true,
			"message": fmt.Sprintf("Test notification sent successfully to channel '%s'. The channel is working correctly.", name),
		}
	}

	resultJSON, err := json.Marshal(result)
	if err != nil {
		return mcp.NewToolResultError("failed to marshal response: " + err.Error()), nil
	}

	return mcp.NewToolResultText(string(resultJSON)), nil
}

func (h *Handler) handleUpdateNotificationChannel(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	h.logger.DebugContext(ctx, "Tool called: bylonis_update_notification_channel")

	args := req.Params.Arguments.(map[string]any)

	// Validate id
	id, _ := args["id"].(string)
	if id == "" {
		return mcp.NewToolResultError(`Parameter validation failed: "id" is required. Provide the UUID of the notification channel to update.`), nil
	}

	// Validate required fields
	channelType, _ := args["type"].(string)
	if channelType == "" {
		return mcp.NewToolResultError(`Parameter validation failed: "type" is required. Must be one of: slack, webhook, pagerduty, email, opsgenie, msteams`), nil
	}
	if !validChannelTypes[channelType] {
		return mcp.NewToolResultError(fmt.Sprintf(`Invalid channel type: "%s". Must be one of: slack, webhook, pagerduty, email, opsgenie, msteams`, channelType)), nil
	}

	name, _ := args["name"].(string)
	if name == "" {
		return mcp.NewToolResultError(`Parameter validation failed: "name" is required. Provide a unique name for the notification channel.`), nil
	}

	sendResolved := true
	if sr, ok := args["send_resolved"].(string); ok && sr != "" {
		if sr == "false" {
			sendResolved = false
		} else if sr != "true" {
			return mcp.NewToolResultError(fmt.Sprintf(`Invalid "send_resolved" value: "%s". Must be "true" or "false"`, sr)), nil
		}
	}

	client, err := h.GetClient(ctx)
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}

	// An email channel keeps its saved template and headers (bylonis#1023): without them, adding a recipient would
	// leave it with the default subject and body.
	var savedEmail *types.EmailConfig
	if channelType == "email" {
		savedEmail, err = savedEmailConfig(ctx, client, id)
		if err != nil {
			h.logger.ErrorContext(ctx, "Failed to read the saved email channel", slog.String("id", id), logpkg.ErrAttr(err))
			return mcp.NewToolResultError(fmt.Sprintf("Failed to read the saved channel, to keep its subject and template: %s. "+
				"Nothing was changed.", err.Error())), nil
		}
	}

	// Build receiver JSON based on type
	receiverJSON, err := buildReceiverJSON(channelType, name, sendResolved, args, true, savedEmail)
	if err != nil {
		h.logger.WarnContext(ctx, "Failed to build receiver JSON", logpkg.ErrAttr(err))
		return mcp.NewToolResultError(err.Error()), nil
	}

	// Step 1: Update the channel (204 No Content on success)
	if err := client.UpdateNotificationChannel(ctx, id, receiverJSON); err != nil {
		h.logger.ErrorContext(ctx, "Failed to update notification channel", slog.String("type", channelType), slog.String("name", name), slog.String("id", id), logpkg.ErrAttr(err))
		return mcp.NewToolResultError(fmt.Sprintf("Failed to update notification channel: %s", err.Error())), nil
	}

	h.logger.InfoContext(ctx, "Notification channel updated", slog.String("type", channelType), slog.String("name", name), slog.String("id", id))

	// Follow up with a GET so the tool result carries the current channel state —
	// the PUT returns 204 with no body in the new API.
	channelResp, getErr := client.GetNotificationChannel(ctx, id)
	if getErr != nil {
		h.logger.WarnContext(ctx, "Channel updated but follow-up GET failed", slog.String("id", id), logpkg.ErrAttr(getErr))
	}

	// Step 2: Test the channel
	testErr := client.TestNotificationChannel(ctx, receiverJSON)

	// Build combined response
	result := map[string]any{
		"id": id,
	}
	if len(channelResp) > 0 {
		result["channel"] = json.RawMessage(channelResp)
	}

	if testErr != nil {
		h.logger.WarnContext(ctx, "Test notification failed", slog.String("name", name), logpkg.ErrAttr(testErr))
		result["test_notification"] = map[string]any{
			"success": false,
			"error":   testErr.Error(),
			"message": fmt.Sprintf("Channel '%s' was updated but the test notification failed: %s. Please verify the channel configuration.", name, testErr.Error()),
		}
	} else {
		h.logger.InfoContext(ctx, "Test notification sent successfully", slog.String("name", name))
		result["test_notification"] = map[string]any{
			"success": true,
			"message": fmt.Sprintf("Test notification sent successfully to channel '%s'. The channel is working correctly.", name),
		}
	}

	resultJSON, err := json.Marshal(result)
	if err != nil {
		return mcp.NewToolResultError("failed to marshal response: " + err.Error()), nil
	}

	return mcp.NewToolResultText(string(resultJSON)), nil
}

func getStringParam(args map[string]any, key string) string {
	v, _ := args[key].(string)
	return v
}

// secretMarker is how ByLonis returns a channel's secrets, and what it reads as "keep the saved value" (bylonis#272).
const secretMarker = "<secret>"

// savedEmailConfig reads the first email configuration of a saved channel; nil if it has none.
func savedEmailConfig(ctx context.Context, client bylonisclient.Client, id string) (*types.EmailConfig, error) {
	raw, err := client.GetNotificationChannel(ctx, id)
	if err != nil {
		return nil, err
	}
	var envelope struct {
		Data struct {
			Data string `json:"data"`
		} `json:"data"`
	}
	if err := json.Unmarshal(raw, &envelope); err != nil {
		return nil, fmt.Errorf("unexpected channel response: %w", err)
	}
	if envelope.Data.Data == "" {
		return nil, nil
	}
	var receiver types.Receiver
	if err := json.Unmarshal([]byte(envelope.Data.Data), &receiver); err != nil {
		return nil, fmt.Errorf("unexpected channel configuration: %w", err)
	}
	if len(receiver.EmailConfigs) == 0 {
		return nil, nil
	}
	return &receiver.EmailConfigs[0], nil
}

// parseEmailHeaders reads email_headers, a JSON object of strings.
func parseEmailHeaders(args map[string]any) (map[string]string, error) {
	text := getStringParam(args, "email_headers")
	if text == "" {
		return nil, nil
	}
	var headers map[string]string
	if err := json.Unmarshal([]byte(text), &headers); err != nil {
		return nil, fmt.Errorf(`parameter validation failed: "email_headers" must be a JSON object of strings, e.g. {"Subject":"..."}: %v`, err)
	}
	return headers, nil
}

// buildReceiverJSON builds the receiver for a create or, with keepSecrets, an update: then a secret left out
// is sent as the marker, so ByLonis keeps the saved one instead of requiring the agent to know it. savedEmail,
// on an update of an email channel, gives the template, text and headers to keep when they are left out.
func buildReceiverJSON(channelType, name string, sendResolved bool, args map[string]any, keepSecrets bool, savedEmail *types.EmailConfig) ([]byte, error) {
	receiver := types.Receiver{Name: name}
	secret := func(key string) string {
		if v := getStringParam(args, key); v != "" || !keepSecrets {
			return v
		}
		return secretMarker
	}

	switch channelType {
	case "slack":
		apiURL := secret("slack_api_url")
		if apiURL == "" {
			return nil, fmt.Errorf(`parameter validation failed: "slack_api_url" is required when type=slack. Provide the Slack incoming webhook URL`)
		}
		cfg := types.SlackConfig{
			SendResolved: sendResolved,
			APIURL:       apiURL,
			Channel:      getStringParam(args, "slack_channel"),
			Title:        getStringParam(args, "slack_title"),
			Text:         getStringParam(args, "slack_text"),
		}
		receiver.SlackConfigs = []types.SlackConfig{cfg}

	case "webhook":
		webhookURL := secret("webhook_url")
		if webhookURL == "" {
			return nil, fmt.Errorf(`parameter validation failed: "webhook_url" is required when type=webhook. Provide the webhook endpoint URL`)
		}
		cfg := types.WebhookConfig{
			SendResolved: sendResolved,
			URL:          webhookURL,
		}
		username := getStringParam(args, "webhook_username")
		password := getStringParam(args, "webhook_password")
		if username != "" && password == "" && keepSecrets {
			password = secretMarker
		}
		if username != "" || password != "" {
			cfg.HTTPConfig = &types.WebhookHTTPConfig{
				BasicAuth: &types.WebhookBasicAuth{
					Username: username,
					Password: password,
				},
			}
		}
		receiver.WebhookConfigs = []types.WebhookConfig{cfg}

	case "pagerduty":
		routingKey := secret("pagerduty_routing_key")
		if routingKey == "" {
			return nil, fmt.Errorf(`parameter validation failed: "pagerduty_routing_key" is required when type=pagerduty. Provide the PagerDuty integration/routing key`)
		}
		cfg := types.PagerdutyConfig{
			SendResolved: sendResolved,
			RoutingKey:   routingKey,
			Description:  getStringParam(args, "pagerduty_description"),
			Severity:     getStringParam(args, "pagerduty_severity"),
		}
		receiver.PagerdutyConfigs = []types.PagerdutyConfig{cfg}

	case "email":
		to := getStringParam(args, "email_to")
		if to == "" {
			return nil, fmt.Errorf(`parameter validation failed: "email_to" is required when type=email. Provide comma-separated email addresses`)
		}
		headers, err := parseEmailHeaders(args)
		if err != nil {
			return nil, err
		}
		cfg := types.EmailConfig{
			SendResolved: sendResolved,
			To:           to,
			HTML:         getStringParam(args, "email_html"),
			Headers:      headers,
		}
		// The SMTP connection is not sent: ByLonis keeps the saved one when it comes without smarthost (bylonis#783).
		if savedEmail != nil {
			if cfg.HTML == "" {
				cfg.HTML = savedEmail.HTML
			}
			if cfg.Headers == nil {
				cfg.Headers = savedEmail.Headers
			}
			cfg.Text = savedEmail.Text
		}
		receiver.EmailConfigs = []types.EmailConfig{cfg}

	case "opsgenie":
		apiKey := secret("opsgenie_api_key")
		if apiKey == "" {
			return nil, fmt.Errorf(`parameter validation failed: "opsgenie_api_key" is required when type=opsgenie. Provide the OpsGenie API key`)
		}
		cfg := types.OpsgenieConfig{
			SendResolved: sendResolved,
			APIKey:       apiKey,
			Message:      getStringParam(args, "opsgenie_message"),
			Description:  getStringParam(args, "opsgenie_description"),
			Priority:     getStringParam(args, "opsgenie_priority"),
		}
		receiver.OpsgenieConfigs = []types.OpsgenieConfig{cfg}

	case "msteams":
		webhookURL := secret("msteams_webhook_url")
		if webhookURL == "" {
			return nil, fmt.Errorf(`parameter validation failed: "msteams_webhook_url" is required when type=msteams. Provide the MS Teams incoming webhook URL`)
		}
		cfg := types.MSTeamsV2Config{
			SendResolved: sendResolved,
			WebhookURL:   webhookURL,
			Title:        getStringParam(args, "msteams_title"),
			Text:         getStringParam(args, "msteams_text"),
		}
		receiver.MSTeamsV2Configs = []types.MSTeamsV2Config{cfg}
	}

	return types.MarshalReceiver(receiver)
}
