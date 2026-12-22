package client

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	logpkg "github.com/bylonis/bylonis-mcp-server/pkg/log"
)

const syntheticCheck = "019b0000-0000-7000-8000-000000000001"

func TestSyntheticsOnlyReadsAndWritesItsPaths(t *testing.T) {
	var got []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		got = append(got, r.Method+" "+r.URL.RequestURI()+" "+string(body))
		_, _ = w.Write([]byte(`{"status":"success","data":{}}`))
	}))
	defer server.Close()
	client := NewClient(logpkg.New("error"), server.URL, "key", "BYLONIS-API-KEY", nil)
	ctx := context.Background()
	check := "/api/v1/synthetics/checks/" + syntheticCheck

	// Never a secret, a maintenance window, the alerts, nor anything outside the module.
	for _, path := range []string{
		"/api/v1/synthetics/secrets", "/api/v1/synthetics/secrets/" + syntheticCheck, "/api/v1/synthetics/maintenance",
		"/api/v1/synthetics/alerts/sync", check + "/alerts", check + "/maintenance", check + "/run",
		"/api/v1/synthetics/checks/../secrets", "/api/v1/synthetics/checks/a/b/c/d", "/api/v1/fleet/runners/synthetics/checkset",
		"/api/v1/rules", "/api/v1/syntheticsx/checks",
	} {
		if _, err := client.GetSynthetics(ctx, path, nil); err == nil {
			t.Errorf("GET %s: expected an error", path)
		}
	}
	// Never creating or editing a check, nor a secret.
	for _, path := range []string{
		"/api/v1/synthetics/checks", check, "/api/v1/synthetics/secrets", "/api/v1/synthetics/secrets/" + syntheticCheck,
		"/api/v1/synthetics/maintenance", "/api/v1/synthetics/alerts/sync", check + "/runs", check + "/run/../../secrets",
	} {
		if _, err := client.PostSynthetics(ctx, path, map[string]any{}); err == nil {
			t.Errorf("POST %s: expected an error", path)
		}
	}
	if len(got) != 0 {
		t.Fatalf("a refused path reached ByLoniS: %v", got)
	}

	for _, path := range []string{
		"/api/v1/synthetics/checks", "/api/v1/synthetics/summary", "/api/v1/synthetics/locations", check,
		check + "/summary", check + "/timeseries", check + "/runs", check + "/runs/" + syntheticCheck,
	} {
		if _, err := client.GetSynthetics(ctx, path, url.Values{"a": {"b c"}}); err != nil {
			t.Errorf("GET %s: %v", path, err)
		}
	}
	if _, err := client.PostSynthetics(ctx, check+"/run", map[string]any{"locations": []string{"managed:tampa"}}); err != nil {
		t.Fatal(err)
	}
	for _, action := range []string{"/pause", "/resume"} {
		if _, err := client.PostSynthetics(ctx, check+action, nil); err != nil {
			t.Fatal(err)
		}
	}
	if len(got) != 11 {
		t.Fatalf("expected 11 requests, got %d: %v", len(got), got)
	}
	if got[0] != "GET /api/v1/synthetics/checks?a=b+c " {
		t.Errorf("unexpected request %q", got[0])
	}
	if want := "POST " + check + `/run {"locations":["managed:tampa"]}`; got[8] != want {
		t.Errorf("unexpected request %q, want %q", got[8], want)
	}
	if want := "POST " + check + "/pause {}"; got[9] != want {
		t.Errorf("unexpected request %q, want %q", got[9], want)
	}
}

// A ByLoniS with the feature off, one older than the module and a check that does not exist are three answers.
func TestSyntheticsTellsWhyThereIsNoAnswer(t *testing.T) {
	answers := map[string]string{
		"off":     `{"status":"error","error":{"code":"feature_disabled","message":"the feature enable_synthetics is not enabled for this organization"}}`,
		"old":     `{"status":"error","error":{"code":"route_not_found","message":"no route"}}`,
		"missing": `{"status":"error","error":{"code":"synthetic_check_not_found","message":"synthetic check x does not exist"}}`,
	}
	var answer string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		if answer == "page" {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = w.Write([]byte("<!doctype html><html></html>"))
			return
		}
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(answers[answer]))
	}))
	defer server.Close()
	client := NewClient(logpkg.New("error"), server.URL, "key", "BYLONIS-API-KEY", nil)
	ctx := context.Background()
	path := "/api/v1/synthetics/checks/" + syntheticCheck

	for _, call := range []func() error{
		func() error { _, err := client.GetSynthetics(ctx, path, nil); return err },
		func() error { _, err := client.PostSynthetics(ctx, path+"/pause", nil); return err },
	} {
		answer = "off"
		err := call()
		if !errors.As(err, new(ErrSyntheticsDisabled)) {
			t.Fatalf("feature off: %v", err)
		}
		if !strings.Contains(err.Error(), "Synthetic Monitoring is not enabled") {
			t.Errorf("unclear message: %v", err)
		}
		for _, old := range []string{"old", "page"} {
			answer = old
			if err := call(); !errors.As(err, new(ErrNotInThisVersion)) {
				t.Errorf("%s: %v", old, err)
			}
		}
		answer = "missing"
		err = call()
		if err == nil || errors.As(err, new(ErrSyntheticsDisabled)) || errors.As(err, new(ErrNotInThisVersion)) || !strings.Contains(err.Error(), "synthetic_check_not_found") {
			t.Errorf("a check that does not exist: %v", err)
		}
	}
}
