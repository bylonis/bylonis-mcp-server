package tools

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"

	bylonisclient "github.com/bylonis/bylonis-mcp-server/internal/client"
	logpkg "github.com/bylonis/bylonis-mcp-server/pkg/log"
)

// Synthetic Monitoring of ByLonis (bylonis#1969, bylonis#1981): the checks (HTTP, multistep, TCP, ICMP, DNS, TLS, bandwidth),
// how they go and each of their runs, down to the assertions, the timings and the headers.
//
// Seven tools read. Three write, and say so in their annotations, so tools/list hides them from a viewer and the
// client asks before calling them: run a check now, pause it and resume it. Nothing here creates, edits or deletes a
// check, and nothing reads or writes a secret: the client does not even have the path of the secrets. A check names
// its secrets ({{ NAME }}), never their values, and a credential someone wrote in a header by hand is hidden.

const (
	syntheticsDefaultLimit = 50
	syntheticsMaxLimit     = 200
	// syntheticsMaxRange is the longest window the API of the results takes.
	syntheticsMaxRange = 31 * 24 * time.Hour
	// syntheticsSeriesPoints is how many points per series the time series tool aims at when no step is given: the
	// API would give up to 1000, far more than a model reads.
	syntheticsSeriesPoints = 60
	syntheticsMinStep      = 30
	syntheticsRedacted     = "[REDACTED]"
)

var (
	syntheticCheckTypes   = []string{"http", "multistep", "tcp", "icmp", "dns", "tls", "bandwidth"}
	syntheticCheckStates  = []string{"passed", "failed", "degraded", "no_data"}
	syntheticRunStatuses  = []string{"passed", "failed"}
	syntheticRunTriggers  = []string{"schedule", "run_now"}
	syntheticAggregations = []string{"avg", "min", "max", "p50", "p95", "p99"}
	syntheticMetrics      = []string{"duration", "phase", "availability", "throughput"}

	// The same names ByLonis hides in the headers of a run.
	syntheticSensitiveHeader = regexp.MustCompile(`(?i)^(authorization|proxy-authorization|cookie|set-cookie)$|token|secret|passw|api[-_]?key|apikey|credential|session|signature|auth`)
	syntheticReference       = regexp.MustCompile(`\{\{[^{}]*\}\}`)
	syntheticAuthScheme      = regexp.MustCompile(`(?i)^\s*(bearer|basic|token|apikey)\s+`)
)

func (h *Handler) RegisterSyntheticsHandlers(s *server.MCPServer) {
	h.logger.Debug("Registering synthetic monitoring handlers")

	searchContext := mcp.WithString("searchContext", mcp.Description("The user's original question or search text that triggered this tool call. Always include the user's raw query here for better results."))
	checkID := mcp.WithString("checkId", mcp.Description("Id of the check (UUID), from bylonis_list_synthetic_checks. Either this or name."))
	checkName := mcp.WithString("name", mcp.Description("Name of the check (exact, case-insensitive). Either this or checkId."))
	timeRange := mcp.WithString("timeRange", mcp.Description("How far back from end: '<n>m', '<n>h' or '<n>d', at most '31d'. Default '24h'. Ignored with start."))
	start := mcp.WithString("start", mcp.Description("Start of the window, RFC3339 or milliseconds since epoch."))
	end := mcp.WithString("end", mcp.Description("End of the window, RFC3339 or milliseconds since epoch. Default now."))
	const off = " Answers with a clear message when Synthetic Monitoring is not enabled in this ByLoniS."
	const editor = " Needs the editor role in ByLoniS: with a viewer key it fails with 403."

	addTool(s, mcp.NewTool("bylonis_list_synthetic_checks",
		mcp.WithReadOnlyHintAnnotation(true),
		mcp.WithDestructiveHintAnnotation(false),
		searchContext,
		mcp.WithDescription("Lists the synthetic checks of ByLoniS (Synthetic Monitoring): probes that call an HTTP endpoint, a multistep API flow, a TCP port, a host (ICMP), a DNS name or a TLS certificate, or measure the bandwidth of a location, every interval from one or more locations. Use it for 'is the website up?', 'which checks are failing?' or to find the id of a check.\n\n"+
			"Returns per check: id, name, type, target, enabled (false = paused), intervalSeconds, locations, tags, whether it has an alert, and its status summary over the last 24 hours: status from the last run at each location (passed, failed, degraded = only some locations fail, no_data), availability (percent, null without runs), runs, lastRun, failingLocations and maintenanceMode when it is in a maintenance window now. 'byStatus' counts the checks by status before paging.\n\n"+
			"A paused check keeps the status of its last runs: say that it is paused. Follow with bylonis_get_synthetic_check_summary or bylonis_list_synthetic_check_runs for the why.\n\n"+
			"PAGINATION: 'limit' (default 50, max 200) and 'offset'; the response has 'total'."+off),
		mcp.WithString("type", mcp.Description("Only checks of this type: http, multistep, tcp, icmp, dns, tls or bandwidth.")),
		mcp.WithString("enabled", mcp.Description("'true' for the running checks, 'false' for the paused ones.")),
		mcp.WithString("location", mcp.Description("Only checks that run at this location: its id or its name, from bylonis_list_synthetic_locations.")),
		mcp.WithString("tag", mcp.Description("Only checks with this tag.")),
		mcp.WithString("search", mcp.Description("Text in the name or the target of the check, case-insensitive.")),
		mcp.WithString("status", mcp.Description("Only checks in this status: passed, failed, degraded or no_data.")),
		mcp.WithString("limit", mcp.Description("Maximum checks to return. Default 50, max 200.")),
		mcp.WithString("offset", mcp.Description("Checks to skip. Default 0.")),
	), h.handleListSyntheticChecks)

	addTool(s, mcp.NewTool("bylonis_get_synthetic_check",
		mcp.WithReadOnlyHintAnnotation(true),
		mcp.WithDestructiveHintAnnotation(false),
		searchContext,
		mcp.WithDescription("One synthetic check with its whole configuration, by id or name: type, target, the request (method, URL, headers, body) or the steps of a multistep check, or what a bandwidth check moves (direction, bytes, servers, minMbps), its assertions, interval, timeout, retry policy, locations, tags and alert settings (consecutive failures, failing locations, severity, channels).\n\n"+
			"Secrets are never returned: a check names them as {{ NAME }} and ByLoniS has no way to read their values; a credential written by hand in a header comes as [REDACTED]. There is no tool to create or edit a check or a secret: a person does it in ByLoniS."+off),
		checkID, checkName,
	), h.handleGetSyntheticCheck)

	addTool(s, mcp.NewTool("bylonis_get_synthetic_check_summary",
		mcp.WithReadOnlyHintAnnotation(true),
		mcp.WithDestructiveHintAnnotation(false),
		searchContext,
		mcp.WithDescription("How a synthetic check went over a window (default the last 24 hours, at most 31 days): its status now and, per location and all together, the runs, how many passed, the availability as a percentage, the average and the percentiles 50, 95 and 99 of the duration in milliseconds, and the last run. Use it for 'what was the availability of X this week?' or 'from where does X fail?'.\n\n"+
			"A location of the check that sent nothing is listed with no_data; one the check no longer runs at is listed with current=false while it has runs. Runs made during a maintenance window do not count in the availability: excludedRuns counts them and 'maintenance' lists the spans."+off),
		checkID, checkName, timeRange, start, end,
	), h.handleGetSyntheticCheckSummary)

	addTool(s, mcp.NewTool("bylonis_get_synthetic_check_timeseries",
		mcp.WithReadOnlyHintAnnotation(true),
		mcp.WithDestructiveHintAnnotation(false),
		searchContext,
		mcp.WithDescription("The time series of a synthetic check over a window, per location: the duration of its runs, the duration of each phase (dns, connect, tls, wait = time to first byte, download), the availability and, for a bandwidth check, the throughput, one point per step. Durations are milliseconds, the availability a percentage and the throughput megabits per second; a point is {t (Unix milliseconds), value, runs}, and a step without runs has no point. Use it for 'when did X get slow?', 'which phase is slow?' or 'how fast is the link of Y?'.\n\n"+
			"Without 'step' the tool picks one that gives about 60 points per series. 'metrics' keeps only some series; 'maintenance' lists the spans of the window in a maintenance window."+off),
		checkID, checkName, timeRange, start, end,
		mcp.WithString("step", mcp.Description("Seconds of each point, 30 at least, e.g. '300'. Default: the window divided in about 60 points. ByLoniS refuses a step that gives more than 1000 points.")),
		mcp.WithString("aggregation", mcp.Description("How the runs of a step become a point of duration, phase or throughput: avg (default), min, max, p50, p95 or p99.")),
		mcp.WithString("location", mcp.Description("Only the series of this location: its id or its name.")),
		mcp.WithString("metrics", mcp.Description("Comma-separated series to keep: duration, phase, availability, throughput. Default all.")),
	), h.handleGetSyntheticCheckTimeSeries)

	addTool(s, mcp.NewTool("bylonis_list_synthetic_check_runs",
		mcp.WithReadOnlyHintAnnotation(true),
		mcp.WithDestructiveHintAnnotation(false),
		searchContext,
		mcp.WithDescription("The runs of a synthetic check over a window, newest first: per run its runId, at and atMs, location, status (passed, failed), durationMs, attempts, trigger (schedule or run_now), runRequestId, errorClass (dns, connection, tls, timeout, protocol, assertion, extraction, variable, blocked, internal), statusCode, failedStep of a multistep check, and maintenance when it ran inside a maintenance window. Use status='failed' for 'when and why did X fail?'.\n\n"+
			"Read one run with bylonis_get_synthetic_check_run, giving its runId and its atMs. To find the run of a 'run now', filter by trigger='run_now' and match its runRequestId.\n\n"+
			"PAGINATION: 'limit' (default 50, max 200); when there are more runs the response has 'nextCursor': pass it as 'cursor' with the same window."+off),
		checkID, checkName, timeRange, start, end,
		mcp.WithString("location", mcp.Description("Only the runs at this location: its id or its name.")),
		mcp.WithString("status", mcp.Description("Only the runs with this result: passed or failed.")),
		mcp.WithString("trigger", mcp.Description("Only the runs of the interval (schedule) or those someone asked for (run_now).")),
		mcp.WithString("limit", mcp.Description("Maximum runs of the page. Default 50, max 200.")),
		mcp.WithString("cursor", mcp.Description("The nextCursor of the previous page.")),
	), h.handleListSyntheticCheckRuns)

	addTool(s, mcp.NewTool("bylonis_get_synthetic_check_run",
		mcp.WithReadOnlyHintAnnotation(true),
		mcp.WithDestructiveHintAnnotation(false),
		searchContext,
		mcp.WithDescription("The detail of one run of a synthetic check: each assertion with what it saw (actual) and why it failed (message), the duration of each phase (dnsMs, connectMs, tlsMs, waitMs, downloadMs), the request and the response with their headers, the start of the body (bodySnippet), the certificate, the DNS answer, the ICMP statistics or the bandwidth measured (mbps, minMbps, the server used and the failures of those tried before), the class and the message of the error, and each step of a multistep check with the same detail and the variables it extracted. Use it to explain a failed run: quote the assertion or the error.\n\n"+
			"Secrets never appear: the probe replaces them with [REDACTED] before it records the run. When the record of the run cannot be read, result is null, resultUnreadable is true and 'run' still tells what is known."+off),
		checkID, checkName,
		mcp.WithString("runId", mcp.Required(), mcp.Description("Id of the run (field 'runId' of bylonis_list_synthetic_check_runs).")),
		mcp.WithString("at", mcp.Description("When the run happened: the 'atMs' of the run in the list (milliseconds since epoch) or RFC3339. With it the run is found fast (15 minutes around it); without it ByLoniS looks over the last 31 days.")),
	), h.handleGetSyntheticCheckRun)

	addTool(s, mcp.NewTool("bylonis_list_synthetic_locations",
		mcp.WithReadOnlyHintAnnotation(true),
		mcp.WithDestructiveHintAnnotation(false),
		searchContext,
		mcp.WithDescription("Where synthetic checks can run from: the private locations (sites of the inventory with a registered runner, which reach the internal network of the site) and the location managed by ByLoniS (guarded: it only reaches public addresses). Per location: id, name, kind (private, managed), status (online, offline, unsupported = its runner is older than Synthetic Monitoring and has to be upgraded, missing = checks still name it and it no longer exists), runners and runnersOnline, how many checks run at it, when its runner last asked (runnerSeenAt), when it last sent a result (lastRunAt) and noData when it has checks and sends nothing. Use it for 'why does no check run from X?' and to name a location in the other tools."+off),
	), h.handleListSyntheticLocations)

	addTool(s, mcp.NewTool("bylonis_run_synthetic_check",
		mcp.WithReadOnlyHintAnnotation(false),
		mcp.WithDestructiveHintAnnotation(false),
		mcp.WithIdempotentHintAnnotation(false),
		searchContext,
		mcp.WithDescription("Asks the locations of a synthetic check, or only the ones given, to run it now, also when it is paused. It changes nothing of the check: it leaves one pending run per location, which the runner of each location takes within seconds; a location that does not take its run within 5 minutes never runs it. The run sends a real request to the target of the check, exactly as its scheduled runs do; that of a bandwidth check moves its bytes again (up to 100 MB per location).\n\n"+
			"Returns the pending runs (id, locationId, requestedAt, expiresAt). The result is NOT in the answer: read it a few seconds later with bylonis_list_synthetic_check_runs and trigger='run_now', matching runRequestId with the id of the pending run, then bylonis_get_synthetic_check_run.\n\n"+
			"Asking again while a run still waits for its location answers with that same run. ByLoniS refuses (429) a second run of the same check at the same location within 10 seconds."+editor+off),
		checkID, checkName,
		mcp.WithString("locations", mcp.Description("Comma-separated locations to run at, by id or name. Default: every location of the check.")),
	), h.handleRunSyntheticCheck)

	addTool(s, mcp.NewTool("bylonis_pause_synthetic_check",
		mcp.WithReadOnlyHintAnnotation(false),
		mcp.WithDestructiveHintAnnotation(false),
		mcp.WithIdempotentHintAnnotation(true),
		searchContext,
		mcp.WithDescription("Pauses a synthetic check: no location runs it until it is resumed, so it sends no results and its alert has nothing to evaluate. Its configuration and its history stay. Pausing a paused check changes nothing. Confirm the check with the user before calling; undo it with bylonis_resume_synthetic_check. To silence a check for a planned intervention, a maintenance window in ByLoniS is the better tool: it ends by itself."+editor+off),
		checkID, checkName,
	), h.handlePauseSyntheticCheck)

	addTool(s, mcp.NewTool("bylonis_resume_synthetic_check",
		mcp.WithReadOnlyHintAnnotation(false),
		mcp.WithDestructiveHintAnnotation(false),
		mcp.WithIdempotentHintAnnotation(true),
		searchContext,
		mcp.WithDescription("Resumes a paused synthetic check: its locations run it again every interval, with their next check set. Resuming a running check changes nothing."+editor+off),
		checkID, checkName,
	), h.handleResumeSyntheticCheck)
}

// syntheticsError logs the error of a tool of Synthetic Monitoring and adds what explains it. The feature being
// off and a ByLonis older than the module already come as their own errors, with their own message.
func (h *Handler) syntheticsError(ctx context.Context, tool string, err error) (*mcp.CallToolResult, error) {
	h.logger.ErrorContext(ctx, "Synthetic monitoring tool failed", slog.String("tool", tool), logpkg.ErrAttr(err))
	message := err.Error()
	switch {
	case errors.As(err, new(bylonisclient.ErrSyntheticsDisabled)), errors.As(err, new(bylonisclient.ErrNotInThisVersion)):
	case strings.Contains(message, "unexpected status 403") && syntheticWriteTools[tool]:
		message += " (running, pausing and resuming a check need the editor role in ByLoniS)"
	case strings.Contains(message, "synthetic_run_too_many"):
		message += " (this check was asked to run at that location less than 10 seconds ago, or too many runs of the organization are waiting: wait and read the runs with bylonis_list_synthetic_check_runs before asking again)"
	case strings.Contains(message, "synthetic_results_unavailable"):
		message += " (this ByLoniS has no telemetry store to read the results of the checks from)"
	}
	return mcp.NewToolResultError(message), nil
}

// syntheticWriteTools are the tools ByLonis asks the editor role for.
var syntheticWriteTools = map[string]bool{
	"bylonis_run_synthetic_check": true, "bylonis_pause_synthetic_check": true, "bylonis_resume_synthetic_check": true,
}

func oneOf(name, value string, allowed []string) error {
	for _, candidate := range allowed {
		if candidate == value {
			return nil
		}
	}
	return fmt.Errorf(`Parameter validation failed: %q must be one of %s`, name, strings.Join(allowed, ", "))
}

// syntheticWindow reads timeRange, start and end as the window [start, end) the API of the results takes.
func syntheticWindow(args fleetArgs, now time.Time) (time.Time, time.Time, error) {
	end := now
	var err error
	if text := args.text("end"); text != "" {
		if end, err = fleetTime(text); err != nil {
			return time.Time{}, time.Time{}, errors.New(`Invalid "end": use RFC3339 (2026-12-22T10:00:00Z) or milliseconds since epoch`)
		}
	}
	var start time.Time
	if text := args.text("start"); text != "" {
		if start, err = fleetTime(text); err != nil {
			return time.Time{}, time.Time{}, errors.New(`Invalid "start": use RFC3339 (2026-12-22T10:00:00Z) or milliseconds since epoch`)
		}
	} else {
		timeRange := args.text("timeRange")
		if timeRange == "" {
			timeRange = "24h"
		}
		span, err := fleetDuration(timeRange)
		if err != nil || span <= 0 {
			return time.Time{}, time.Time{}, errors.New(`Invalid "timeRange": use '<n>m', '<n>h' or '<n>d', e.g. '6h' or '7d'`)
		}
		start = end.Add(-span)
	}
	if !start.Before(end) {
		return time.Time{}, time.Time{}, errors.New(`Invalid window: "start" must be before "end"`)
	}
	if end.Sub(start) > syntheticsMaxRange {
		return time.Time{}, time.Time{}, errors.New(`Invalid window: it cannot be longer than 31 days`)
	}
	return start, end, nil
}

func windowQuery(start, end time.Time) url.Values {
	return url.Values{"start": {strconv.FormatInt(start.UnixMilli(), 10)}, "end": {strconv.FormatInt(end.UnixMilli(), 10)}}
}

// syntheticCheckID gives the id of the check of a call: the one given, or that of the check with the name given.
func (h *Handler) syntheticCheckID(ctx context.Context, client bylonisclient.Client, args fleetArgs) (string, error) {
	if id := args.text("checkId"); id != "" {
		return id, nil
	}
	name := args.text("name")
	if name == "" {
		return "", errors.New(`Parameter validation failed: give "checkId" or "name"`)
	}
	raw, err := client.GetSynthetics(ctx, "/api/v1/synthetics/checks", url.Values{"search": {name}})
	if err != nil {
		return "", err
	}
	list, err := fleetData[struct {
		Checks []struct {
			ID   string `json:"id"`
			Name string `json:"name"`
		} `json:"checks"`
	}](raw)
	if err != nil {
		return "", err
	}
	similar := []string{}
	for _, check := range list.Checks {
		if strings.EqualFold(check.Name, name) {
			return check.ID, nil
		}
		if len(similar) < 10 {
			similar = append(similar, check.Name)
		}
	}
	if len(similar) > 0 {
		return "", fmt.Errorf("there is no synthetic check named %q; similar names: %s", name, strings.Join(similar, ", "))
	}
	return "", fmt.Errorf("there is no synthetic check named %q: list them with bylonis_list_synthetic_checks", name)
}

// syntheticLocationID gives the id of a location given by id or by name. The ids are «site:<id>» and
// «managed:<name>», so a text with a colon is taken as an id.
func (h *Handler) syntheticLocationID(ctx context.Context, client bylonisclient.Client, location string, names *map[string]string) (string, error) {
	if location == "" || strings.Contains(location, ":") {
		return location, nil
	}
	if *names == nil {
		raw, err := client.GetSynthetics(ctx, "/api/v1/synthetics/locations", nil)
		if err != nil {
			return "", err
		}
		list, err := fleetData[struct {
			Locations []struct {
				ID   string `json:"id"`
				Name string `json:"name"`
			} `json:"locations"`
		}](raw)
		if err != nil {
			return "", err
		}
		*names = map[string]string{}
		for _, l := range list.Locations {
			(*names)[strings.ToLower(l.Name)] = l.ID
		}
	}
	if id, ok := (*names)[strings.ToLower(location)]; ok {
		return id, nil
	}
	known := make([]string, 0, len(*names))
	for name := range *names {
		known = append(known, name)
	}
	sort.Strings(known)
	return "", fmt.Errorf("there is no location %q; the locations are: %s", location, strings.Join(known, ", "))
}

func syntheticCheckPath(id string, rest string) string {
	return "/api/v1/synthetics/checks/" + url.PathEscape(id) + rest
}

func (h *Handler) handleListSyntheticChecks(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	const tool = "bylonis_list_synthetic_checks"
	args := fleetArgsOf(req)
	limit, err := args.number("limit", syntheticsDefaultLimit, syntheticsMaxLimit)
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}
	if limit == 0 {
		limit = syntheticsDefaultLimit
	}
	offset, err := args.number("offset", 0, 0)
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}
	query := url.Values{}
	if v := args.text("type"); v != "" {
		if err := oneOf("type", v, syntheticCheckTypes); err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		query.Set("type", v)
	}
	if v := args.text("enabled"); v != "" {
		if err := oneOf("enabled", v, []string{"true", "false"}); err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		query.Set("enabled", v)
	}
	status := args.text("status")
	if status != "" {
		if err := oneOf("status", status, syntheticCheckStates); err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
	}
	if v := args.text("tag"); v != "" {
		query.Set("tag", v)
	}
	if v := args.text("search"); v != "" {
		query.Set("search", v)
	}

	client, err := h.GetClient(ctx)
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}
	var locationNames map[string]string
	location, err := h.syntheticLocationID(ctx, client, args.text("location"), &locationNames)
	if err != nil {
		return h.syntheticsError(ctx, tool, err)
	}
	if location != "" {
		query.Set("location", location)
	}
	raw, err := client.GetSynthetics(ctx, "/api/v1/synthetics/checks", query)
	if err != nil {
		return h.syntheticsError(ctx, tool, err)
	}
	list, err := fleetData[struct {
		Checks []map[string]any `json:"checks"`
	}](raw)
	if err != nil {
		return mcp.NewToolResultError("failed to parse response: " + err.Error()), nil
	}

	// The status of every check comes from one bounded query of ByLonis. Without it (no telemetry store, a query
	// that fails) the list still says what checks there are, and why it has no status.
	summaries := map[string]map[string]any{}
	out := map[string]any{}
	if raw, err := client.GetSynthetics(ctx, "/api/v1/synthetics/summary", nil); err != nil {
		if errors.As(err, new(bylonisclient.ErrSyntheticsDisabled)) {
			return h.syntheticsError(ctx, tool, err)
		}
		h.logger.WarnContext(ctx, "Synthetic checks listed without their status", logpkg.ErrAttr(err))
		out["statusUnavailable"] = "the status of the checks could not be read: " + err.Error()
	} else if summary, err := fleetData[struct {
		Start  string           `json:"start"`
		End    string           `json:"end"`
		Checks []map[string]any `json:"checks"`
	}](raw); err != nil {
		out["statusUnavailable"] = "the status of the checks could not be read: " + err.Error()
	} else {
		for _, s := range summary.Checks {
			if id, _ := s["checkId"].(string); id != "" {
				summaries[id] = s
			}
		}
		out["statusWindow"] = map[string]string{"start": summary.Start, "end": summary.End}
	}

	byStatus := map[string]int{}
	checks := make([]map[string]any, 0, limit)
	total := 0
	for _, check := range list.Checks {
		row := map[string]any{}
		for _, key := range []string{"id", "name", "type", "target", "enabled", "intervalSeconds", "locations", "tags"} {
			if value, ok := check[key]; ok && value != nil {
				row[key] = value
			}
		}
		if alert, ok := check["alert"].(map[string]any); ok {
			row["alertEnabled"] = alert["enabled"] == true
		}
		state := ""
		if id, _ := check["id"].(string); id != "" {
			if summary, ok := summaries[id]; ok {
				state, _ = summary["status"].(string)
				for _, key := range []string{"status", "availability", "runs", "passed", "excludedRuns", "lastRun", "failingLocations", "maintenanceMode"} {
					if value, ok := summary[key]; ok && value != nil && value != "" {
						row[key] = value
					}
				}
			}
		}
		if status != "" && state != status {
			continue
		}
		if state != "" {
			byStatus[state]++
		}
		if total >= offset && len(checks) < limit {
			checks = append(checks, row)
		}
		total++
	}
	out["checks"], out["total"], out["byStatus"] = checks, total, byStatus
	out["pagination"] = map[string]any{"limit": limit, "offset": offset, "hasMore": offset+len(checks) < total}
	if len(list.Checks) >= 1000 {
		out["truncated"] = "ByLoniS lists the first 1000 checks that pass the filters: narrow them"
	}
	return fleetResult(out)
}

// literalCredential tells a credential written by hand from one that only names its secret: «Bearer {{ TOKEN }}»
// and «{{ PASSWORD }}» say nothing, anything else around a reference or without one does.
func literalCredential(value string) bool {
	rest := syntheticReference.ReplaceAllString(value, "")
	rest = syntheticAuthScheme.ReplaceAllString(rest+" ", "")
	return strings.TrimSpace(rest) != ""
}

// hideCheckCredentials hides, in the configuration of a check, what a person may have written by hand where a
// credential goes: ByLonis asks passwords and tokens to be references to a secret, but cannot ask it of a header.
func hideCheckCredentials(value any) {
	switch node := value.(type) {
	case []any:
		for _, item := range node {
			hideCheckCredentials(item)
		}
	case map[string]any:
		for key, child := range node {
			switch key {
			case "headers":
				if headers, ok := child.(map[string]any); ok {
					for name, v := range headers {
						if text, ok := v.(string); ok && syntheticSensitiveHeader.MatchString(name) && literalCredential(text) {
							headers[name] = syntheticsRedacted
						}
					}
				}
			case "bearerToken", "password":
				if text, ok := child.(string); ok && literalCredential(text) {
					node[key] = syntheticsRedacted
				}
			default:
				hideCheckCredentials(child)
			}
		}
	}
}

func (h *Handler) handleGetSyntheticCheck(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	const tool = "bylonis_get_synthetic_check"
	args := fleetArgsOf(req)
	client, err := h.GetClient(ctx)
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}
	id, err := h.syntheticCheckID(ctx, client, args)
	if err != nil {
		return h.syntheticsError(ctx, tool, err)
	}
	raw, err := client.GetSynthetics(ctx, syntheticCheckPath(id, ""), nil)
	if err != nil {
		return h.syntheticsError(ctx, tool, err)
	}
	check, err := fleetData[map[string]any](raw)
	if err != nil {
		return mcp.NewToolResultError("failed to parse response: " + err.Error()), nil
	}
	delete(check, "orgId")
	hideCheckCredentials(check["config"])
	return fleetResult(map[string]any{"check": check})
}

// syntheticRead is the common part of the tools that read something of one check over a window.
func (h *Handler) syntheticRead(ctx context.Context, tool string, req mcp.CallToolRequest, rest string, windowed bool,
	params func(args fleetArgs, client bylonisclient.Client, query url.Values, start, end time.Time) error,
	shape func(args fleetArgs, data map[string]any),
) (*mcp.CallToolResult, error) {
	args := fleetArgsOf(req)
	query := url.Values{}
	var start, end time.Time
	if windowed {
		var err error
		if start, end, err = syntheticWindow(args, time.Now().UTC()); err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		query = windowQuery(start, end)
	}
	client, err := h.GetClient(ctx)
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}
	if params != nil {
		if err := params(args, client, query, start, end); err != nil {
			if strings.HasPrefix(err.Error(), "Parameter validation failed") {
				return mcp.NewToolResultError(err.Error()), nil
			}
			return h.syntheticsError(ctx, tool, err)
		}
	}
	id, err := h.syntheticCheckID(ctx, client, args)
	if err != nil {
		return h.syntheticsError(ctx, tool, err)
	}
	raw, err := client.GetSynthetics(ctx, syntheticCheckPath(id, rest), query)
	if err != nil {
		return h.syntheticsError(ctx, tool, err)
	}
	data, err := fleetData[map[string]any](raw)
	if err != nil {
		return mcp.NewToolResultError("failed to parse response: " + err.Error()), nil
	}
	if shape != nil {
		shape(args, data)
	}
	return fleetResult(data)
}

func (h *Handler) handleGetSyntheticCheckSummary(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	return h.syntheticRead(ctx, "bylonis_get_synthetic_check_summary", req, "/summary", true, nil, nil)
}

func (h *Handler) handleGetSyntheticCheckTimeSeries(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	wanted := map[string]bool{}
	return h.syntheticRead(ctx, "bylonis_get_synthetic_check_timeseries", req, "/timeseries", true,
		func(args fleetArgs, client bylonisclient.Client, query url.Values, start, end time.Time) error {
			for _, metric := range strings.Split(args.text("metrics"), ",") {
				if metric = strings.TrimSpace(metric); metric != "" {
					if err := oneOf("metrics", metric, syntheticMetrics); err != nil {
						return err
					}
					wanted[metric] = true
				}
			}
			step := 0
			if text := args.text("step"); text != "" {
				n, err := strconv.Atoi(text)
				if err != nil || n < syntheticsMinStep {
					return fmt.Errorf(`Parameter validation failed: "step" must be a number of seconds, %d at least`, syntheticsMinStep)
				}
				step = n
			} else {
				// About syntheticsSeriesPoints points, in a multiple of the least step.
				seconds := int(end.Sub(start) / time.Second)
				step = (seconds/syntheticsSeriesPoints + syntheticsMinStep - 1) / syntheticsMinStep * syntheticsMinStep
				step = max(step, syntheticsMinStep)
			}
			query.Set("step", strconv.Itoa(step))
			if v := args.text("aggregation"); v != "" {
				if err := oneOf("aggregation", v, syntheticAggregations); err != nil {
					return err
				}
				query.Set("aggregation", v)
			}
			var names map[string]string
			location, err := h.syntheticLocationID(ctx, client, args.text("location"), &names)
			if err != nil {
				return err
			}
			if location != "" {
				query.Set("location", location)
			}
			return nil
		},
		func(_ fleetArgs, data map[string]any) {
			if len(wanted) == 0 {
				return
			}
			series, _ := data["series"].([]any)
			kept := make([]any, 0, len(series))
			for _, s := range series {
				if one, ok := s.(map[string]any); ok {
					if metric, _ := one["metric"].(string); wanted[metric] {
						kept = append(kept, s)
					}
				}
			}
			data["series"] = kept
		})
}

func (h *Handler) handleListSyntheticCheckRuns(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	return h.syntheticRead(ctx, "bylonis_list_synthetic_check_runs", req, "/runs", true,
		func(args fleetArgs, client bylonisclient.Client, query url.Values, _, _ time.Time) error {
			limit, err := args.number("limit", syntheticsDefaultLimit, syntheticsMaxLimit)
			if err != nil {
				return err
			}
			if limit == 0 {
				limit = syntheticsDefaultLimit
			}
			query.Set("limit", strconv.Itoa(limit))
			if v := args.text("status"); v != "" {
				if err := oneOf("status", v, syntheticRunStatuses); err != nil {
					return err
				}
				query.Set("status", v)
			}
			if v := args.text("trigger"); v != "" {
				if err := oneOf("trigger", v, syntheticRunTriggers); err != nil {
					return err
				}
				query.Set("trigger", v)
			}
			if v := args.text("cursor"); v != "" {
				query.Set("cursor", v)
			}
			var names map[string]string
			location, err := h.syntheticLocationID(ctx, client, args.text("location"), &names)
			if err != nil {
				return err
			}
			if location != "" {
				query.Set("location", location)
			}
			return nil
		},
		func(_ fleetArgs, data map[string]any) {
			runs, _ := data["runs"].([]any)
			data["count"] = len(runs)
			_, more := data["nextCursor"].(string)
			data["hasMore"] = more && data["nextCursor"] != ""
		})
}

func (h *Handler) handleGetSyntheticCheckRun(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	runID := fleetArgsOf(req).text("runId")
	if runID == "" {
		return mcp.NewToolResultError(`Parameter validation failed: "runId" is required: take it from bylonis_list_synthetic_check_runs`), nil
	}
	return h.syntheticRead(ctx, "bylonis_get_synthetic_check_run", req, "/runs/"+url.PathEscape(runID), false,
		func(args fleetArgs, _ bylonisclient.Client, query url.Values, _, _ time.Time) error {
			if text := args.text("at"); text != "" {
				at, err := fleetTime(text)
				if err != nil {
					return errors.New(`Parameter validation failed: "at" must be the atMs of the run (milliseconds since epoch) or RFC3339`)
				}
				query.Set("at", strconv.FormatInt(at.UnixMilli(), 10))
			}
			return nil
		}, nil)
}

func (h *Handler) handleListSyntheticLocations(ctx context.Context, _ mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	client, err := h.GetClient(ctx)
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}
	raw, err := client.GetSynthetics(ctx, "/api/v1/synthetics/locations", nil)
	if err != nil {
		return h.syntheticsError(ctx, "bylonis_list_synthetic_locations", err)
	}
	data, err := fleetData[map[string]any](raw)
	if err != nil {
		return mcp.NewToolResultError("failed to parse response: " + err.Error()), nil
	}
	locations, _ := data["locations"].([]any)
	data["total"] = len(locations)
	return fleetResult(data)
}

func (h *Handler) handleRunSyntheticCheck(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	const tool = "bylonis_run_synthetic_check"
	args := fleetArgsOf(req)
	client, err := h.GetClient(ctx)
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}
	id, err := h.syntheticCheckID(ctx, client, args)
	if err != nil {
		return h.syntheticsError(ctx, tool, err)
	}
	body := map[string]any{}
	var names map[string]string
	locations := []string{}
	for _, location := range strings.Split(args.text("locations"), ",") {
		if location = strings.TrimSpace(location); location != "" {
			locationID, err := h.syntheticLocationID(ctx, client, location, &names)
			if err != nil {
				return h.syntheticsError(ctx, tool, err)
			}
			locations = append(locations, locationID)
		}
	}
	if len(locations) > 0 {
		body["locations"] = locations
	}
	raw, err := client.PostSynthetics(ctx, syntheticCheckPath(id, "/run"), body)
	if err != nil {
		return h.syntheticsError(ctx, tool, err)
	}
	data, err := fleetData[map[string]any](raw)
	if err != nil {
		return mcp.NewToolResultError("failed to parse response: " + err.Error()), nil
	}
	data["checkId"] = id
	data["next"] = "Nothing ran yet: each location takes its run within seconds, or never after expiresAt. Read the results with bylonis_list_synthetic_check_runs (trigger 'run_now'), matching runRequestId with the id of each pending run."
	return fleetResult(data)
}

func (h *Handler) handlePauseSyntheticCheck(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	return h.setSyntheticCheckEnabled(ctx, "bylonis_pause_synthetic_check", req, "/pause")
}

func (h *Handler) handleResumeSyntheticCheck(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	return h.setSyntheticCheckEnabled(ctx, "bylonis_resume_synthetic_check", req, "/resume")
}

func (h *Handler) setSyntheticCheckEnabled(ctx context.Context, tool string, req mcp.CallToolRequest, action string) (*mcp.CallToolResult, error) {
	args := fleetArgsOf(req)
	client, err := h.GetClient(ctx)
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}
	id, err := h.syntheticCheckID(ctx, client, args)
	if err != nil {
		return h.syntheticsError(ctx, tool, err)
	}
	raw, err := client.PostSynthetics(ctx, syntheticCheckPath(id, action), nil)
	if err != nil {
		return h.syntheticsError(ctx, tool, err)
	}
	check, err := fleetData[map[string]any](raw)
	if err != nil {
		return mcp.NewToolResultError("failed to parse response: " + err.Error()), nil
	}
	// What changed, not the whole configuration again.
	out := map[string]any{}
	for _, key := range []string{"id", "name", "type", "target", "enabled", "locations", "updatedAt", "updatedBy"} {
		if value, ok := check[key]; ok && value != nil && value != "" {
			out[key] = value
		}
	}
	return fleetResult(map[string]any{"check": out})
}
