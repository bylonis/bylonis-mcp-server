package client

import (
	"context"
	"encoding/json"
	"net/url"

	"github.com/bylonis/bylonis-mcp-server/pkg/types"
)

// Client defines the interface for interacting with the ByLonis API.
// Handler code depends on this interface, enabling mock-based unit testing.
type Client interface {
	GetAnalyticsIdentity(ctx context.Context) (*AnalyticsIdentity, error)
	ListMetrics(ctx context.Context, start, end int64, limit int, searchText, source string) (json.RawMessage, error)
	ListAlerts(ctx context.Context, params types.ListAlertsParams) (json.RawMessage, error)
	ListAlertRules(ctx context.Context) (json.RawMessage, error)
	GetAlertByRuleID(ctx context.Context, ruleID string) (json.RawMessage, error)
	GetAlertHistory(ctx context.Context, ruleID string, req types.AlertHistoryRequest) (json.RawMessage, error)
	ListDashboards(ctx context.Context) (json.RawMessage, error)
	GetDashboard(ctx context.Context, uuid string) (json.RawMessage, error)
	CreateDashboard(ctx context.Context, dashboard types.Dashboard) (json.RawMessage, error)
	UpdateDashboard(ctx context.Context, id string, dashboard types.Dashboard) error
	CreateDashboardRaw(ctx context.Context, dashboardJSON []byte) (json.RawMessage, error)
	UpdateDashboardRaw(ctx context.Context, id string, dashboardJSON []byte) error
	DeleteDashboard(ctx context.Context, id string) error
	ListServices(ctx context.Context, start, end string) (json.RawMessage, error)
	GetServiceTopOperations(ctx context.Context, start, end, service string, tags json.RawMessage) (json.RawMessage, error)
	QueryBuilderV5(ctx context.Context, body []byte) (json.RawMessage, error)
	ListViews(ctx context.Context, sourcePage, name, category string) (json.RawMessage, error)
	GetView(ctx context.Context, viewID string) (json.RawMessage, error)
	CreateView(ctx context.Context, body []byte) (json.RawMessage, error)
	UpdateView(ctx context.Context, viewID string, body []byte) (json.RawMessage, error)
	DeleteView(ctx context.Context, viewID string) (json.RawMessage, error)
	GetFieldKeys(ctx context.Context, signal, metricName, searchText, fieldContext, fieldDataType, source string) (json.RawMessage, error)
	GetFieldValues(ctx context.Context, signal, name, metricName, searchText, source string) (json.RawMessage, error)
	GetTraceDetails(ctx context.Context, traceID string, includeSpans bool, startTime, endTime int64) (json.RawMessage, error)
	CreateAlertRule(ctx context.Context, alertJSON []byte) (json.RawMessage, error)
	UpdateAlertRule(ctx context.Context, ruleID string, alertJSON []byte) error
	DeleteAlertRule(ctx context.Context, ruleID string) error
	// Ventanas de mantenimiento (downtime schedules) y reconocimientos de alertas (bylonis#1052).
	CreateDowntimeSchedule(ctx context.Context, body []byte) (json.RawMessage, error)
	DeleteDowntimeSchedule(ctx context.Context, id string) error
	AcknowledgeAlert(ctx context.Context, body []byte) (json.RawMessage, error)
	ListNotificationChannels(ctx context.Context) (json.RawMessage, error)
	GetNotificationChannel(ctx context.Context, id string) (json.RawMessage, error)
	CreateNotificationChannel(ctx context.Context, receiverJSON []byte) (json.RawMessage, error)
	UpdateNotificationChannel(ctx context.Context, id string, receiverJSON []byte) error
	DeleteNotificationChannel(ctx context.Context, id string) error
	TestNotificationChannel(ctx context.Context, receiverJSON []byte) error
	// GetFleet reads the inventory and Fleet Control of ByLonis (bylonis#463): a GET under /api/v1/inventory/ or
	// /api/v1/fleet/, nothing else.
	GetFleet(ctx context.Context, path string, query url.Values) (json.RawMessage, error)
	// GetCapacityResources reads the capacity view of ByLonis (bylonis#893, bylonis#1091).
	GetCapacityResources(ctx context.Context, query url.Values) (json.RawMessage, error)
	// PostFleet saves a proposal of IA OPS (bylonis#459): a collector configuration validated or saved as a new
	// version of a fleet, a playbook or its version, or the check of a playbook. Only those paths: never a
	// deployment nor the approval of a run.
	PostFleet(ctx context.Context, path string, body any) (json.RawMessage, error)
	// GetTheme reads the themes of the organization (bylonis#705): the list, one theme or the design surface.
	GetTheme(ctx context.Context, path string) (json.RawMessage, error)
	// SendTheme generates, patches or validates a theme (nothing is saved), or creates (POST) or updates (PUT) one.
	// Only those paths: never deleting a theme nor picking the theme of the organization.
	SendTheme(ctx context.Context, method, path string, body any) (json.RawMessage, error)
	// GetReadOnly reads the rules that flap, the acknowledgements of the alerts, the change events and the
	// maintenance windows (bylonis#1024). Only those paths.
	GetReadOnly(ctx context.Context, path string, query url.Values) (json.RawMessage, error)
	// PostReadOnly sends the POSTs that save nothing (bylonis#1024): the patterns of the logs and the replay of a
	// rule (backtest). Only those paths.
	PostReadOnly(ctx context.Context, path string, query url.Values, body []byte) (json.RawMessage, error)
	// GetSynthetics reads Synthetic Monitoring (bylonis#1981): the checks, their results and the locations. Only
	// those paths: never the secrets of the checks.
	GetSynthetics(ctx context.Context, path string, query url.Values) (json.RawMessage, error)
	// PostSynthetics asks for a run of a synthetic check now, pauses it or resumes it. Only those paths: never
	// creating, editing or deleting a check, nor a secret.
	PostSynthetics(ctx context.Context, path string, body any) (json.RawMessage, error)
}
