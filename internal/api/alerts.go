package api

import (
	"context"
	"errors"
	"fmt"
	"time"

	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/perfectscale/poc-cli/internal/publicapi"
)

// AlertFilters is the subset of the public AlertFilterSet the CLI exposes. Empty
// fields are not sent, which the server treats as "no filter on that field".
type AlertFilters struct {
	ClusterUIDs   []string
	Namespaces    []string
	WorkloadNames []string
	WorkloadTypes []string
	Statuses      []string
	Severities    []string
	AlertTypes    []string
	Indicators    []string
	// Acknowledged: true = only acknowledged alerts, false = only unacknowledged, nil = no filter.
	Acknowledged *bool
}

func (f AlertFilters) isZero() bool {
	return len(f.ClusterUIDs) == 0 && len(f.Namespaces) == 0 && len(f.WorkloadNames) == 0 &&
		len(f.WorkloadTypes) == 0 && len(f.Statuses) == 0 && len(f.Severities) == 0 &&
		len(f.AlertTypes) == 0 && len(f.Indicators) == 0 && f.Acknowledged == nil
}

func (f AlertFilters) toPublic() *publicapi.AlertFilterSet {
	if f.isZero() {
		return nil
	}
	return &publicapi.AlertFilterSet{
		ClusterUid:         f.ClusterUIDs,
		Namespace:          f.Namespaces,
		WorkloadName:       f.WorkloadNames,
		WorkloadType:       f.WorkloadTypes,
		Status:             f.Statuses,
		AlertSeverityLevel: f.Severities,
		AlertType:          f.AlertTypes,
		Indicator:          f.Indicators,
		Acknowledged:       f.Acknowledged,
	}
}

// ListAlertsInput captures every input the public ListAlerts endpoint accepts.
// All fields are optional; the server defaults to created_at desc, page size 100.
type ListAlertsInput struct {
	Filters   AlertFilters
	Excluded  AlertFilters
	SortBy    string
	SortDesc  *bool
	PageSize  int
	PageToken string
}

// AlertPagination is the CLI-side mirror of publicapi.AlertsPagination.
type AlertPagination struct {
	Next     string `json:"next,omitempty"`
	Prev     string `json:"prev,omitempty"`
	PageSize int    `json:"page_size"`
	Total    int64  `json:"total"`
}

// AlertRoutedChannel is a notification channel an alert was routed to.
type AlertRoutedChannel struct {
	ChannelName string    `json:"channel_name"`
	Status      string    `json:"status"`
	SentAt      time.Time `json:"sent_at"`
}

// Alert is the CLI-friendly mapping of a single alert.
type Alert struct {
	ID                   string               `json:"id"`
	AlertType            string               `json:"alert_type"`
	Status               string               `json:"status"`
	Severity             string               `json:"severity"`
	Indicator            string               `json:"indicator,omitempty"`
	ClusterUID           string               `json:"cluster_uid"`
	Namespace            string               `json:"namespace"`
	WorkloadID           string               `json:"workload_id,omitempty"`
	WorkloadName         string               `json:"workload_name"`
	WorkloadType         string               `json:"workload_type"`
	ContainerID          string               `json:"container_id,omitempty"`
	AlertConfigID        string               `json:"alert_config_id"`
	Acknowledged         bool                 `json:"acknowledged"`
	AcknowledgedBy       string               `json:"acknowledged_by,omitempty"`
	AcknowledgedAt       *time.Time           `json:"acknowledged_at,omitempty"`
	NotifyStatus         string               `json:"notify_status"`
	RoutedChannels       []AlertRoutedChannel `json:"routed_channels"`
	AutomationStatus     string               `json:"automation_status,omitempty"`
	AutomationStatusInfo string               `json:"automation_status_info,omitempty"`
	Metadata             map[string]any       `json:"metadata,omitempty"`
	LastSeen             time.Time            `json:"last_seen"`
	CreatedAt            time.Time            `json:"created_at"`
	UpdatedAt            time.Time            `json:"updated_at"`
}

// AlertPage is a single page of alerts plus pagination metadata.
type AlertPage struct {
	Alerts     []Alert         `json:"alerts"`
	Pagination AlertPagination `json:"pagination"`
}

// ListAlerts fetches a single page of alerts. Use Pagination.Next as input.PageToken
// to move forward; ListAllAlerts is the auto-paginating wrapper.
func (c *Client) ListAlerts(ctx context.Context, publicAPIBaseURL string, token string, input ListAlertsInput) (AlertPage, error) {
	client, err := c.newPublicClient(publicAPIBaseURL, token)
	if err != nil {
		return AlertPage{}, err
	}

	body := publicapi.ListAlertsJSONRequestBody{
		Filters:         input.Filters.toPublic(),
		ExcludedFilters: input.Excluded.toPublic(),
	}
	if input.PageSize > 0 {
		ps := input.PageSize
		body.PageSize = &ps
	}
	if input.PageToken != "" {
		pt := input.PageToken
		body.PageToken = &pt
	}
	if input.SortBy != "" || input.SortDesc != nil {
		sort := publicapi.AlertSort{}
		if input.SortBy != "" {
			by := publicapi.AlertSortBy(input.SortBy)
			sort.By = &by
		}
		if input.SortDesc != nil {
			dir := publicapi.AlertSortDirectionAsc
			if *input.SortDesc {
				dir = publicapi.AlertSortDirectionDesc
			}
			sort.Direction = &dir
		}
		body.Sort = &sort
	}

	res, err := client.ListAlertsWithResponse(ctx, body)
	if err != nil {
		return AlertPage{}, fmt.Errorf("list alerts: %w", err)
	}
	if res.JSON200 == nil {
		return AlertPage{}, unexpectedPublicAPIResponse("list alerts", res.StatusCode(), res.Body, res.HTTPResponse)
	}

	alerts := make([]Alert, 0, len(res.JSON200.Data))
	for _, item := range res.JSON200.Data {
		alerts = append(alerts, toAlert(item))
	}

	return AlertPage{
		Alerts:     alerts,
		Pagination: toAlertPagination(res.JSON200.Meta.Pagination),
	}, nil
}

// ErrAlertsPageCap is wrapped by the error ListAllAlerts returns when the page cap stops the walk before the last
// page. The alerts collected up to that point are returned alongside it, so callers can still use them.
var ErrAlertsPageCap = errors.New("alerts page cap reached")

// ListAllAlerts walks `next` cursors until the server reports no further page. pageCap
// bounds the number of pages fetched (<=0 uses the default of 50); when it is hit the
// alerts collected so far are returned together with an error wrapping ErrAlertsPageCap.
func (c *Client) ListAllAlerts(ctx context.Context, publicAPIBaseURL string, token string, input ListAlertsInput, pageCap int) ([]Alert, AlertPagination, error) {
	if pageCap <= 0 {
		pageCap = 50
	}

	var (
		all  []Alert
		last AlertPagination
	)
	for page := 0; page < pageCap; page++ {
		current, err := c.ListAlerts(ctx, publicAPIBaseURL, token, input)
		if err != nil {
			return nil, last, err
		}

		all = append(all, current.Alerts...)
		last = current.Pagination
		if last.Next == "" {
			return all, last, nil
		}
		input.PageToken = last.Next
	}

	return all, last, fmt.Errorf("%w: %d pages fetched; narrow the filters or pass --page-cap to lift the limit", ErrAlertsPageCap, pageCap)
}

// AlertsSummary holds active alert counts by alert type.
type AlertsSummary struct {
	Resilience int `json:"resilience"`
	Cost       int `json:"cost"`
	Waste      int `json:"waste"`
}

// Total is the sum of the active alerts across all types.
func (s AlertsSummary) Total() int { return s.Resilience + s.Cost + s.Waste }

// GetAlertsSummary fetches the active alert counts by alert type.
func (c *Client) GetAlertsSummary(ctx context.Context, publicAPIBaseURL string, token string) (AlertsSummary, error) {
	client, err := c.newPublicClient(publicAPIBaseURL, token)
	if err != nil {
		return AlertsSummary{}, err
	}

	res, err := client.GetAlertsSummaryWithResponse(ctx)
	if err != nil {
		return AlertsSummary{}, fmt.Errorf("get alerts summary: %w", err)
	}
	if res.JSON200 == nil {
		return AlertsSummary{}, unexpectedPublicAPIResponse("get alerts summary", res.StatusCode(), res.Body, res.HTTPResponse)
	}

	active := res.JSON200.Data.Active
	return AlertsSummary{Resilience: active.Resilience, Cost: active.Cost, Waste: active.Waste}, nil
}

// AlertFacets lists, per filterable field, the distinct values available for the current selection.
type AlertFacets struct {
	Status                     []string `json:"status"`
	AlertSeverityLevel         []string `json:"alert_severity_level"`
	AlertType                  []string `json:"alert_type"`
	Indicator                  []string `json:"indicator"`
	ClusterUID                 []string `json:"cluster_uid"`
	Namespace                  []string `json:"namespace"`
	WorkloadName               []string `json:"workload_name"`
	WorkloadType               []string `json:"workload_type"`
	ContainerID                []string `json:"container_id"`
	AcknowledgedBy             []string `json:"acknowledged_by"`
	Name                       []string `json:"name"`
	Granularity                []string `json:"granularity"`
	Level                      []string `json:"level"`
	Label                      []string `json:"label"`
	WorkloadAutomationStatusV2 []string `json:"workload_automation_status_v2"`
	ChannelName                []string `json:"channel_name"`
}

// ListAlertFacets fetches the facet option lists narrowed by the selected and excluded filters.
func (c *Client) ListAlertFacets(ctx context.Context, publicAPIBaseURL string, token string, selected, excluded AlertFilters) (AlertFacets, error) {
	client, err := c.newPublicClient(publicAPIBaseURL, token)
	if err != nil {
		return AlertFacets{}, err
	}

	res, err := client.ListAlertFacetsWithResponse(ctx, publicapi.ListAlertFacetsJSONRequestBody{
		Selected: selected.toPublic(),
		Excluded: excluded.toPublic(),
	})
	if err != nil {
		return AlertFacets{}, fmt.Errorf("list alert facets: %w", err)
	}
	if res.JSON200 == nil {
		return AlertFacets{}, unexpectedPublicAPIResponse("list alert facets", res.StatusCode(), res.Body, res.HTTPResponse)
	}

	f := res.JSON200.Data
	return AlertFacets{
		Status:                     f.Status,
		AlertSeverityLevel:         f.AlertSeverityLevel,
		AlertType:                  f.AlertType,
		Indicator:                  f.Indicator,
		ClusterUID:                 f.ClusterUid,
		Namespace:                  f.Namespace,
		WorkloadName:               f.WorkloadName,
		WorkloadType:               f.WorkloadType,
		ContainerID:                f.ContainerId,
		AcknowledgedBy:             f.AcknowledgedBy,
		Name:                       f.Name,
		Granularity:                f.Granularity,
		Level:                      f.Level,
		Label:                      f.Label,
		WorkloadAutomationStatusV2: f.WorkloadAutomationStatusV2,
		ChannelName:                f.ChannelName,
	}, nil
}

// AlertRuleSummary is one row of the alert rules list.
type AlertRuleSummary struct {
	ID                  string    `json:"id"`
	Name                string    `json:"name"`
	Level               string    `json:"level"`
	Scope               string    `json:"scope"`
	Granularity         string    `json:"granularity"`
	ThresholdAmount     *int      `json:"threshold_amount,omitempty"`
	ThresholdPercentage *int      `json:"threshold_percentage,omitempty"`
	CreatedAt           time.Time `json:"created_at"`
	CreatedBy           string    `json:"created_by"`
}

// ListAlertRules fetches every alert rule of the tenant.
func (c *Client) ListAlertRules(ctx context.Context, publicAPIBaseURL string, token string) ([]AlertRuleSummary, error) {
	client, err := c.newPublicClient(publicAPIBaseURL, token)
	if err != nil {
		return nil, err
	}

	res, err := client.GetAllAlertRulesForTenantWithResponse(ctx)
	if err != nil {
		return nil, fmt.Errorf("list alert rules: %w", err)
	}
	if res.JSON200 == nil {
		return nil, unexpectedPublicAPIResponse("list alert rules", res.StatusCode(), res.Body, res.HTTPResponse)
	}

	rules := make([]AlertRuleSummary, 0, len(res.JSON200.Data))
	for _, item := range res.JSON200.Data {
		rules = append(rules, AlertRuleSummary{
			ID:                  item.Id.String(),
			Name:                item.Name,
			Level:               item.Level,
			Scope:               item.Scope,
			Granularity:         item.Granularity,
			ThresholdAmount:     item.ThresholdAmount,
			ThresholdPercentage: item.ThresholdPercentage,
			CreatedAt:           item.CreatedAt,
			CreatedBy:           item.CreatedBy,
		})
	}

	return rules, nil
}

// AlertRuleTarget is one target of an alert rule.
type AlertRuleTarget struct {
	ClusterUID    string              `json:"cluster_uid,omitempty"`
	Namespace     string              `json:"namespace,omitempty"`
	WorkloadName  string              `json:"workload_name,omitempty"`
	WorkloadType  string              `json:"workload_type,omitempty"`
	LabelsInclude map[string][]string `json:"labels_include,omitempty"`
	LabelsExclude map[string][]string `json:"labels_exclude,omitempty"`
}

// AlertRule is the full detail of one alert rule.
type AlertRule struct {
	ID                   string            `json:"id"`
	CorrelationID        string            `json:"correlation_id,omitempty"`
	Name                 string            `json:"name"`
	Level                string            `json:"level"`
	Scope                string            `json:"scope"`
	Active               bool              `json:"active"`
	Granularity          string            `json:"granularity"`
	PeriodStart          *time.Time        `json:"period_start,omitempty"`
	LastDayOfTheMonth    bool              `json:"last_day_of_the_month,omitempty"`
	ThresholdAmount      *int              `json:"threshold_amount,omitempty"`
	ThresholdPercentage  *uint16           `json:"threshold_percentage,omitempty"`
	Targets              []AlertRuleTarget `json:"targets,omitempty"`
	NotificationProfiles []string          `json:"notification_profiles,omitempty"`
	// NotificationProfilesWithID lists the same profiles as NotificationProfiles together with their ids.
	NotificationProfilesWithID []AlertRuleProfile `json:"notification_profiles_with_id,omitempty"`
	CreatedBy                  string             `json:"created_by,omitempty"`
}

// AlertRuleProfile is a notification profile a rule routes to.
type AlertRuleProfile struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// GetAlertRule fetches one alert rule by id.
func (c *Client) GetAlertRule(ctx context.Context, publicAPIBaseURL string, token string, id openapi_types.UUID) (AlertRule, error) {
	client, err := c.newPublicClient(publicAPIBaseURL, token)
	if err != nil {
		return AlertRule{}, err
	}

	res, err := client.GetAlertRuleWithResponse(ctx, id)
	if err != nil {
		return AlertRule{}, fmt.Errorf("get alert rule: %w", err)
	}
	if res.JSON200 == nil {
		return AlertRule{}, unexpectedPublicAPIResponse("get alert rule", res.StatusCode(), res.Body, res.HTTPResponse)
	}

	return toAlertRule(res.JSON200.Data), nil
}

func toAlertRule(item publicapi.AlertRule) AlertRule {
	rule := AlertRule{
		Name:              item.Name,
		Level:             string(item.Level),
		Scope:             string(item.Scope),
		Active:            item.IsActive == nil || *item.IsActive,
		Granularity:       string(item.Period.Granularity),
		PeriodStart:       item.Period.Start,
		LastDayOfTheMonth: item.Period.LastDayOfTheMonth != nil && *item.Period.LastDayOfTheMonth,
	}
	if item.Id != nil {
		rule.ID = item.Id.String()
	}
	rule.CorrelationID = derefString(item.CorrelationId)
	if item.CreatedBy != nil {
		rule.CreatedBy = *item.CreatedBy
	}
	if item.Threshold != nil {
		rule.ThresholdAmount = item.Threshold.Amount
		rule.ThresholdPercentage = item.Threshold.Percentage
	}
	if item.Targets != nil {
		for _, t := range *item.Targets {
			target := AlertRuleTarget{
				ClusterUID:   derefString(t.ClusterUid),
				Namespace:    derefString(t.Namespace),
				WorkloadName: derefString(t.WorkloadName),
				WorkloadType: derefString(t.WorkloadType),
			}
			if t.Labels != nil {
				target.LabelsInclude = t.Labels.Include
				target.LabelsExclude = t.Labels.Exclude
			}
			rule.Targets = append(rule.Targets, target)
		}
	}
	if item.Notifications != nil && item.Notifications.Profiles != nil {
		rule.NotificationProfiles = *item.Notifications.Profiles
	}
	if item.Notifications != nil && item.Notifications.ProfilesWithId != nil {
		for _, p := range *item.Notifications.ProfilesWithId {
			rule.NotificationProfilesWithID = append(rule.NotificationProfilesWithID, AlertRuleProfile{ID: p.Id.String(), Name: p.Name})
		}
	}

	return rule
}

func toAlertPagination(item publicapi.AlertsPagination) AlertPagination {
	return AlertPagination{
		Next:     derefString(item.Next),
		Prev:     derefString(item.Prev),
		PageSize: item.PageSize,
		Total:    item.Total,
	}
}

func toAlert(item publicapi.Alert) Alert {
	alert := Alert{
		ID:               item.Id.String(),
		AlertType:        string(item.AlertType),
		Status:           string(item.Status),
		Severity:         string(item.AlertSeverityLevel),
		Indicator:        derefString(item.Indicator),
		ClusterUID:       item.ClusterUid,
		Namespace:        item.Namespace,
		WorkloadID:       item.WorkloadId,
		WorkloadName:     item.WorkloadName,
		WorkloadType:     item.WorkloadType,
		ContainerID:      item.ContainerId,
		AlertConfigID:    item.AlertConfig.String(),
		NotifyStatus:     string(item.NotifyStatus),
		AutomationStatus: item.WorkloadAutomationStatusV2,
		Metadata:         item.Metadata,
		LastSeen:         item.LastSeen,
		CreatedAt:        item.CreatedAt,
		UpdatedAt:        item.UpdatedAt,
		RoutedChannels:   make([]AlertRoutedChannel, 0, len(item.RoutedChannels)),
	}
	if item.Acknowledge.UserName != "" || item.Acknowledge.UserId != "" {
		at := item.Acknowledge.UpdatedAt
		alert.Acknowledged = true
		alert.AcknowledgedBy = item.Acknowledge.UserName
		alert.AcknowledgedAt = &at
	}
	if item.WorkloadAutomationStatusTooltip != nil {
		alert.AutomationStatusInfo = item.WorkloadAutomationStatusTooltip.Title
	}
	for _, ch := range item.RoutedChannels {
		alert.RoutedChannels = append(alert.RoutedChannels, AlertRoutedChannel{
			ChannelName: ch.ChannelName,
			Status:      string(ch.Status),
			SentAt:      ch.SentAt,
		})
	}

	return alert
}

func derefString(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}
