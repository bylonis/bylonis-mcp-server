package client

import (
	"context"
	"encoding/json"
	"net/url"

	"github.com/bylonis/bylonis-mcp-server/pkg/types"
)

// MockClient implements Client for use in unit tests.
// Each method delegates to the corresponding function field when non-nil,
// otherwise returns a default empty JSON object and nil error.
type MockClient struct {
	GetAnalyticsIdentityFn      func(ctx context.Context) (*AnalyticsIdentity, error)
	ListMetricsFn               func(ctx context.Context, start, end int64, limit int, searchText, source string) (json.RawMessage, error)
	ListAlertsFn                func(ctx context.Context, params types.ListAlertsParams) (json.RawMessage, error)
	ListAlertRulesFn            func(ctx context.Context) (json.RawMessage, error)
	PostFleetFn                 func(ctx context.Context, path string, body any) (json.RawMessage, error)
	GetThemeFn                  func(ctx context.Context, path string) (json.RawMessage, error)
	SendThemeFn                 func(ctx context.Context, method, path string, body any) (json.RawMessage, error)
	GetFleetFn                  func(ctx context.Context, path string, query url.Values) (json.RawMessage, error)
	GetCapacityResourcesFn      func(ctx context.Context, query url.Values) (json.RawMessage, error)
	GetReadOnlyFn               func(ctx context.Context, path string, query url.Values) (json.RawMessage, error)
	PostReadOnlyFn              func(ctx context.Context, path string, query url.Values, body []byte) (json.RawMessage, error)
	GetSyntheticsFn             func(ctx context.Context, path string, query url.Values) (json.RawMessage, error)
	PostSyntheticsFn            func(ctx context.Context, path string, body any) (json.RawMessage, error)
	GetAlertByRuleIDFn          func(ctx context.Context, ruleID string) (json.RawMessage, error)
	GetAlertHistoryFn           func(ctx context.Context, ruleID string, req types.AlertHistoryRequest) (json.RawMessage, error)
	ListDashboardsFn            func(ctx context.Context) (json.RawMessage, error)
	GetDashboardFn              func(ctx context.Context, uuid string) (json.RawMessage, error)
	CreateDashboardFn           func(ctx context.Context, dashboard types.Dashboard) (json.RawMessage, error)
	UpdateDashboardFn           func(ctx context.Context, id string, dashboard types.Dashboard) error
	CreateDashboardRawFn        func(ctx context.Context, dashboardJSON []byte) (json.RawMessage, error)
	UpdateDashboardRawFn        func(ctx context.Context, id string, dashboardJSON []byte) error
	DeleteDashboardFn           func(ctx context.Context, id string) error
	ListServicesFn              func(ctx context.Context, start, end string) (json.RawMessage, error)
	GetServiceTopOperationsFn   func(ctx context.Context, start, end, service string, tags json.RawMessage) (json.RawMessage, error)
	QueryBuilderV5Fn            func(ctx context.Context, body []byte) (json.RawMessage, error)
	ListViewsFn                 func(ctx context.Context, sourcePage, name, category string) (json.RawMessage, error)
	GetViewFn                   func(ctx context.Context, viewID string) (json.RawMessage, error)
	CreateViewFn                func(ctx context.Context, body []byte) (json.RawMessage, error)
	UpdateViewFn                func(ctx context.Context, viewID string, body []byte) (json.RawMessage, error)
	DeleteViewFn                func(ctx context.Context, viewID string) (json.RawMessage, error)
	GetFieldKeysFn              func(ctx context.Context, signal, metricName, searchText, fieldContext, fieldDataType, source string) (json.RawMessage, error)
	GetFieldValuesFn            func(ctx context.Context, signal, name, metricName, searchText, source string) (json.RawMessage, error)
	GetTraceDetailsFn           func(ctx context.Context, traceID string, includeSpans bool, startTime, endTime int64) (json.RawMessage, error)
	CreateAlertRuleFn           func(ctx context.Context, alertJSON []byte) (json.RawMessage, error)
	UpdateAlertRuleFn           func(ctx context.Context, ruleID string, alertJSON []byte) error
	DeleteAlertRuleFn           func(ctx context.Context, ruleID string) error
	CreateDowntimeScheduleFn    func(ctx context.Context, body []byte) (json.RawMessage, error)
	DeleteDowntimeScheduleFn    func(ctx context.Context, id string) error
	AcknowledgeAlertFn          func(ctx context.Context, body []byte) (json.RawMessage, error)
	ListNotificationChannelsFn  func(ctx context.Context) (json.RawMessage, error)
	GetNotificationChannelFn    func(ctx context.Context, id string) (json.RawMessage, error)
	CreateNotificationChannelFn func(ctx context.Context, receiverJSON []byte) (json.RawMessage, error)
	UpdateNotificationChannelFn func(ctx context.Context, id string, receiverJSON []byte) error
	DeleteNotificationChannelFn func(ctx context.Context, id string) error
	TestNotificationChannelFn   func(ctx context.Context, receiverJSON []byte) error
}

// Compile-time check that MockClient satisfies Client.
var _ Client = (*MockClient)(nil)

func (m *MockClient) GetAnalyticsIdentity(ctx context.Context) (*AnalyticsIdentity, error) {
	if m.GetAnalyticsIdentityFn != nil {
		return m.GetAnalyticsIdentityFn(ctx)
	}
	return &AnalyticsIdentity{}, nil
}

func (m *MockClient) ListMetrics(ctx context.Context, start, end int64, limit int, searchText, source string) (json.RawMessage, error) {
	if m.ListMetricsFn != nil {
		return m.ListMetricsFn(ctx, start, end, limit, searchText, source)
	}
	return json.RawMessage(`{}`), nil
}

func (m *MockClient) ListAlerts(ctx context.Context, params types.ListAlertsParams) (json.RawMessage, error) {
	if m.ListAlertsFn != nil {
		return m.ListAlertsFn(ctx, params)
	}
	return json.RawMessage(`{}`), nil
}

func (m *MockClient) ListAlertRules(ctx context.Context) (json.RawMessage, error) {
	if m.ListAlertRulesFn != nil {
		return m.ListAlertRulesFn(ctx)
	}
	return json.RawMessage(`{}`), nil
}

func (m *MockClient) GetAlertByRuleID(ctx context.Context, ruleID string) (json.RawMessage, error) {
	if m.GetAlertByRuleIDFn != nil {
		return m.GetAlertByRuleIDFn(ctx, ruleID)
	}
	return json.RawMessage(`{}`), nil
}

func (m *MockClient) GetAlertHistory(ctx context.Context, ruleID string, req types.AlertHistoryRequest) (json.RawMessage, error) {
	if m.GetAlertHistoryFn != nil {
		return m.GetAlertHistoryFn(ctx, ruleID, req)
	}
	return json.RawMessage(`{}`), nil
}

func (m *MockClient) ListDashboards(ctx context.Context) (json.RawMessage, error) {
	if m.ListDashboardsFn != nil {
		return m.ListDashboardsFn(ctx)
	}
	return json.RawMessage(`{}`), nil
}

func (m *MockClient) GetDashboard(ctx context.Context, uuid string) (json.RawMessage, error) {
	if m.GetDashboardFn != nil {
		return m.GetDashboardFn(ctx, uuid)
	}
	return json.RawMessage(`{}`), nil
}

func (m *MockClient) CreateDashboard(ctx context.Context, dashboard types.Dashboard) (json.RawMessage, error) {
	if m.CreateDashboardFn != nil {
		return m.CreateDashboardFn(ctx, dashboard)
	}
	return json.RawMessage(`{}`), nil
}

func (m *MockClient) UpdateDashboard(ctx context.Context, id string, dashboard types.Dashboard) error {
	if m.UpdateDashboardFn != nil {
		return m.UpdateDashboardFn(ctx, id, dashboard)
	}
	return nil
}

func (m *MockClient) CreateDashboardRaw(ctx context.Context, dashboardJSON []byte) (json.RawMessage, error) {
	if m.CreateDashboardRawFn != nil {
		return m.CreateDashboardRawFn(ctx, dashboardJSON)
	}
	return json.RawMessage(`{}`), nil
}

func (m *MockClient) UpdateDashboardRaw(ctx context.Context, id string, dashboardJSON []byte) error {
	if m.UpdateDashboardRawFn != nil {
		return m.UpdateDashboardRawFn(ctx, id, dashboardJSON)
	}
	return nil
}

func (m *MockClient) DeleteDashboard(ctx context.Context, id string) error {
	if m.DeleteDashboardFn != nil {
		return m.DeleteDashboardFn(ctx, id)
	}
	return nil
}

func (m *MockClient) ListServices(ctx context.Context, start, end string) (json.RawMessage, error) {
	if m.ListServicesFn != nil {
		return m.ListServicesFn(ctx, start, end)
	}
	return json.RawMessage(`{}`), nil
}

func (m *MockClient) GetServiceTopOperations(ctx context.Context, start, end, service string, tags json.RawMessage) (json.RawMessage, error) {
	if m.GetServiceTopOperationsFn != nil {
		return m.GetServiceTopOperationsFn(ctx, start, end, service, tags)
	}
	return json.RawMessage(`{}`), nil
}

func (m *MockClient) QueryBuilderV5(ctx context.Context, body []byte) (json.RawMessage, error) {
	if m.QueryBuilderV5Fn != nil {
		return m.QueryBuilderV5Fn(ctx, body)
	}
	return json.RawMessage(`{}`), nil
}

func (m *MockClient) ListViews(ctx context.Context, sourcePage, name, category string) (json.RawMessage, error) {
	if m.ListViewsFn != nil {
		return m.ListViewsFn(ctx, sourcePage, name, category)
	}
	return json.RawMessage(`{}`), nil
}

func (m *MockClient) GetView(ctx context.Context, viewID string) (json.RawMessage, error) {
	if m.GetViewFn != nil {
		return m.GetViewFn(ctx, viewID)
	}
	return json.RawMessage(`{}`), nil
}

func (m *MockClient) CreateView(ctx context.Context, body []byte) (json.RawMessage, error) {
	if m.CreateViewFn != nil {
		return m.CreateViewFn(ctx, body)
	}
	return json.RawMessage(`{}`), nil
}

func (m *MockClient) UpdateView(ctx context.Context, viewID string, body []byte) (json.RawMessage, error) {
	if m.UpdateViewFn != nil {
		return m.UpdateViewFn(ctx, viewID, body)
	}
	return json.RawMessage(`{}`), nil
}

func (m *MockClient) DeleteView(ctx context.Context, viewID string) (json.RawMessage, error) {
	if m.DeleteViewFn != nil {
		return m.DeleteViewFn(ctx, viewID)
	}
	return json.RawMessage(`{}`), nil
}

func (m *MockClient) GetFieldKeys(ctx context.Context, signal, metricName, searchText, fieldContext, fieldDataType, source string) (json.RawMessage, error) {
	if m.GetFieldKeysFn != nil {
		return m.GetFieldKeysFn(ctx, signal, metricName, searchText, fieldContext, fieldDataType, source)
	}
	return json.RawMessage(`{}`), nil
}

func (m *MockClient) GetFieldValues(ctx context.Context, signal, name, metricName, searchText, source string) (json.RawMessage, error) {
	if m.GetFieldValuesFn != nil {
		return m.GetFieldValuesFn(ctx, signal, name, metricName, searchText, source)
	}
	return json.RawMessage(`{}`), nil
}

func (m *MockClient) GetTraceDetails(ctx context.Context, traceID string, includeSpans bool, startTime, endTime int64) (json.RawMessage, error) {
	if m.GetTraceDetailsFn != nil {
		return m.GetTraceDetailsFn(ctx, traceID, includeSpans, startTime, endTime)
	}
	return json.RawMessage(`{}`), nil
}

func (m *MockClient) CreateAlertRule(ctx context.Context, alertJSON []byte) (json.RawMessage, error) {
	if m.CreateAlertRuleFn != nil {
		return m.CreateAlertRuleFn(ctx, alertJSON)
	}
	return json.RawMessage(`{}`), nil
}

func (m *MockClient) UpdateAlertRule(ctx context.Context, ruleID string, alertJSON []byte) error {
	if m.UpdateAlertRuleFn != nil {
		return m.UpdateAlertRuleFn(ctx, ruleID, alertJSON)
	}
	return nil
}

func (m *MockClient) DeleteAlertRule(ctx context.Context, ruleID string) error {
	if m.DeleteAlertRuleFn != nil {
		return m.DeleteAlertRuleFn(ctx, ruleID)
	}
	return nil
}

func (m *MockClient) ListNotificationChannels(ctx context.Context) (json.RawMessage, error) {
	if m.ListNotificationChannelsFn != nil {
		return m.ListNotificationChannelsFn(ctx)
	}
	return json.RawMessage(`{}`), nil
}

func (m *MockClient) GetNotificationChannel(ctx context.Context, id string) (json.RawMessage, error) {
	if m.GetNotificationChannelFn != nil {
		return m.GetNotificationChannelFn(ctx, id)
	}
	return json.RawMessage(`{}`), nil
}

func (m *MockClient) CreateNotificationChannel(ctx context.Context, receiverJSON []byte) (json.RawMessage, error) {
	if m.CreateNotificationChannelFn != nil {
		return m.CreateNotificationChannelFn(ctx, receiverJSON)
	}
	return json.RawMessage(`{}`), nil
}

func (m *MockClient) UpdateNotificationChannel(ctx context.Context, id string, receiverJSON []byte) error {
	if m.UpdateNotificationChannelFn != nil {
		return m.UpdateNotificationChannelFn(ctx, id, receiverJSON)
	}
	return nil
}

func (m *MockClient) DeleteNotificationChannel(ctx context.Context, id string) error {
	if m.DeleteNotificationChannelFn != nil {
		return m.DeleteNotificationChannelFn(ctx, id)
	}
	return nil
}

func (m *MockClient) TestNotificationChannel(ctx context.Context, receiverJSON []byte) error {
	if m.TestNotificationChannelFn != nil {
		return m.TestNotificationChannelFn(ctx, receiverJSON)
	}
	return nil
}

func (m *MockClient) GetFleet(ctx context.Context, path string, query url.Values) (json.RawMessage, error) {
	if m.GetFleetFn != nil {
		return m.GetFleetFn(ctx, path, query)
	}
	return json.RawMessage(`{}`), nil
}

func (m *MockClient) GetCapacityResources(ctx context.Context, query url.Values) (json.RawMessage, error) {
	if m.GetCapacityResourcesFn != nil {
		return m.GetCapacityResourcesFn(ctx, query)
	}
	return json.RawMessage(`{}`), nil
}

func (m *MockClient) PostFleet(ctx context.Context, path string, body any) (json.RawMessage, error) {
	if m.PostFleetFn != nil {
		return m.PostFleetFn(ctx, path, body)
	}
	return json.RawMessage(`{}`), nil
}

func (m *MockClient) GetTheme(ctx context.Context, path string) (json.RawMessage, error) {
	if m.GetThemeFn != nil {
		return m.GetThemeFn(ctx, path)
	}
	return json.RawMessage(`{}`), nil
}

func (m *MockClient) SendTheme(ctx context.Context, method, path string, body any) (json.RawMessage, error) {
	if m.SendThemeFn != nil {
		return m.SendThemeFn(ctx, method, path, body)
	}
	return json.RawMessage(`{}`), nil
}

func (m *MockClient) GetReadOnly(ctx context.Context, path string, query url.Values) (json.RawMessage, error) {
	if m.GetReadOnlyFn != nil {
		return m.GetReadOnlyFn(ctx, path, query)
	}
	return json.RawMessage(`{}`), nil
}

func (m *MockClient) PostReadOnly(ctx context.Context, path string, query url.Values, body []byte) (json.RawMessage, error) {
	if m.PostReadOnlyFn != nil {
		return m.PostReadOnlyFn(ctx, path, query, body)
	}
	return json.RawMessage(`{}`), nil
}

func (m *MockClient) CreateDowntimeSchedule(ctx context.Context, body []byte) (json.RawMessage, error) {
	if m.CreateDowntimeScheduleFn != nil {
		return m.CreateDowntimeScheduleFn(ctx, body)
	}
	return json.RawMessage(`{"status":"success","data":{}}`), nil
}

func (m *MockClient) DeleteDowntimeSchedule(ctx context.Context, id string) error {
	if m.DeleteDowntimeScheduleFn != nil {
		return m.DeleteDowntimeScheduleFn(ctx, id)
	}
	return nil
}

func (m *MockClient) AcknowledgeAlert(ctx context.Context, body []byte) (json.RawMessage, error) {
	if m.AcknowledgeAlertFn != nil {
		return m.AcknowledgeAlertFn(ctx, body)
	}
	return json.RawMessage(`{"status":"success","data":{}}`), nil
}

func (m *MockClient) GetSynthetics(ctx context.Context, path string, query url.Values) (json.RawMessage, error) {
	if m.GetSyntheticsFn != nil {
		return m.GetSyntheticsFn(ctx, path, query)
	}
	return json.RawMessage(`{}`), nil
}

func (m *MockClient) PostSynthetics(ctx context.Context, path string, body any) (json.RawMessage, error) {
	if m.PostSyntheticsFn != nil {
		return m.PostSyntheticsFn(ctx, path, body)
	}
	return json.RawMessage(`{}`), nil
}
