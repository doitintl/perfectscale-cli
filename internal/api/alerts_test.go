package api

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"
)

const alertJSON = `{"id":"11111111-1111-1111-1111-111111111111","tenant_id":"t","cluster_uid":"cluster-1","workload_id":"w","workload_name":"api","workload_type":"Deployment","container_id":"c","namespace":"backend","status":"active","alert_type":"resilience","acknowledge":%s,"indicator":"oom","alert_config":"22222222-2222-2222-2222-222222222222","metadata":{"k":"v"},"last_seen":"2026-04-02T00:00:00Z","created_at":"2026-04-01T00:00:00Z","updated_at":"2026-04-02T00:00:00Z","notify_status":"success","routed_channels":[{"id":"33333333-3333-3333-3333-333333333333","sent_at":"2026-04-02T00:00:00Z","channel_name":"slack","status":"success"}],"alert_severity_level":"high","workload_automation_status_v2":"Active","workload_automation_status_tooltip":{"title":"on","subtitle":"s"}}`

const (
	noAck   = `{"user_id":"","user_name":"","updated_at":"0001-01-01T00:00:00Z"}`
	someAck = `{"user_id":"u1","user_name":"Ann","updated_at":"2026-04-03T00:00:00Z"}`
)

func alertsServer(t *testing.T, handler func(body map[string]any) string) (*httptest.Server, *[]map[string]any) {
	t.Helper()
	var bodies []map[string]any
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/public/v1/alerts" {
			t.Fatalf("unexpected request %s %s", r.Method, r.URL.Path)
		}
		if got := r.Header.Get("Authorization"); got != "Bearer service-token" {
			t.Fatalf("authorization = %q", got)
		}
		raw, _ := io.ReadAll(r.Body)
		body := map[string]any{}
		if len(raw) > 0 {
			if err := json.Unmarshal(raw, &body); err != nil {
				t.Fatalf("decode body: %v", err)
			}
		}
		bodies = append(bodies, body)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(handler(body)))
	}))
	t.Cleanup(server.Close)
	return server, &bodies
}

func TestClientListAlertsSendsFiltersAndMaps(t *testing.T) {
	server, bodies := alertsServer(t, func(map[string]any) string {
		return `{"data":[` + strings.Replace(alertJSON, "%s", someAck, 1) + `,` + strings.Replace(alertJSON, "%s", noAck, 1) +
			`],"meta":{"pagination":{"next":"NEXT","prev":null,"page_size":2,"total":7}}}`
	})

	desc := true
	ack := false
	page, err := newTestClient().ListAlerts(context.Background(), server.URL+"/public/v1", "service-token", ListAlertsInput{
		Filters:   AlertFilters{ClusterUIDs: []string{"cluster-1"}, Statuses: []string{"active"}, Acknowledged: &ack},
		Excluded:  AlertFilters{Namespaces: []string{"kube-system"}},
		SortBy:    "last_seen",
		SortDesc:  &desc,
		PageSize:  2,
		PageToken: "TOKEN",
	})
	if err != nil {
		t.Fatalf("ListAlerts() error = %v", err)
	}

	body := (*bodies)[0]
	filters := body["filters"].(map[string]any)
	if got := filters["cluster_uid"].([]any); len(got) != 1 || got[0] != "cluster-1" {
		t.Fatalf("filters.cluster_uid = %v", got)
	}
	if filters["acknowledged"] != false {
		t.Fatalf("filters.acknowledged = %v, want false", filters["acknowledged"])
	}
	if got := body["excluded_filters"].(map[string]any)["namespace"].([]any); got[0] != "kube-system" {
		t.Fatalf("excluded_filters.namespace = %v", got)
	}
	if sort := body["sort"].(map[string]any); sort["by"] != "last_seen" || sort["direction"] != "desc" {
		t.Fatalf("sort = %v", sort)
	}
	if body["page_size"].(float64) != 2 || body["page_token"] != "TOKEN" {
		t.Fatalf("page_size/page_token = %v/%v", body["page_size"], body["page_token"])
	}

	if len(page.Alerts) != 2 || page.Pagination.Next != "NEXT" || page.Pagination.Prev != "" || page.Pagination.Total != 7 {
		t.Fatalf("page = %+v", page)
	}
	first, second := page.Alerts[0], page.Alerts[1]
	if first.ID != "11111111-1111-1111-1111-111111111111" || first.Severity != "high" || first.Indicator != "oom" ||
		first.WorkloadID != "w" || first.AlertConfigID != "22222222-2222-2222-2222-222222222222" || first.AutomationStatusInfo != "on" {
		t.Fatalf("mapping wrong: %+v", first)
	}
	if !first.Acknowledged || first.AcknowledgedBy != "Ann" || first.AcknowledgedAt == nil {
		t.Fatalf("acknowledged mapping wrong: %+v", first)
	}
	if second.Acknowledged || second.AcknowledgedAt != nil {
		t.Fatalf("empty acknowledge must map to not acknowledged: %+v", second)
	}
	if len(first.RoutedChannels) != 1 || first.RoutedChannels[0].ChannelName != "slack" {
		t.Fatalf("routed channels = %+v", first.RoutedChannels)
	}
}

func TestClientListAlertsOmitsEmptyOptions(t *testing.T) {
	server, bodies := alertsServer(t, func(map[string]any) string {
		return `{"data":[],"meta":{"pagination":{"next":null,"prev":null,"page_size":100,"total":0}}}`
	})

	if _, err := newTestClient().ListAlerts(context.Background(), server.URL+"/public/v1", "service-token", ListAlertsInput{}); err != nil {
		t.Fatalf("ListAlerts() error = %v", err)
	}
	if body := (*bodies)[0]; len(body) != 0 {
		t.Fatalf("body = %v, want empty", body)
	}
}

func TestClientListAllAlertsFollowsCursorsAndHonoursCap(t *testing.T) {
	handler := func(body map[string]any) string {
		next := `null`
		if body["page_token"] == nil {
			next = `"P2"`
		}
		return `{"data":[` + strings.Replace(alertJSON, "%s", noAck, 1) + `],"meta":{"pagination":{"next":` + next + `,"prev":null,"page_size":1,"total":2}}}`
	}

	t.Run("follows_cursor_to_the_last_page", func(t *testing.T) {
		server, bodies := alertsServer(t, handler)
		alerts, pagination, err := newTestClient().ListAllAlerts(context.Background(), server.URL+"/public/v1", "service-token", ListAlertsInput{}, 0)
		if err != nil {
			t.Fatalf("ListAllAlerts() error = %v", err)
		}
		if len(alerts) != 2 || pagination.Next != "" {
			t.Fatalf("alerts=%d pagination=%+v, want 2 alerts and no next", len(alerts), pagination)
		}
		if (*bodies)[1]["page_token"] != "P2" {
			t.Fatalf("second request page_token = %v, want P2", (*bodies)[1]["page_token"])
		}
	})

	t.Run("returns_the_fetched_alerts_with_a_page_cap_error", func(t *testing.T) {
		server, _ := alertsServer(t, func(map[string]any) string {
			return `{"data":[` + strings.Replace(alertJSON, "%s", noAck, 1) + `],"meta":{"pagination":{"next":"MORE","prev":null,"page_size":1,"total":9}}}`
		})
		alerts, pagination, err := newTestClient().ListAllAlerts(context.Background(), server.URL+"/public/v1", "service-token", ListAlertsInput{}, 2)
		if !errors.Is(err, ErrAlertsPageCap) || !strings.Contains(err.Error(), "2 pages") {
			t.Fatalf("error = %v, want ErrAlertsPageCap", err)
		}
		if len(alerts) != 2 || pagination.Next != "MORE" {
			t.Fatalf("alerts=%d pagination=%+v, want the 2 fetched alerts and the resume cursor", len(alerts), pagination)
		}
	})
}

func TestClientListAlertsReturnsHTTPStatusError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"message":"bad token"}`))
	}))
	defer server.Close()

	_, err := newTestClient().ListAlerts(context.Background(), server.URL+"/public/v1", "service-token", ListAlertsInput{})
	if err == nil || !strings.Contains(err.Error(), "401") {
		t.Fatalf("error = %v, want 401 status error", err)
	}
}

func TestClientAlertsSummaryFacetsAndRules(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/public/v1/alerts/summary":
			_, _ = w.Write([]byte(`{"data":{"active":{"resilience":3,"cost":2,"waste":1}}}`))
		case "/public/v1/alerts/facets":
			raw, _ := io.ReadAll(r.Body)
			if !strings.Contains(string(raw), `"selected":{"status":["active"]}`) {
				t.Fatalf("facets body = %s", raw)
			}
			_, _ = w.Write([]byte(`{"data":{"status":["active"],"alert_severity_level":[],"alert_type":[],"indicator":[],"name":[],"namespace":["a"],"workload_name":[],"workload_type":[],"container_id":[],"cluster_uid":[],"acknowledged_by":[],"granularity":[],"level":[],"label":[],"workload_automation_status_v2":[],"channel_name":["slack"]}}`))
		case "/public/v1/alerts/rules":
			_, _ = w.Write([]byte(`{"data":[{"id":"22222222-2222-2222-2222-222222222222","name":"r","level":"cluster","scope":"cost","granularity":"day","threshold_amount":5,"created_at":"2026-04-01T00:00:00Z","created_by":"ann"}]}`))
		case "/public/v1/alerts/rules/22222222-2222-2222-2222-222222222222":
			_, _ = w.Write([]byte(`{"data":{"id":"22222222-2222-2222-2222-222222222222","correlation_id":"corr-1","name":"r","level":"cluster","scope":"cost","is_active":false,"period":{"granularity":"day"},"threshold":{"percentage":10},"targets":[{"cluster_uid":"c","labels":{"include":{"a":["b"]},"exclude":{}}}],"notifications":{"profiles":["slack"],"profiles_with_id":[{"id":"44444444-4444-4444-4444-444444444444","name":"slack"}]}}}`))
		default:
			t.Fatalf("unexpected path %s", r.URL.Path)
		}
	}))
	defer server.Close()

	ctx, url, client := context.Background(), server.URL+"/public/v1", newTestClient()

	summary, err := client.GetAlertsSummary(ctx, url, "service-token")
	if err != nil || summary != (AlertsSummary{Resilience: 3, Cost: 2, Waste: 1}) || summary.Total() != 6 {
		t.Fatalf("summary = %+v, err = %v", summary, err)
	}

	facets, err := client.ListAlertFacets(ctx, url, "service-token", AlertFilters{Statuses: []string{"active"}}, AlertFilters{})
	if err != nil || len(facets.Status) != 1 || facets.ChannelName[0] != "slack" || facets.Namespace[0] != "a" {
		t.Fatalf("facets = %+v, err = %v", facets, err)
	}

	rules, err := client.ListAlertRules(ctx, url, "service-token")
	if err != nil || len(rules) != 1 || rules[0].Name != "r" || rules[0].ThresholdAmount == nil || *rules[0].ThresholdAmount != 5 {
		t.Fatalf("rules = %+v, err = %v", rules, err)
	}

	id := mustUUID(t, "22222222-2222-2222-2222-222222222222")
	rule, err := client.GetAlertRule(ctx, url, "service-token", id)
	if err != nil {
		t.Fatalf("GetAlertRule() error = %v", err)
	}
	if rule.Active || rule.Granularity != "day" || rule.ThresholdPercentage == nil || *rule.ThresholdPercentage != 10 ||
		len(rule.Targets) != 1 || rule.Targets[0].LabelsInclude["a"][0] != "b" || rule.NotificationProfiles[0] != "slack" {
		t.Fatalf("rule = %+v", rule)
	}
	if rule.CorrelationID != "corr-1" || len(rule.NotificationProfilesWithID) != 1 ||
		rule.NotificationProfilesWithID[0] != (AlertRuleProfile{ID: "44444444-4444-4444-4444-444444444444", Name: "slack"}) {
		t.Fatalf("rule ids = %q %+v", rule.CorrelationID, rule.NotificationProfilesWithID)
	}
}

func mustUUID(t *testing.T, raw string) uuid.UUID {
	t.Helper()
	id, err := uuid.Parse(raw)
	if err != nil {
		t.Fatalf("parse uuid: %v", err)
	}
	return id
}
