package cli

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/perfectscale/poc-cli/internal/api"
)

var cliAuditEntries = map[string]string{
	"hpa":        `{"event_id":"ev-1","started_at":"2026-12-08T12:00:00Z","cluster_name":"prod-a","cluster_uid":"cluster-1","workload_id":"wl-1","workload_name":"api","workload_type":"Deployment","namespace":"backend","container":"","scaler_kind":"ScaledObject","scaler_name":"api-so","min_replicas_before":2,"min_replicas_after":3,"pod_cpu_trigger_before":null,"pod_cpu_trigger_after":70,"pod_memory_trigger_before":null,"pod_memory_trigger_after":null,"container_cpu_trigger_before":null,"container_cpu_trigger_after":null,"container_memory_trigger_before":null,"container_memory_trigger_after":null}`,
	"karpenter":  `{"event_id":"ev-2","started_at":"2026-12-08T12:00:00Z","cluster_name":"prod-a","cluster_uid":"cluster-1","status":"failure","failed_reason":"admission webhook\n\tdenied","node_group":{"kind":"NodePool","name":"default","uid":"np-1"},"rule":"consolidation","changes":[{"path":"['spec']","operation":"add","before":null,"after":1}],"realized_savings":[]}`,
	"binpacking": `{"drain_id":"dr-1","started_at":"2026-12-08T12:00:00Z","cluster_name":"prod-a","cluster_uid":"cluster-1","status":"success","failed_reason":null,"is_dry_run":false,"price":0.096,"price_source":"list","realized_savings":70.084,"idle_cost":null,"pods_count":12,"unevictable_pods_count":0,"node":{"name":"node-1","node_id":"i-1","instance_type":"m5.large","is_spot":false,"node_group":"","created_at":null,"capacity":{"cpu_millicores":1,"memory_bytes":1,"gpu_count":0,"gpu_memory_bytes":0},"allocatable":{"cpu_millicores":1,"memory_bytes":1,"gpu_count":0,"gpu_memory_bytes":0},"allocated":{"cpu_millicores":1,"memory_bytes":1,"gpu_count":0,"gpu_memory_bytes":0}}}`,
}

// auditAPIServer serves the cluster list and one entry per audit endpoint, always announcing a next page.
func auditAPIServer(t *testing.T, onRequest func(body map[string]any)) *httptest.Server {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/public/v1/clusters" {
			_, _ = w.Write([]byte(clustersListBody))
			return
		}
		name := strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, "/public/v1/automation/"), "_audit_logs")
		entry, ok := cliAuditEntries[name]
		if !ok {
			t.Errorf("unexpected path %s", r.URL.Path)
		}
		body := map[string]any{}
		_ = json.NewDecoder(r.Body).Decode(&body)
		if onRequest != nil {
			onRequest(body)
		}
		_, _ = w.Write([]byte(`{"data":[` + entry + `],"meta":{"pagination":{"next":"NEXT","prev":null,"page_size":1}}}`))
	}))
	t.Cleanup(server.Close)
	return server
}

func TestAutomationAuditCommandsWireFlagsAndJSON(t *testing.T) {
	tests := []struct {
		name            string
		scopeFlag       string
		scopeKey        string
		defaultPageSize float64
	}{
		{"hpa", "-n", "namespaces", 1000},
		{"karpenter", "-g", "node_groups", 100},
		{"binpacking", "-g", "node_groups", 1000},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var got map[string]any
			server := auditAPIServer(t, func(body map[string]any) { got = body })

			out, err := runNodegroupsCLI(t, server.URL, "automation", tt.name+"-audit-logs",
				"-c", "prod-a", tt.scopeFlag, "one", tt.scopeFlag, "two",
				"--from", "2026-12-01T02:00:00+02:00", "--to", "2026-12-02T00:00:00Z", "--page-token", "TOK", "-o", "json")
			if err != nil {
				t.Fatalf("error = %v; output=%s", err, out)
			}

			want := map[string]any{
				"cluster_uids": []any{"cluster-1"}, tt.scopeKey: []any{"one", "two"},
				"from": "2026-12-01T00:00:00Z", "to": "2026-12-02T00:00:00Z",
				"page_size": tt.defaultPageSize, "page_token": "TOK",
			}
			if !reflect.DeepEqual(got, want) {
				t.Fatalf("request body = %v, want %v", got, want)
			}

			var parsed struct {
				Entries    []map[string]any `json:"entries"`
				Pagination map[string]any   `json:"pagination"`
			}
			if err := json.Unmarshal([]byte(out), &parsed); err != nil {
				t.Fatalf("output is not json: %v\n%s", err, out)
			}
			if len(parsed.Entries) != 1 || parsed.Entries[0]["cluster_uid"] != "cluster-1" || parsed.Pagination["next"] != "NEXT" {
				t.Fatalf("parsed = %+v", parsed)
			}
		})
	}
}

func TestAutomationAuditCommandsTable(t *testing.T) {
	server := auditAPIServer(t, nil)

	for name, want := range map[string][]string{
		"hpa":        {"ScaledObject/api-so", "2→3", "-→70"},
		"karpenter":  {"default", "failure", "consolidation", "admission webhook denied"},
		"binpacking": {"node-1", "m5.large", "success", "false", "0.0960", "70.08"},
	} {
		t.Run(name, func(t *testing.T) {
			out, err := runNodegroupsCLI(t, server.URL, "automation", name+"-audit-logs")
			if err != nil {
				t.Fatalf("error = %v; output=%s", err, out)
			}
			for _, cell := range append(want, "prod-a", "1 entries shown", "--page-token NEXT") {
				assertContains(t, out, cell)
			}
		})
	}
}

func TestAutomationAuditAllPrintsFetchedEntriesWhenPageCapIsHit(t *testing.T) {
	server := auditAPIServer(t, nil)

	out, err := runNodegroupsCLI(t, server.URL, "automation", "karpenter-audit-logs", "--all", "--page-cap", "2", "-o", "jsonl")
	if !errors.Is(err, api.ErrPageCap) {
		t.Fatalf("error = %v, want the page cap error after the output", err)
	}
	if lines := strings.Split(strings.TrimSpace(out), "\n"); len(lines) != 2 || !strings.Contains(lines[0], `"event_id":"ev-2"`) {
		t.Fatalf("output = %q, want the 2 entries fetched before the cap", out)
	}
}

func TestAutomationAuditCommandsRejectInvalidInput(t *testing.T) {
	tests := []struct {
		name string
		args []string
		want string
	}{
		{"hpa_page_size", []string{"hpa-audit-logs", "--page-size", "5001"}, "--page-size must be between 1 and 5000"},
		{"karpenter_page_size", []string{"karpenter-audit-logs", "--page-size", "101"}, "--page-size must be between 1 and 100"},
		{"binpacking_page_size", []string{"binpacking-audit-logs", "--page-size", "1001"}, "--page-size must be between 1 and 1000"},
		{"zero_page_size", []string{"hpa-audit-logs", "--page-size", "0"}, "--page-size must be between 1 and 5000"},
		{"blank_namespace", []string{"hpa-audit-logs", "-n", ""}, "--namespace must not be empty"},
		{"blank_among_namespaces", []string{"hpa-audit-logs", "-n", "payments", "-n", " "}, "--namespace must not be empty"},
		{"karpenter_blank_node_group", []string{"karpenter-audit-logs", "-g", ""}, "--node-group must not be empty"},
		{"binpacking_blank_node_group", []string{"binpacking-audit-logs", "-g", ""}, "--node-group must not be empty"},
		{"bad_from", []string{"hpa-audit-logs", "--from", "yesterday"}, "--from must be RFC3339"},
		{"bad_to", []string{"hpa-audit-logs", "--to", "today"}, "--to must be RFC3339"},
		{"bad_since", []string{"hpa-audit-logs", "--since", "soon"}, "--since"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := runNodegroupsCLI(t, "https://example.invalid", append([]string{"automation"}, tt.args...)...)
			if err == nil {
				t.Fatal("error = nil, want usage error")
			}
			assertContains(t, err.Error(), tt.want)
		})
	}
}
