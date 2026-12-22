package tools

import (
	"context"
	"encoding/json"
	"errors"
	"net/url"
	"strings"
	"testing"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	bylonisclient "github.com/bylonis/bylonis-mcp-server/internal/client"
)

const (
	synthWeb = "019b0000-0000-7000-8000-000000000001"
	synthAPI = "019b0000-0000-7000-8000-000000000002"
	synthDNS = "019b0000-0000-7000-8000-000000000003"
	synthRun = "019b0000-0000-7000-8000-0000000000aa"
)

const synthChecks = `{"checks":[
 {"id":"` + synthAPI + `","orgId":"org-1","name":"API login","type":"multistep","target":"https://api.acme.example/login","enabled":true,"intervalSeconds":300,"timeoutSeconds":10,
  "retry":{"retries":1,"delayMs":1000},"locations":["site:s1","managed:tampa"],"tags":["api"],"alert":{"enabled":true,"consecutiveFailures":2,"minFailingLocations":1,"severity":"critical","channels":["ops"]},
  "config":{"multistep":{"steps":[{"name":"login","request":{"method":"POST","url":"https://api.acme.example/login","basicAuth":{"username":"probe","password":"{{ PROBE_PASSWORD }}"},
    "headers":{"Accept":"application/json","X-Api-Key":"k-literal-123","Authorization":"Bearer {{ TOKEN }}","Cookie":"sid=abc; {{ EXTRA }}"}}}]}}},
 {"id":"` + synthDNS + `","orgId":"org-1","name":"DNS acme","type":"dns","target":"acme.example","enabled":false,"intervalSeconds":60,"timeoutSeconds":10,"retry":{"retries":1,"delayMs":1000},"locations":["site:s1"],"tags":[],"config":{"dns":{}}},
 {"id":"` + synthWeb + `","orgId":"org-1","name":"Web","type":"http","target":"https://www.acme.example","enabled":true,"intervalSeconds":60,"timeoutSeconds":10,"retry":{"retries":1,"delayMs":1000},"locations":["managed:tampa"],"tags":["web"],
  "config":{"http":{"request":{"method":"GET","url":"https://www.acme.example","bearerToken":"literal-token"}}}}]}`

const synthSummary = `{"start":"2026-12-21T10:00:00Z","end":"2026-12-22T10:00:00Z","checks":[
 {"checkId":"` + synthAPI + `","status":"degraded","availability":97.5,"runs":576,"passed":562,"excludedRuns":0,"failingLocations":["site:s1"],"lastRun":{"at":"2026-12-22T09:59:00Z","status":"failed","locationId":"site:s1"}},
 {"checkId":"` + synthDNS + `","status":"no_data","availability":null,"runs":0,"passed":0,"excludedRuns":0,"failingLocations":[],"lastRun":null},
 {"checkId":"` + synthWeb + `","status":"passed","availability":100,"runs":1440,"passed":1440,"excludedRuns":3,"failingLocations":[],"maintenanceMode":"mute"}]}`

const synthLocations = `{"locations":[
 {"id":"managed:tampa","kind":"managed","name":"tampa","status":"online","guarded":true,"runners":1,"runnersOnline":1,"checks":2,"noData":false},
 {"id":"site:s1","kind":"private","name":"Madrid","siteId":"s1","status":"unsupported","guarded":false,"runners":1,"runnersOnline":1,"checks":2,"noData":true}]}`

type synthCall struct {
	method, path string
	query        url.Values
	body         any
}

// syntheticsAPI answers like the API of Synthetic Monitoring of ByLonis, by path, and records the calls. A path
// without an answer is a 404 of a check that does not exist.
func syntheticsAPI(answers map[string]string) (*bylonisclient.MockClient, *[]synthCall) {
	calls := []synthCall{}
	answer := func(method, path string, query url.Values, body any) (json.RawMessage, error) {
		calls = append(calls, synthCall{method, path, query, body})
		data, ok := answers[method+" "+path]
		if !ok {
			return nil, errors.New(`unexpected status 404: {"status":"error","error":{"code":"synthetic_check_not_found","message":"synthetic check does not exist"}}`)
		}
		return json.RawMessage(`{"status":"success","data":` + data + `}`), nil
	}
	return &bylonisclient.MockClient{
		GetSyntheticsFn: func(_ context.Context, path string, query url.Values) (json.RawMessage, error) {
			return answer("GET", path, query, nil)
		},
		PostSyntheticsFn: func(_ context.Context, path string, body any) (json.RawMessage, error) {
			return answer("POST", path, nil, body)
		},
	}, &calls
}

func synthBase() map[string]string {
	return map[string]string{
		"GET /api/v1/synthetics/checks":    synthChecks,
		"GET /api/v1/synthetics/summary":   synthSummary,
		"GET /api/v1/synthetics/locations": synthLocations,
	}
}

func resultError(t *testing.T, result *mcp.CallToolResult) string {
	t.Helper()
	require.True(t, result.IsError, "%v", result.Content)
	text, ok := result.Content[0].(mcp.TextContent)
	require.True(t, ok)
	return text.Text
}

func TestListSyntheticChecksWithTheirStatus(t *testing.T) {
	mock, calls := syntheticsAPI(synthBase())
	h := newTestHandler(mock)

	result, err := h.handleListSyntheticChecks(testCtx(), makeToolRequest("bylonis_list_synthetic_checks", map[string]any{
		"type": "multistep", "enabled": "true", "location": "madrid", "tag": "api", "search": "login",
	}))
	require.NoError(t, err)
	out := resultJSON(t, result)
	// The location by name became its id, and the filters went to ByLoniS.
	assert.Equal(t, url.Values{"type": {"multistep"}, "enabled": {"true"}, "location": {"site:s1"}, "tag": {"api"}, "search": {"login"}}, (*calls)[1].query)
	assert.EqualValues(t, 3, out["total"])
	assert.Equal(t, map[string]any{"degraded": float64(1), "no_data": float64(1), "passed": float64(1)}, out["byStatus"])
	checks := out["checks"].([]any)
	api := checks[0].(map[string]any)
	assert.Equal(t, "API login", api["name"])
	assert.Equal(t, "degraded", api["status"])
	assert.EqualValues(t, 97.5, api["availability"])
	assert.Equal(t, []any{"site:s1"}, api["failingLocations"])
	assert.Equal(t, true, api["alertEnabled"])
	assert.Equal(t, "failed", api["lastRun"].(map[string]any)["status"])
	// The list is a summary: the configuration, with what it may carry, stays in ByLoniS.
	assert.NotContains(t, api, "config")
	assert.NotContains(t, api, "orgId")
	assert.NotContains(t, result.Content[0].(mcp.TextContent).Text, "k-literal-123")
	dns := checks[1].(map[string]any)
	assert.Equal(t, false, dns["enabled"])
	assert.Equal(t, "no_data", dns["status"])
	assert.NotContains(t, dns, "availability", "null without runs")
	assert.Equal(t, "mute", checks[2].(map[string]any)["maintenanceMode"])

	// The status filter and the paging are of the tool.
	result, err = h.handleListSyntheticChecks(testCtx(), makeToolRequest("bylonis_list_synthetic_checks", map[string]any{"status": "degraded"}))
	require.NoError(t, err)
	out = resultJSON(t, result)
	assert.EqualValues(t, 1, out["total"])
	assert.Len(t, out["checks"], 1)

	result, err = h.handleListSyntheticChecks(testCtx(), makeToolRequest("bylonis_list_synthetic_checks", map[string]any{"limit": "1", "offset": "1"}))
	require.NoError(t, err)
	out = resultJSON(t, result)
	assert.EqualValues(t, 3, out["total"])
	require.Len(t, out["checks"], 1)
	assert.Equal(t, "DNS acme", out["checks"].([]any)[0].(map[string]any)["name"])
	assert.Equal(t, true, out["pagination"].(map[string]any)["hasMore"])
}

func TestListSyntheticChecksWithoutTheResults(t *testing.T) {
	answers := synthBase()
	delete(answers, "GET /api/v1/synthetics/summary")
	mock, _ := syntheticsAPI(answers)
	mock.GetSyntheticsFn = func(next func(context.Context, string, url.Values) (json.RawMessage, error)) func(context.Context, string, url.Values) (json.RawMessage, error) {
		return func(ctx context.Context, path string, query url.Values) (json.RawMessage, error) {
			if path == "/api/v1/synthetics/summary" {
				return nil, errors.New(`unexpected status 501: {"status":"error","error":{"code":"synthetic_results_unavailable"}}`)
			}
			return next(ctx, path, query)
		}
	}(mock.GetSyntheticsFn)
	h := newTestHandler(mock)
	result, err := h.handleListSyntheticChecks(testCtx(), makeToolRequest("bylonis_list_synthetic_checks", map[string]any{}))
	require.NoError(t, err)
	out := resultJSON(t, result)
	assert.Len(t, out["checks"], 3, "the checks are still listed")
	assert.Contains(t, out["statusUnavailable"], "synthetic_results_unavailable")
	assert.NotContains(t, out["checks"].([]any)[0], "status")
}

func TestSyntheticToolsRefuseBadArguments(t *testing.T) {
	mock, calls := syntheticsAPI(synthBase())
	h := newTestHandler(mock)
	type handler = func(context.Context, mcp.CallToolRequest) (*mcp.CallToolResult, error)
	for _, c := range []struct {
		handler handler
		args    map[string]any
	}{
		{h.handleListSyntheticChecks, map[string]any{"type": "browser"}},
		{h.handleListSyntheticChecks, map[string]any{"enabled": "yes"}},
		{h.handleListSyntheticChecks, map[string]any{"status": "down"}},
		{h.handleListSyntheticChecks, map[string]any{"limit": "-1"}},
		{h.handleGetSyntheticCheck, map[string]any{}},
		{h.handleGetSyntheticCheckSummary, map[string]any{"checkId": synthWeb, "timeRange": "32d"}},
		{h.handleGetSyntheticCheckSummary, map[string]any{"checkId": synthWeb, "timeRange": "soon"}},
		{h.handleGetSyntheticCheckSummary, map[string]any{"checkId": synthWeb, "start": "2026-12-22T10:00:00Z", "end": "2026-12-22T09:00:00Z"}},
		{h.handleGetSyntheticCheckTimeSeries, map[string]any{"checkId": synthWeb, "step": "10"}},
		{h.handleGetSyntheticCheckTimeSeries, map[string]any{"checkId": synthWeb, "aggregation": "median"}},
		{h.handleGetSyntheticCheckTimeSeries, map[string]any{"checkId": synthWeb, "metrics": "duration,loss"}},
		{h.handleListSyntheticCheckRuns, map[string]any{"checkId": synthWeb, "status": "skipped"}},
		{h.handleListSyntheticCheckRuns, map[string]any{"checkId": synthWeb, "trigger": "manual"}},
		{h.handleGetSyntheticCheckRun, map[string]any{"checkId": synthWeb}},
		{h.handleGetSyntheticCheckRun, map[string]any{"checkId": synthWeb, "runId": synthRun, "at": "yesterday"}},
		{h.handleRunSyntheticCheck, map[string]any{}},
		{h.handlePauseSyntheticCheck, map[string]any{}},
	} {
		result, err := c.handler(testCtx(), makeToolRequest("tool", c.args))
		require.NoError(t, err)
		assert.True(t, result.IsError, "%v", c.args)
	}
	assert.Empty(t, *calls, "nothing reached ByLoniS")
}

func TestGetSyntheticCheckHidesHandWrittenCredentials(t *testing.T) {
	var checks struct {
		Checks []json.RawMessage `json:"checks"`
	}
	require.NoError(t, json.Unmarshal([]byte(synthChecks), &checks))
	answers := synthBase()
	answers["GET /api/v1/synthetics/checks/"+synthAPI] = string(checks.Checks[0])
	answers["GET /api/v1/synthetics/checks/"+synthWeb] = string(checks.Checks[2])
	mock, calls := syntheticsAPI(answers)
	h := newTestHandler(mock)

	// By name: one search, then the check.
	result, err := h.handleGetSyntheticCheck(testCtx(), makeToolRequest("bylonis_get_synthetic_check", map[string]any{"name": "api LOGIN"}))
	require.NoError(t, err)
	out := resultJSON(t, result)
	require.Len(t, *calls, 2)
	assert.Equal(t, url.Values{"search": {"api LOGIN"}}, (*calls)[0].query)
	check := out["check"].(map[string]any)
	assert.NotContains(t, check, "orgId")
	assert.EqualValues(t, 2, check["alert"].(map[string]any)["consecutiveFailures"])
	request := check["config"].(map[string]any)["multistep"].(map[string]any)["steps"].([]any)[0].(map[string]any)["request"].(map[string]any)
	headers := request["headers"].(map[string]any)
	assert.Equal(t, "application/json", headers["Accept"])
	assert.Equal(t, "[REDACTED]", headers["X-Api-Key"], "a key written by hand")
	assert.Equal(t, "Bearer {{ TOKEN }}", headers["Authorization"], "the name of a secret is not a secret")
	assert.Equal(t, "[REDACTED]", headers["Cookie"], "a literal beside a reference")
	assert.Equal(t, map[string]any{"username": "probe", "password": "{{ PROBE_PASSWORD }}"}, request["basicAuth"])

	result, err = h.handleGetSyntheticCheck(testCtx(), makeToolRequest("bylonis_get_synthetic_check", map[string]any{"checkId": synthWeb}))
	require.NoError(t, err)
	text := result.Content[0].(mcp.TextContent).Text
	assert.NotContains(t, text, "literal-token")
	assert.Contains(t, text, `"bearerToken":"[REDACTED]"`)

	// A name that is not there: the similar ones, or how to list them.
	result, err = h.handleGetSyntheticCheck(testCtx(), makeToolRequest("bylonis_get_synthetic_check", map[string]any{"name": "API"}))
	require.NoError(t, err)
	assert.Contains(t, resultError(t, result), "similar names: API login")
	// A check that does not exist is the 404 of ByLoniS, not «the feature is off».
	result, err = h.handleGetSyntheticCheck(testCtx(), makeToolRequest("bylonis_get_synthetic_check", map[string]any{"checkId": synthDNS}))
	require.NoError(t, err)
	message := resultError(t, result)
	assert.Contains(t, message, "synthetic_check_not_found")
	assert.NotContains(t, message, "not enabled")
}

func TestSyntheticCheckResults(t *testing.T) {
	answers := synthBase()
	check := "/api/v1/synthetics/checks/" + synthWeb
	answers["GET "+check+"/summary"] = `{"checkId":"` + synthWeb + `","start":"2026-12-21T10:00:00Z","end":"2026-12-22T10:00:00Z","status":"passed","runs":1440,"passed":1437,"excludedRuns":0,"availability":99.79,
	 "duration":{"avgMs":120.5,"p50Ms":110,"p95Ms":300,"p99Ms":900},"locations":[{"locationId":"managed:tampa","locationName":"tampa","current":true,"status":"passed","runs":1440,"passed":1437,"excludedRuns":0,"duration":{"avgMs":120.5}}],"maintenance":[]}`
	answers["GET "+check+"/timeseries"] = `{"checkId":"` + synthWeb + `","start":"2026-12-22T04:00:00Z","end":"2026-12-22T10:00:00Z","stepSeconds":360,"aggregation":"p95","maintenance":[],"series":[
	 {"metric":"duration","locationId":"managed:tampa","locationName":"tampa","points":[{"t":1798000000000,"value":120,"runs":6}]},
	 {"metric":"phase","phase":"dns","locationId":"managed:tampa","locationName":"tampa","points":[{"t":1798000000000,"value":4,"runs":6}]},
	 {"metric":"phase","phase":"wait","locationId":"managed:tampa","locationName":"tampa","points":[{"t":1798000000000,"value":90,"runs":6}]},
	 {"metric":"availability","locationId":"managed:tampa","locationName":"tampa","points":[{"t":1798000000000,"value":100,"runs":6}]}]}`
	answers["GET "+check+"/runs"] = `{"nextCursor":"c2","runs":[{"runId":"` + synthRun + `","at":"2026-12-22T09:59:00Z","atMs":1798019940000,"checkId":"` + synthWeb + `","locationId":"managed:tampa","locationName":"tampa",
	 "status":"failed","durationMs":10003.2,"attempts":2,"trigger":"run_now","runRequestId":"req-1","errorClass":"assertion","statusCode":503}]}`
	answers["GET "+check+"/runs/"+synthRun] = `{"resultUnreadable":false,"run":{"runId":"` + synthRun + `","status":"failed","atMs":1798019940000},"result":{"v":1,"runId":"` + synthRun + `","status":"failed","attempts":2,"durationMs":312.4,
	 "errorClass":"assertion","error":"1 of 2 assertions failed","timings":{"dnsMs":3.1,"connectMs":20,"tlsMs":41,"waitMs":240,"downloadMs":8.3},
	 "assertions":[{"assertion":{"kind":"status_code","operator":"equals","target":"200"},"passed":false,"actual":"503","message":"status code 503 is not 200"},{"assertion":{"kind":"response_time","operator":"less_than","target":"2000"},"passed":true,"actual":"312"}],
	 "request":{"method":"GET","url":"https://www.acme.example","headers":{"Authorization":"[REDACTED]","User-Agent":"bylonis-synthetics"}},
	 "response":{"statusCode":503,"proto":"HTTP/2.0","headers":{"Content-Type":"text/html","Retry-After":"30"},"bodySnippet":"<h1>Service Unavailable</h1>","bodyBytes":28}}}`
	mock, calls := syntheticsAPI(answers)
	h := newTestHandler(mock)
	last := func() synthCall { return (*calls)[len(*calls)-1] }

	// Summary: the window goes as Unix milliseconds, [start, end).
	result, err := h.handleGetSyntheticCheckSummary(testCtx(), makeToolRequest("bylonis_get_synthetic_check_summary", map[string]any{
		"checkId": synthWeb, "start": "2026-12-21T10:00:00Z", "end": "2026-12-22T10:00:00Z",
	}))
	require.NoError(t, err)
	out := resultJSON(t, result)
	assert.Equal(t, check+"/summary", last().path)
	assert.Equal(t, url.Values{"start": {"1797847200000"}, "end": {"1797933600000"}}, last().query)
	assert.EqualValues(t, 99.79, out["availability"])
	assert.EqualValues(t, 300, out["duration"].(map[string]any)["p95Ms"])
	assert.Equal(t, "tampa", out["locations"].([]any)[0].(map[string]any)["locationName"])

	// Time series: a step for about 60 points, the location by name, and only the series asked for.
	result, err = h.handleGetSyntheticCheckTimeSeries(testCtx(), makeToolRequest("bylonis_get_synthetic_check_timeseries", map[string]any{
		"name": "web", "start": "1797912000000", "end": "1797933600000", "aggregation": "p95", "location": "Tampa", "metrics": "phase, availability",
	}))
	require.NoError(t, err)
	out = resultJSON(t, result)
	assert.Equal(t, check+"/timeseries", last().path)
	assert.Equal(t, url.Values{"start": {"1797912000000"}, "end": {"1797933600000"}, "step": {"360"}, "aggregation": {"p95"}, "location": {"managed:tampa"}}, last().query)
	series := out["series"].([]any)
	require.Len(t, series, 3)
	assert.Equal(t, "dns", series[0].(map[string]any)["phase"])
	assert.Equal(t, "availability", series[2].(map[string]any)["metric"])

	result, err = h.handleGetSyntheticCheckTimeSeries(testCtx(), makeToolRequest("bylonis_get_synthetic_check_timeseries", map[string]any{"checkId": synthWeb, "timeRange": "30m", "step": "60"}))
	require.NoError(t, err)
	out = resultJSON(t, result)
	assert.Equal(t, "60", last().query.Get("step"))
	assert.Len(t, out["series"], 4)
	result, err = h.handleGetSyntheticCheckTimeSeries(testCtx(), makeToolRequest("bylonis_get_synthetic_check_timeseries", map[string]any{"checkId": synthWeb, "timeRange": "10m"}))
	require.NoError(t, err)
	resultJSON(t, result)
	assert.Equal(t, "30", last().query.Get("step"), "never under the least step")

	// Runs: the filters, the page and its cursor.
	result, err = h.handleListSyntheticCheckRuns(testCtx(), makeToolRequest("bylonis_list_synthetic_check_runs", map[string]any{
		"checkId": synthWeb, "timeRange": "7d", "status": "failed", "trigger": "run_now", "location": "managed:tampa", "limit": "500", "cursor": "c1",
	}))
	require.NoError(t, err)
	out = resultJSON(t, result)
	query := last().query
	assert.Equal(t, check+"/runs", last().path)
	assert.Equal(t, "200", query.Get("limit"), "the limit of ByLoniS")
	assert.Equal(t, []string{"failed", "run_now", "managed:tampa", "c1"}, []string{query.Get("status"), query.Get("trigger"), query.Get("location"), query.Get("cursor")})
	assert.NotEmpty(t, query.Get("start"))
	assert.Equal(t, "c2", out["nextCursor"])
	assert.Equal(t, true, out["hasMore"])
	run := out["runs"].([]any)[0].(map[string]any)
	assert.Equal(t, "assertion", run["errorClass"])
	assert.Equal(t, "req-1", run["runRequestId"])

	// One run: assertions, timings and headers, as ByLoniS gives them.
	result, err = h.handleGetSyntheticCheckRun(testCtx(), makeToolRequest("bylonis_get_synthetic_check_run", map[string]any{
		"checkId": synthWeb, "runId": synthRun, "at": "1798019940000",
	}))
	require.NoError(t, err)
	out = resultJSON(t, result)
	assert.Equal(t, check+"/runs/"+synthRun, last().path)
	assert.Equal(t, url.Values{"at": {"1798019940000"}}, last().query)
	detail := out["result"].(map[string]any)
	failed := detail["assertions"].([]any)[0].(map[string]any)
	assert.Equal(t, "503", failed["actual"])
	assert.Equal(t, "status code 503 is not 200", failed["message"])
	assert.EqualValues(t, 240, detail["timings"].(map[string]any)["waitMs"])
	assert.Equal(t, "[REDACTED]", detail["request"].(map[string]any)["headers"].(map[string]any)["Authorization"])
	assert.Equal(t, "30", detail["response"].(map[string]any)["headers"].(map[string]any)["Retry-After"])
	assert.Equal(t, "<h1>Service Unavailable</h1>", detail["response"].(map[string]any)["bodySnippet"])

	result, err = h.handleGetSyntheticCheckRun(testCtx(), makeToolRequest("bylonis_get_synthetic_check_run", map[string]any{"checkId": synthWeb, "runId": synthRun}))
	require.NoError(t, err)
	resultJSON(t, result)
	assert.Empty(t, last().query, "without at, ByLoniS looks over its 31 days")

	// A location that does not exist is said with the ones there are.
	result, err = h.handleListSyntheticCheckRuns(testCtx(), makeToolRequest("bylonis_list_synthetic_check_runs", map[string]any{"checkId": synthWeb, "location": "paris"}))
	require.NoError(t, err)
	assert.Contains(t, resultError(t, result), "the locations are: madrid, tampa")
}

func TestListSyntheticLocations(t *testing.T) {
	mock, calls := syntheticsAPI(synthBase())
	h := newTestHandler(mock)
	result, err := h.handleListSyntheticLocations(testCtx(), makeToolRequest("bylonis_list_synthetic_locations", map[string]any{}))
	require.NoError(t, err)
	out := resultJSON(t, result)
	assert.Equal(t, "/api/v1/synthetics/locations", (*calls)[0].path)
	assert.EqualValues(t, 2, out["total"])
	madrid := out["locations"].([]any)[1].(map[string]any)
	assert.Equal(t, "unsupported", madrid["status"])
	assert.Equal(t, true, madrid["noData"])
}

func TestRunPauseAndResumeASyntheticCheck(t *testing.T) {
	answers := synthBase()
	check := "/api/v1/synthetics/checks/" + synthWeb
	answers["POST "+check+"/run"] = `{"runs":[{"id":"req-9","checkId":"` + synthWeb + `","locationId":"managed:tampa","requestedAt":"2026-12-22T10:00:00Z","expiresAt":"2026-12-22T10:05:00Z","requestedBy":"ia-ops"}]}`
	paused := `{"id":"` + synthWeb + `","orgId":"org-1","name":"Web","type":"http","target":"https://www.acme.example","enabled":%s,"locations":["managed:tampa"],"updatedBy":"ia-ops",
	 "config":{"http":{"request":{"method":"GET","url":"https://www.acme.example","headers":{"X-Api-Key":"k-literal-123"}}}}}`
	answers["POST "+check+"/pause"] = strings.Replace(paused, "%s", "false", 1)
	answers["POST "+check+"/resume"] = strings.Replace(paused, "%s", "true", 1)
	mock, calls := syntheticsAPI(answers)
	h := newTestHandler(mock)
	last := func() synthCall { return (*calls)[len(*calls)-1] }

	// Run now at every location of the check: an empty body.
	result, err := h.handleRunSyntheticCheck(testCtx(), makeToolRequest("bylonis_run_synthetic_check", map[string]any{"checkId": synthWeb}))
	require.NoError(t, err)
	out := resultJSON(t, result)
	assert.Equal(t, synthCall{"POST", check + "/run", nil, map[string]any{}}, last())
	assert.Equal(t, "req-9", out["runs"].([]any)[0].(map[string]any)["id"])
	assert.Contains(t, out["next"], "bylonis_list_synthetic_check_runs")

	// At some locations, by name or id, and the check by name.
	result, err = h.handleRunSyntheticCheck(testCtx(), makeToolRequest("bylonis_run_synthetic_check", map[string]any{"name": "Web", "locations": "tampa, site:s1"}))
	require.NoError(t, err)
	resultJSON(t, result)
	assert.Equal(t, map[string]any{"locations": []string{"managed:tampa", "site:s1"}}, last().body)

	for action, enabled := range map[string]bool{"/pause": false, "/resume": true} {
		handler := h.handlePauseSyntheticCheck
		if enabled {
			handler = h.handleResumeSyntheticCheck
		}
		result, err = handler(testCtx(), makeToolRequest("tool", map[string]any{"checkId": synthWeb}))
		require.NoError(t, err)
		out = resultJSON(t, result)
		assert.Equal(t, "POST", last().method)
		assert.Equal(t, check+action, last().path)
		got := out["check"].(map[string]any)
		assert.Equal(t, enabled, got["enabled"])
		assert.Equal(t, "Web", got["name"])
		assert.NotContains(t, got, "config", "what changed, not the configuration")
		assert.NotContains(t, result.Content[0].(mcp.TextContent).Text, "k-literal-123")
	}

	// Nothing is sent for a check or a location that is not there.
	before := len(*calls)
	result, err = h.handleRunSyntheticCheck(testCtx(), makeToolRequest("bylonis_run_synthetic_check", map[string]any{"checkId": synthWeb, "locations": "paris"}))
	require.NoError(t, err)
	assert.Contains(t, resultError(t, result), `there is no location "paris"`)
	result, err = h.handlePauseSyntheticCheck(testCtx(), makeToolRequest("bylonis_pause_synthetic_check", map[string]any{"name": "nothing like it"}))
	require.NoError(t, err)
	resultError(t, result)
	for _, call := range (*calls)[before:] {
		assert.Equal(t, "GET", call.method)
	}
}

func TestSyntheticToolsExplainTheErrorsOfByLoniS(t *testing.T) {
	type handler = func(context.Context, mcp.CallToolRequest) (*mcp.CallToolResult, error)
	failing := func(err error) *Handler {
		return newTestHandler(&bylonisclient.MockClient{
			GetSyntheticsFn:  func(context.Context, string, url.Values) (json.RawMessage, error) { return nil, err },
			PostSyntheticsFn: func(context.Context, string, any) (json.RawMessage, error) { return nil, err },
		})
	}
	every := func(h *Handler) map[string]handler {
		return map[string]handler{
			"list": h.handleListSyntheticChecks, "get": h.handleGetSyntheticCheck, "summary": h.handleGetSyntheticCheckSummary,
			"timeseries": h.handleGetSyntheticCheckTimeSeries, "runs": h.handleListSyntheticCheckRuns, "run": h.handleGetSyntheticCheckRun,
			"locations": h.handleListSyntheticLocations, "run now": h.handleRunSyntheticCheck, "pause": h.handlePauseSyntheticCheck, "resume": h.handleResumeSyntheticCheck,
		}
	}
	args := map[string]any{"checkId": synthWeb, "runId": synthRun}

	// The feature is off: every tool says so, and says nothing of versions or of Fleet Control.
	for name, handle := range every(failing(bylonisclient.ErrSyntheticsDisabled{})) {
		result, err := handle(testCtx(), makeToolRequest("tool", args))
		require.NoError(t, err, name)
		message := resultError(t, result)
		assert.Contains(t, message, "Synthetic Monitoring is not enabled in this ByLoniS", name)
		assert.Contains(t, message, "enable_synthetics", name)
	}
	// A ByLoniS older than the module.
	for name, handle := range every(failing(bylonisclient.ErrNotInThisVersion{Path: "/api/v1/synthetics/checks"})) {
		result, err := handle(testCtx(), makeToolRequest("tool", args))
		require.NoError(t, err, name)
		assert.Contains(t, resultError(t, result), "newer version of ByLoniS", name)
	}

	h := failing(errors.New(`unexpected status 403: {"status":"error","error":{"code":"forbidden"}}`))
	result, err := h.handlePauseSyntheticCheck(testCtx(), makeToolRequest("tool", args))
	require.NoError(t, err)
	assert.Contains(t, resultError(t, result), "editor role")
	result, err = h.handleListSyntheticLocations(testCtx(), makeToolRequest("tool", args))
	require.NoError(t, err)
	assert.NotContains(t, resultError(t, result), "editor role", "reading asks for no role")

	h = failing(errors.New(`unexpected status 429: {"status":"error","error":{"code":"synthetic_run_too_many"}}`))
	result, err = h.handleRunSyntheticCheck(testCtx(), makeToolRequest("tool", args))
	require.NoError(t, err)
	assert.Contains(t, resultError(t, result), "less than 10 seconds ago")

	h = failing(errors.New(`unexpected status 501: {"status":"error","error":{"code":"synthetic_results_unavailable"}}`))
	result, err = h.handleGetSyntheticCheckSummary(testCtx(), makeToolRequest("tool", args))
	require.NoError(t, err)
	assert.Contains(t, resultError(t, result), "no telemetry store")
}
