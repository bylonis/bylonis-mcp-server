package client

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"regexp"
	"strings"
)

// Synthetic Monitoring of ByLonis (bylonis#1969, bylonis#1981): the checks, their results and their locations.
// Only the paths below. The secrets of the checks (/api/v1/synthetics/secrets) are not among them, and neither is
// creating, editing or deleting a check, nor its maintenance windows: the MCP reads, asks for a run and pauses.

const (
	syntheticID    = `[0-9a-zA-Z-]+`
	syntheticsRoot = `^/api/v1/synthetics`
)

// syntheticsGets are the only paths GetSynthetics reads.
var syntheticsGets = []*regexp.Regexp{
	regexp.MustCompile(syntheticsRoot + `/checks$`),
	regexp.MustCompile(syntheticsRoot + `/summary$`),
	regexp.MustCompile(syntheticsRoot + `/locations$`),
	regexp.MustCompile(syntheticsRoot + `/checks/` + syntheticID + `$`),
	regexp.MustCompile(syntheticsRoot + `/checks/` + syntheticID + `/(summary|timeseries|runs)$`),
	regexp.MustCompile(syntheticsRoot + `/checks/` + syntheticID + `/runs/` + syntheticID + `$`),
}

// syntheticsPosts are the only paths PostSynthetics sends to: a run asked now, a pause and a resume.
var syntheticsPosts = []*regexp.Regexp{
	regexp.MustCompile(syntheticsRoot + `/checks/` + syntheticID + `/(run|pause|resume)$`),
}

// ErrSyntheticsDisabled is the answer of a ByLonis whose organization has Synthetic Monitoring off: every route of
// the module answers 404 feature_disabled while the flag enable_synthetics is off.
type ErrSyntheticsDisabled struct{}

func (ErrSyntheticsDisabled) Error() string {
	return "Synthetic Monitoring is not enabled in this ByLoniS: its API answers 404 while the feature (flag enable_synthetics) is off for the organization. There are no synthetic checks to read or run until an administrator of ByLoniS enables it"
}

// syntheticsError tells why a route of Synthetic Monitoring is not there: the feature is off, or this ByLonis is
// older than the module. A 404 of the API itself (a check or a run that does not exist) stays as it is.
func syntheticsError(path string, raw json.RawMessage, err error) (json.RawMessage, error) {
	if err != nil && errors.As(err, new(ErrNoSuchRoute)) {
		return nil, ErrNotInThisVersion{Path: path}
	}
	if err != nil {
		if message := err.Error(); strings.HasPrefix(message, "unexpected status 404") && strings.Contains(message, `"feature_disabled"`) {
			return nil, ErrSyntheticsDisabled{}
		}
		return nil, err
	}
	if trimmed := bytes.TrimSpace(raw); len(trimmed) > 0 && trimmed[0] == '<' {
		return nil, ErrNotInThisVersion{Path: path}
	}
	return raw, nil
}

// GetSynthetics reads Synthetic Monitoring: the checks, the summary of all of them, the locations, and of one check
// its summary, its time series, its runs and the detail of a run. Never a secret.
func (s *ByLonis) GetSynthetics(ctx context.Context, path string, query url.Values) (json.RawMessage, error) {
	if !matchesPath(syntheticsGets, path) {
		return nil, fmt.Errorf("not a path of Synthetic Monitoring the MCP reads: %s", path)
	}
	reqURL := s.baseURL + path
	if len(query) > 0 {
		reqURL += "?" + query.Encode()
	}
	s.logger.DebugContext(s.ensureTenantContext(ctx), "Reading Synthetic Monitoring from ByLoniS", slog.String("path", path))
	raw, err := s.doRequest(ctx, http.MethodGet, reqURL, nil, DefaultQueryTimeout)
	return syntheticsError(path, raw, err)
}

// PostSynthetics asks for a run of a check now, pauses it or resumes it. ByLonis asks for the editor role.
func (s *ByLonis) PostSynthetics(ctx context.Context, path string, body any) (json.RawMessage, error) {
	if !matchesPath(syntheticsPosts, path) {
		return nil, fmt.Errorf("not a path of Synthetic Monitoring the MCP writes to: %s", path)
	}
	if body == nil {
		body = struct{}{}
	}
	raw, err := json.Marshal(body)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal the body: %w", err)
	}
	s.logger.DebugContext(s.ensureTenantContext(ctx), "Writing to Synthetic Monitoring of ByLoniS", slog.String("path", path))
	answer, err := s.doRequest(ctx, http.MethodPost, s.baseURL+path, bytes.NewReader(raw), DefaultQueryTimeout)
	return syntheticsError(path, answer, err)
}
