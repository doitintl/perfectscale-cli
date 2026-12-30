package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"
)

const (
	hpaAuditEntry = `{"event_id":"ev-1","started_at":"2026-12-08T12:00:00Z","cluster_name":"prod-a","cluster_uid":"cluster-1","workload_id":"wl-1","workload_name":"api","workload_type":"Deployment","namespace":"backend","container":"app","scaler_kind":"HorizontalPodAutoscaler","scaler_name":"api-hpa","min_replicas_before":2,"min_replicas_after":3,"pod_cpu_trigger_before":null,"pod_cpu_trigger_after":70,"pod_memory_trigger_before":null,"pod_memory_trigger_after":null,"container_cpu_trigger_before":50,"container_cpu_trigger_after":60,"container_memory_trigger_before":80,"container_memory_trigger_after":75}`

	karpenterAuditEntry = `{"event_id":"ev-2","started_at":"2026-12-08T12:00:00Z","cluster_name":"prod-a","cluster_uid":"cluster-1","status":"failure","failed_reason":"conflict","node_group":{"kind":"NodePool","name":"default","uid":"np-1"},"rule":null,"changes":[{"path":"['spec']['limits']","operation":"replace","before":null,"after":{"cpu":9007199254740993}}],"realized_savings":[{"node":"node-1","instance_type":"m5.large","price_per_hour_usd":0.096,"removed_at":"2026-12-08T13:00:00Z"}]}`

	binpackingAuditEntry = `{"drain_id":"dr-1","started_at":"2026-12-08T12:00:00Z","cluster_name":"prod-a","cluster_uid":"cluster-1","status":"success","failed_reason":null,"is_dry_run":false,"price":0.096,"price_source":"cur","realized_savings":70.08,"idle_cost":0.05,"pods_count":12,"unevictable_pods_count":1,"node":{"name":"node-1","node_id":"i-1","instance_type":"m5.large","is_spot":true,"node_group":"default","created_at":"2026-12-01T00:00:00Z","capacity":{"cpu_millicores":2000,"memory_bytes":8589934592,"gpu_count":1,"gpu_memory_bytes":4},"allocatable":{"cpu_millicores":1900,"memory_bytes":8000000000,"gpu_count":1,"gpu_memory_bytes":3},"allocated":{"cpu_millicores":500,"memory_bytes":1000000000,"gpu_count":0.5,"gpu_memory_bytes":2}}}`
)

func auditLogServer(t *testing.T, path string, handler func(body map[string]any) string) string {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != path {
			t.Errorf("request = %s %s, want POST %s", r.Method, r.URL.Path, path)
		}
		if got := r.Header.Get("Authorization"); got != "Bearer service-token" {
			t.Errorf("authorization = %q, want Bearer service-token", got)
		}
		body := map[string]any{}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Errorf("decode body: %v", err)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(handler(body)))
	}))
	t.Cleanup(server.Close)
	return server.URL + "/public/v1"
}

func auditLogBody(entry string, next string) string {
	return `{"data":[` + entry + `],"meta":{"pagination":{"next":` + next + `,"prev":null,"page_size":1}}}`
}

// checkAuditLog sends every option and expects the CLI entry to carry the API entry unchanged, nulls included.
func checkAuditLog[T any](t *testing.T, path, entry string, wantFilters map[string]any, list func(*Client, context.Context, string, string, AuditLogsInput) (AuditLogPage[T], error)) {
	t.Helper()
	var got map[string]any
	baseURL := auditLogServer(t, path, func(body map[string]any) string {
		got = body
		return auditLogBody(entry, `"NEXT"`)
	})

	from := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	to := from.Add(24 * time.Hour)
	pageSize, pageToken := 1, "TOK"
	page, err := list(newTestClient(), context.Background(), baseURL, "service-token", AuditLogsInput{
		From: &from, To: &to, PageSize: &pageSize, PageToken: &pageToken,
		ClusterUIDs: []string{"cluster-1"}, Namespaces: []string{"backend"}, NodeGroups: []string{"default"},
	})
	if err != nil {
		t.Fatalf("list error = %v", err)
	}

	wantBody := map[string]any{
		"from": "2026-12-01T00:00:00Z", "to": "2026-12-02T00:00:00Z", "page_size": float64(1), "page_token": "TOK",
		"cluster_uids": []any{"cluster-1"},
	}
	for key, value := range wantFilters {
		wantBody[key] = value
	}
	if !reflect.DeepEqual(got, wantBody) {
		t.Fatalf("request body = %v, want %v", got, wantBody)
	}
	if len(page.Entries) != 1 || page.Pagination.Next == nil || *page.Pagination.Next != "NEXT" || page.Pagination.PageSize != 1 {
		t.Fatalf("page = %+v", page)
	}

	raw, err := json.Marshal(page.Entries[0])
	if err != nil {
		t.Fatalf("marshal entry: %v", err)
	}
	if gotEntry, wantEntry := decodeNumbers(t, string(raw)), decodeNumbers(t, entry); !reflect.DeepEqual(gotEntry, wantEntry) {
		t.Fatalf("entry = %v\nwant    %v", gotEntry, wantEntry)
	}
}

func decodeNumbers(t *testing.T, raw string) any {
	t.Helper()
	dec := json.NewDecoder(strings.NewReader(raw))
	dec.UseNumber()
	var value any
	if err := dec.Decode(&value); err != nil {
		t.Fatalf("decode %s: %v", raw, err)
	}
	return value
}

func TestClientListAuditLogsSendsFiltersAndMapsEveryField(t *testing.T) {
	t.Run("hpa", func(t *testing.T) {
		checkAuditLog(t, "/public/v1/automation/hpa_audit_logs", hpaAuditEntry,
			map[string]any{"namespaces": []any{"backend"}}, (*Client).ListHPAAuditLogs)
	})
	t.Run("karpenter", func(t *testing.T) {
		checkAuditLog(t, "/public/v1/automation/karpenter_audit_logs", karpenterAuditEntry,
			map[string]any{"node_groups": []any{"default"}}, (*Client).ListKarpenterAuditLogs)
	})
	t.Run("binpacking", func(t *testing.T) {
		checkAuditLog(t, "/public/v1/automation/binpacking_audit_logs", binpackingAuditEntry,
			map[string]any{"node_groups": []any{"default"}}, (*Client).ListBinpackingAuditLogs)
	})
}

func TestListAllAuditLogsFollowsCursorsAndHonoursCap(t *testing.T) {
	var tokens []any
	baseURL := auditLogServer(t, "/public/v1/automation/hpa_audit_logs", func(body map[string]any) string {
		tokens = append(tokens, body["page_token"])
		if body["page_token"] == "CURSOR_2" {
			return auditLogBody(hpaAuditEntry, "null")
		}
		return auditLogBody(hpaAuditEntry, `"CURSOR_2"`)
	})
	list := func(input AuditLogsInput) (AuditLogPage[HPAAuditLogEntry], error) {
		return newTestClient().ListHPAAuditLogs(context.Background(), baseURL, "service-token", input)
	}

	start := "START"
	page, err := ListAllAuditLogs(AuditLogsInput{PageToken: &start}, 0, list)
	if err != nil {
		t.Fatalf("ListAllAuditLogs() error = %v", err)
	}
	if len(page.Entries) != 2 || page.Pagination.Next != nil || !reflect.DeepEqual(tokens, []any{"START", "CURSOR_2"}) {
		t.Fatalf("entries = %d, next = %v, tokens = %v", len(page.Entries), page.Pagination.Next, tokens)
	}

	page, err = ListAllAuditLogs(AuditLogsInput{}, 1, list)
	if !errors.Is(err, ErrPageCap) {
		t.Fatalf("error = %v, want ErrPageCap", err)
	}
	if len(page.Entries) != 1 {
		t.Fatalf("entries = %d, want the 1 fetched before the cap", len(page.Entries))
	}
}

func TestClientListAuditLogsReturnsHTTPStatusError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, `{"error":"bad page_token"}`, http.StatusBadRequest)
	}))
	t.Cleanup(server.Close)

	_, err := newTestClient().ListBinpackingAuditLogs(context.Background(), server.URL+"/public/v1", "service-token", AuditLogsInput{})
	if err == nil || !strings.Contains(err.Error(), "400") {
		t.Fatalf("error = %v, want 400 status error", err)
	}
}
