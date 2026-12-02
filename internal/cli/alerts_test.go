package cli

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/perfectscale/poc-cli/internal/api"
)

const cliAlertBody = `{"data":[{"id":"11111111-1111-1111-1111-111111111111","tenant_id":"t","cluster_uid":"cluster-1","workload_id":"w","workload_name":"api","workload_type":"Deployment","container_id":"c","namespace":"backend","status":"active","alert_type":"resilience","acknowledge":{"user_id":"","user_name":"","updated_at":"0001-01-01T00:00:00Z"},"indicator":"oom","alert_config":"22222222-2222-2222-2222-222222222222","metadata":{},"last_seen":"2026-04-02T00:00:00Z","created_at":"2026-04-01T00:00:00Z","updated_at":"2026-04-02T00:00:00Z","notify_status":"success","routed_channels":[],"alert_severity_level":"high","workload_automation_status_v2":"Active"}],"meta":{"pagination":{"next":"NEXT","prev":null,"page_size":100,"total":5}}}`

func alertsAPIServer(t *testing.T, onAlerts func(body map[string]any)) *httptest.Server {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/public/v1/clusters":
			_, _ = w.Write([]byte(clustersListBody))
		case "/public/v1/alerts":
			raw, _ := io.ReadAll(r.Body)
			body := map[string]any{}
			if len(raw) > 0 {
				_ = json.Unmarshal(raw, &body)
			}
			if onAlerts != nil {
				onAlerts(body)
			}
			_, _ = w.Write([]byte(cliAlertBody))
		case "/public/v1/alerts/summary":
			_, _ = w.Write([]byte(`{"data":{"active":{"resilience":3,"cost":2,"waste":1}}}`))
		default:
			t.Fatalf("unexpected path %s", r.URL.Path)
		}
	}))
	t.Cleanup(server.Close)
	return server
}

func TestAlertsListAllPrintsFetchedAlertsWhenPageCapIsHit(t *testing.T) {
	server := alertsAPIServer(t, nil)

	out, err := runNodegroupsCLI(t, server.URL, "alerts", "list", "--all", "--page-cap", "2", "-o", "jsonl")
	if err == nil || !errors.Is(err, api.ErrAlertsPageCap) {
		t.Fatalf("error = %v, want the page cap error after the output", err)
	}
	if lines := strings.Split(strings.TrimSpace(out), "\n"); len(lines) != 2 || !strings.Contains(lines[0], "11111111-1111-1111-1111-111111111111") {
		t.Fatalf("output = %q, want the 2 alerts fetched before the cap", out)
	}
}

func TestAlertsListWiresFiltersSortAndPagination(t *testing.T) {
	var got map[string]any
	server := alertsAPIServer(t, func(body map[string]any) { got = body })

	out, err := runNodegroupsCLI(t, server.URL, "alerts", "list",
		"-c", "prod-a", "-n", "backend", "--status", "Active", "--severity", "high", "--unacknowledged",
		"--ex-alert-type", "cost", "-s", "last_seen", "-r", "asc", "--page-size", "10", "--page-token", "TOK", "-o", "json")
	if err != nil {
		t.Fatalf("alerts list error = %v; output=%s", err, out)
	}

	filters := got["filters"].(map[string]any)
	if uids := filters["cluster_uid"].([]any); len(uids) != 1 || uids[0] != "cluster-1" {
		t.Fatalf("cluster name must resolve to its UID, got %v", uids)
	}
	if filters["status"].([]any)[0] != "active" || filters["acknowledged"] != false || filters["namespace"].([]any)[0] != "backend" {
		t.Fatalf("filters = %v", filters)
	}
	if got["excluded_filters"].(map[string]any)["alert_type"].([]any)[0] != "cost" {
		t.Fatalf("excluded_filters = %v", got["excluded_filters"])
	}
	if sort := got["sort"].(map[string]any); sort["by"] != "last_seen" || sort["direction"] != "asc" {
		t.Fatalf("sort = %v", sort)
	}
	if got["page_size"].(float64) != 10 || got["page_token"] != "TOK" {
		t.Fatalf("page_size/page_token = %v/%v", got["page_size"], got["page_token"])
	}

	var parsed struct {
		Alerts     []map[string]any `json:"alerts"`
		Pagination map[string]any   `json:"pagination"`
	}
	if err := json.Unmarshal([]byte(out), &parsed); err != nil {
		t.Fatalf("output is not json: %v\n%s", err, out)
	}
	if len(parsed.Alerts) != 1 || parsed.Pagination["next"] != "NEXT" || parsed.Pagination["total"].(float64) != 5 {
		t.Fatalf("parsed = %+v", parsed)
	}
}

func TestAlertsListTableShowsClusterNameAndNextHint(t *testing.T) {
	server := alertsAPIServer(t, nil)

	out, err := runNodegroupsCLI(t, server.URL, "alerts", "list")
	if err != nil {
		t.Fatalf("alerts list error = %v; output=%s", err, out)
	}
	assertContains(t, out, "prod-a")
	assertContains(t, out, "1 of 5 alerts shown")
	assertContains(t, out, "--page-token NEXT")
}

func TestAlertsListJSONLEmitsOneAlertPerLine(t *testing.T) {
	server := alertsAPIServer(t, nil)

	out, err := runNodegroupsCLI(t, server.URL, "alerts", "list", "-o", "jsonl")
	if err != nil {
		t.Fatalf("alerts list error = %v; output=%s", err, out)
	}
	lines := strings.Split(strings.TrimSpace(out), "\n")
	if len(lines) != 1 || !strings.Contains(lines[0], `"cluster_uid":"cluster-1"`) {
		t.Fatalf("jsonl output = %q", out)
	}
}

func TestAlertsListRejectsInvalidInput(t *testing.T) {
	tests := []struct {
		name string
		args []string
		want string
	}{
		{"unknown_status", []string{"--status", "bogus"}, "--status must be one of"},
		{"unknown_severity", []string{"--severity", "urgent"}, "--severity must be one of"},
		{"unknown_alert_type", []string{"--ex-alert-type", "x"}, "--ex-alert-type must be one of"},
		{"unknown_sort", []string{"-s", "cost"}, "--sort must be one of"},
		{"bad_order", []string{"-s", "status", "-r", "up"}, "--order must be asc or desc"},
		{"order_without_sort", []string{"-r", "asc"}, "--order requires --sort"},
		{"page_size_too_big", []string{"--page-size", "5000"}, "--page-size must be between 1 and 1000"},
		{"ack_conflict", []string{"--acknowledged", "--unacknowledged"}, "cannot be used together"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := runNodegroupsCLI(t, "https://example.invalid", append([]string{"alerts", "list"}, tt.args...)...)
			if err == nil {
				t.Fatal("error = nil, want usage error")
			}
			assertContains(t, err.Error(), tt.want)
		})
	}
}

func TestAlertsSummaryJSON(t *testing.T) {
	server := alertsAPIServer(t, nil)

	out, err := runNodegroupsCLI(t, server.URL, "alerts", "summary", "-o", "json")
	if err != nil {
		t.Fatalf("alerts summary error = %v; output=%s", err, out)
	}
	var parsed map[string]int
	if err := json.Unmarshal([]byte(out), &parsed); err != nil {
		t.Fatalf("output is not json: %v\n%s", err, out)
	}
	if parsed["resilience"] != 3 || parsed["cost"] != 2 || parsed["waste"] != 1 || parsed["total"] != 6 {
		t.Fatalf("summary = %v", parsed)
	}
}

func TestAlertRulesShowRejectsNonUUID(t *testing.T) {
	_, err := runNodegroupsCLI(t, "https://example.invalid", "alerts", "rules", "show", "not-a-uuid")
	if err == nil {
		t.Fatal("error = nil, want usage error")
	}
	assertContains(t, err.Error(), "rule id must be a UUID")

	_, err = runNodegroupsCLI(t, "https://example.invalid", "alerts", "rules", "show")
	if err == nil {
		t.Fatal("error = nil, want usage error for missing id")
	}
	assertContains(t, err.Error(), "<rule-id>")
}
