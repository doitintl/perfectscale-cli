package cli

import (
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/perfectscale/poc-cli/internal/api"
	"github.com/perfectscale/poc-cli/internal/clierr"
	"github.com/perfectscale/poc-cli/internal/output"
	"github.com/perfectscale/poc-cli/internal/profile"
	ucli "github.com/urfave/cli/v2"
)

var (
	alertSortFields = []string{
		"alert_severity_level", "status", "indicator", "name", "namespace", "workload_name", "container_id",
		"cluster_uid", "cluster_name", "workload_type", "created_at", "last_seen", "acknowledged_by",
		"alert_type", "granularity", "level", "current_value", "threshold",
	}
	alertStatuses   = []string{"active", "inactive", "resolved"}
	alertSeverities = []string{"high", "medium", "low"}
	alertTypes      = []string{"resilience", "cost", "waste"}
)

// alertFilterFlags are shared by `alerts list` and `alerts facets`.
func alertFilterFlags() []ucli.Flag {
	return []ucli.Flag{
		&ucli.StringSliceFlag{Name: "cluster", Aliases: []string{"c"}, Usage: "Filter by cluster name or UID. Repeatable."},
		&ucli.StringSliceFlag{Name: "namespace", Aliases: []string{"n"}, Usage: "Filter by Kubernetes namespace. Repeatable."},
		&ucli.StringSliceFlag{Name: "workload", Aliases: []string{"m"}, Usage: "Filter by workload name. Repeatable."},
		&ucli.StringSliceFlag{Name: "type", Aliases: []string{"t"}, Usage: "Filter by workload type (e.g. Deployment). Repeatable."},
		&ucli.StringSliceFlag{Name: "status", Usage: "Filter by alert status: active, inactive, resolved. Repeatable."},
		&ucli.StringSliceFlag{Name: "severity", Usage: "Filter by severity: high, medium, low. Repeatable."},
		&ucli.StringSliceFlag{Name: "alert-type", Usage: "Filter by alert type: resilience, cost, waste. Repeatable."},
		&ucli.StringSliceFlag{Name: "indicator", Usage: "Filter by indicator. Repeatable."},
		&ucli.BoolFlag{Name: "acknowledged", Usage: "Only acknowledged alerts"},
		&ucli.BoolFlag{Name: "unacknowledged", Usage: "Only alerts that were not acknowledged"},
		&ucli.StringSliceFlag{Name: "ex-namespace", Usage: "Exclude a Kubernetes namespace. Repeatable."},
		&ucli.StringSliceFlag{Name: "ex-status", Usage: "Exclude an alert status. Repeatable."},
		&ucli.StringSliceFlag{Name: "ex-severity", Usage: "Exclude a severity. Repeatable."},
		&ucli.StringSliceFlag{Name: "ex-alert-type", Usage: "Exclude an alert type. Repeatable."},
	}
}

func alertsCommand() *ucli.Command {
	return &ucli.Command{
		Name:  "alerts",
		Usage: "Inspect Perfectscale alerts and alert rules",
		Subcommands: []*ucli.Command{
			{
				Name:  "list",
				Usage: "List alerts (cursor-paginated, newest first by default)",
				Description: withCommandName(`Examples:
  {{cmd}} alerts list
  {{cmd}} alerts list --status active --severity high
  {{cmd}} alerts list -c prod-a -n payments --alert-type resilience
  {{cmd}} alerts list --unacknowledged -s last_seen -r desc
  {{cmd}} alerts list --ex-namespace kube-system --page-size 500
  {{cmd}} alerts list --all -o jsonl
  {{cmd}} alerts list --page-token BASE64URLCURSOR

Lists alerts from the public API. Filtering, sorting and pagination are
server-side. Resilience alerts are limited to those last seen in the past 30
days; cost and waste alerts are not time-bounded.

Filters are repeatable and combine with AND across flags and OR within one flag.
--cluster accepts a name or a UID; names are resolved to UIDs locally.
--ex-* flags exclude values; a field cannot be both filtered and excluded.

Sorting:
  --sort (-s) is one of: ` + strings.Join(alertSortFields, ", ") + `.
  --order (-r) is asc or desc (default desc). Without --sort the server sorts by created_at.

Pagination:
  --page-size sets the server page size (1-1000, default 100).
  --page-token consumes the cursor printed by a previous page.
  --all follows cursors until the last page (capped by --page-cap).

Output schema:
  --output json: { "alerts": [ <alert>, ... ], "pagination": { "next": string, "prev": string, "page_size": int, "total": int } }
  --output jsonl: one <alert> per line (pagination is not emitted).
  Each <alert>:
    { "id", "alert_type", "status", "severity", "indicator", "cluster_uid", "namespace",
      "workload_id", "workload_name", "workload_type", "container_id", "alert_config_id",
      "acknowledged": bool, "acknowledged_by", "acknowledged_at", "notify_status",
      "routed_channels": [ { "channel_name", "status", "sent_at" } ],
      "automation_status", "metadata": object, "last_seen", "created_at", "updated_at" }`),
				Flags: append(alertFilterFlags(),
					&ucli.StringFlag{Name: "sort", Aliases: []string{"s"}, Usage: "Sort field (see description)"},
					&ucli.StringFlag{Name: "order", Aliases: []string{"r"}, Usage: "Sort direction: asc or desc (default desc)"},
					&ucli.IntFlag{Name: "page-size", Usage: "Server page size (1-1000)", Value: 100},
					&ucli.StringFlag{Name: "page-token", Usage: "Cursor token from a previous response's pagination.next"},
					&ucli.BoolFlag{Name: "all", Usage: "Auto-paginate forward until the last page"},
					&ucli.IntFlag{Name: "page-cap", Usage: "Safety cap on pages fetched when --all is used", Value: 50},
				),
				Action: runAlertsList,
			},
			{
				Name:  "summary",
				Usage: "Show active alert counts by alert type",
				Description: withCommandName(`Examples:
  {{cmd}} alerts summary
  {{cmd}} alerts summary -o json

Active alerts are resilience alerts seen within the past 3 days plus cost and waste
alerts whose active window has not expired.

Output schema (--output json): { "resilience": int, "cost": int, "waste": int, "total": int }`),
				Action: runAlertsSummary,
			},
			{
				Name:  "facets",
				Usage: "List the distinct values available for each alert filter",
				Description: withCommandName(`Examples:
  {{cmd}} alerts facets
  {{cmd}} alerts facets -c prod-a --status active -o json

Shows, for every filterable field, the values that exist under the current
selection (a field's own selection never narrows its own list). Accepts the same
filter flags as alerts list. cluster_uid values are UIDs.

Output schema (--output json): an object keyed by field name, each an array of strings.`),
				Flags:  alertFilterFlags(),
				Action: runAlertsFacets,
			},
			{
				Name:  "rules",
				Usage: "Inspect alert (budget) rules",
				Subcommands: []*ucli.Command{
					{
						Name:  "list",
						Usage: "List all alert rules of the tenant",
						Description: withCommandName(`Examples:
  {{cmd}} alerts rules list
  {{cmd}} alerts rules list -o jsonl

Output schema (--output json): [ { "id", "name", "level", "scope", "granularity",
  "threshold_amount", "threshold_percentage", "created_at", "created_by" }, ... ]`),
						Action: runAlertRulesList,
					},
					{
						Name:      "show",
						Usage:     "Show one alert rule",
						ArgsUsage: "<rule-id>",
						Description: withCommandName(`Examples:
  {{cmd}} alerts rules show 3f0c2d1e-8a4b-4c6e-9d57-0a1b2c3d4e5f

Shows targets, period, threshold and notification profiles (with their ids) of a rule. Use
alerts rules list to find rule ids (an alert's alert_config_id is its rule id).`),
						Action: runAlertRuleShow,
					},
				},
			},
		},
	}
}

func runAlertsList(c *ucli.Context) error {
	rt, data, token, err := alertsPrologue(c)
	if err != nil {
		return err
	}

	input, err := buildListAlertsInput(c)
	if err != nil {
		return err
	}

	clusters, err := alertClusters(c, rt, data, token)
	if err != nil {
		return err
	}
	if input.Filters.ClusterUIDs, err = resolveClusterFilter(clusters, c.StringSlice("cluster")); err != nil {
		return err
	}

	var (
		alerts     []api.Alert
		pagination api.AlertPagination
	)
	if c.Bool("all") {
		alerts, pagination, err = rt.API.ListAllAlerts(c.Context, data.PublicAPIURL, token, input, c.Int("page-cap"))
	} else {
		var page api.AlertPage
		page, err = rt.API.ListAlerts(c.Context, data.PublicAPIURL, token, input)
		alerts, pagination = page.Alerts, page.Pagination
	}
	// A hit page cap still yields everything fetched so far: render it first so scripts keep their data, then
	// fail so that the truncation is not silent.
	capped := errors.Is(err, api.ErrAlertsPageCap)
	if err != nil && !capped {
		return err
	}

	if renderErr := renderAlerts(rt, alerts, pagination, clusterNames(clusters)); renderErr != nil {
		return renderErr
	}

	return err
}

func runAlertsSummary(c *ucli.Context) error {
	rt, data, token, err := alertsPrologue(c)
	if err != nil {
		return err
	}

	summary, err := rt.API.GetAlertsSummary(c.Context, data.PublicAPIURL, token)
	if err != nil {
		return err
	}

	value := map[string]int{
		"resilience": summary.Resilience,
		"cost":       summary.Cost,
		"waste":      summary.Waste,
		"total":      summary.Total(),
	}
	return rt.RenderTableOrJSON(value, []string{"TYPE", "ACTIVE"}, [][]string{
		{"resilience", fmt.Sprint(summary.Resilience)},
		{"cost", fmt.Sprint(summary.Cost)},
		{"waste", fmt.Sprint(summary.Waste)},
		{"total", fmt.Sprint(summary.Total())},
	})
}

func runAlertsFacets(c *ucli.Context) error {
	rt, data, token, err := alertsPrologue(c)
	if err != nil {
		return err
	}

	selected, excluded, err := buildAlertFilters(c)
	if err != nil {
		return err
	}
	clusters, err := alertClusters(c, rt, data, token)
	if err != nil {
		return err
	}
	if selected.ClusterUIDs, err = resolveClusterFilter(clusters, c.StringSlice("cluster")); err != nil {
		return err
	}

	facets, err := rt.API.ListAlertFacets(c.Context, data.PublicAPIURL, token, selected, excluded)
	if err != nil {
		return err
	}

	rows := [][]string{}
	for _, f := range []struct {
		name   string
		values []string
	}{
		{"status", facets.Status},
		{"alert_severity_level", facets.AlertSeverityLevel},
		{"alert_type", facets.AlertType},
		{"indicator", facets.Indicator},
		{"cluster_uid", facets.ClusterUID},
		{"namespace", facets.Namespace},
		{"workload_name", facets.WorkloadName},
		{"workload_type", facets.WorkloadType},
		{"container_id", facets.ContainerID},
		{"acknowledged_by", facets.AcknowledgedBy},
		{"name", facets.Name},
		{"granularity", facets.Granularity},
		{"level", facets.Level},
		{"label", facets.Label},
		{"workload_automation_status_v2", facets.WorkloadAutomationStatusV2},
		{"channel_name", facets.ChannelName},
	} {
		rows = append(rows, []string{f.name, fmt.Sprint(len(f.values)), strings.Join(f.values, ", ")})
	}

	return rt.RenderTableOrJSON(facets, []string{"FIELD", "COUNT", "VALUES"}, rows)
}

func runAlertRulesList(c *ucli.Context) error {
	rt, data, token, err := alertsPrologue(c)
	if err != nil {
		return err
	}

	rules, err := rt.API.ListAlertRules(c.Context, data.PublicAPIURL, token)
	if err != nil {
		return err
	}

	if rt.Config.Output == "jsonl" {
		values := make([]any, 0, len(rules))
		for _, r := range rules {
			values = append(values, r)
		}
		return output.WriteJSONL(writerOrStdout(rt), values)
	}

	rows := make([][]string, 0, len(rules))
	for _, r := range rules {
		rows = append(rows, []string{
			r.ID, r.Name, r.Scope, r.Level, r.Granularity, ruleThreshold(r.ThresholdAmount, r.ThresholdPercentage),
			r.CreatedAt.UTC().Format(time.RFC3339), r.CreatedBy,
		})
	}
	return rt.RenderTableOrJSON(rules, []string{"ID", "NAME", "SCOPE", "LEVEL", "GRANULARITY", "THRESHOLD", "CREATED_AT", "CREATED_BY"}, rows)
}

func runAlertRuleShow(c *ucli.Context) error {
	if c.NArg() != 1 {
		return clierr.Usage("alerts rules show requires exactly one <rule-id> argument")
	}
	id, err := uuid.Parse(strings.TrimSpace(c.Args().First()))
	if err != nil {
		return clierr.Usage("rule id must be a UUID: %v", err)
	}

	rt, data, token, err := alertsPrologue(c)
	if err != nil {
		return err
	}

	rule, err := rt.API.GetAlertRule(c.Context, data.PublicAPIURL, token, id)
	if err != nil {
		return err
	}

	rows := [][]string{
		{"id", rule.ID},
		{"correlation_id", rule.CorrelationID},
		{"name", rule.Name},
		{"scope", rule.Scope},
		{"level", rule.Level},
		{"active", fmt.Sprint(rule.Active)},
		{"granularity", rule.Granularity},
		{"threshold", ruleThreshold(rule.ThresholdAmount, intPtr(rule.ThresholdPercentage))},
		{"targets", fmt.Sprint(len(rule.Targets))},
		{"notification_profiles", strings.Join(rule.NotificationProfiles, ", ")},
		{"notification_profile_ids", joinRuleProfileIDs(rule.NotificationProfilesWithID)},
		{"created_by", rule.CreatedBy},
	}
	return rt.RenderTableOrJSON(rule, []string{"FIELD", "VALUE"}, rows)
}

// joinRuleProfileIDs renders "name (id)" pairs for the rule detail table.
func joinRuleProfileIDs(profiles []api.AlertRuleProfile) string {
	parts := make([]string, 0, len(profiles))
	for _, p := range profiles {
		parts = append(parts, fmt.Sprintf("%s (%s)", p.Name, p.ID))
	}

	return strings.Join(parts, ", ")
}

// alertsPrologue loads the profile and a fresh service token, the preamble every alerts command shares.
func alertsPrologue(c *ucli.Context) (*Runtime, *profile.Data, string, error) {
	rt, err := NewRuntime(c)
	if err != nil {
		return nil, nil, "", err
	}
	data, err := rt.LoadProfile()
	if err != nil {
		return nil, nil, "", err
	}
	if err := requireServiceTokenAuth(data); err != nil {
		return nil, nil, "", err
	}
	token, err := rt.ResolveToken(c.Context, data)
	if err != nil {
		return nil, nil, "", err
	}
	return rt, data, token, nil
}

// alertClusters returns the tenant clusters when they are needed to resolve --cluster
// names or to show names in table output, and nil otherwise to spare a request.
func alertClusters(c *ucli.Context, rt *Runtime, data *profile.Data, token string) ([]api.Cluster, error) {
	needed := len(c.StringSlice("cluster")) > 0
	if !needed && c.Command.Name == "list" && rt.Config.Output == "table" {
		clusters, err := listClustersForProfile(c.Context, rt, data, token)
		if err != nil {
			return nil, nil // names are cosmetic; fall back to UIDs
		}
		return clusters, nil
	}
	if !needed {
		return nil, nil
	}
	return listClustersForProfile(c.Context, rt, data, token)
}

func resolveClusterFilter(clusters []api.Cluster, targets []string) ([]string, error) {
	if len(targets) == 0 {
		return nil, nil
	}
	return resolveClusterUIDs(clusters, targets)
}

func clusterNames(clusters []api.Cluster) map[string]string {
	names := make(map[string]string, len(clusters))
	for _, cl := range clusters {
		names[cl.UID] = cl.Name
	}
	return names
}

func buildAlertFilters(c *ucli.Context) (selected, excluded api.AlertFilters, err error) {
	if c.Bool("acknowledged") && c.Bool("unacknowledged") {
		return selected, excluded, clierr.Usage("--acknowledged and --unacknowledged cannot be used together")
	}

	selected = api.AlertFilters{
		Namespaces:    trimAll(c.StringSlice("namespace")),
		WorkloadNames: trimAll(c.StringSlice("workload")),
		WorkloadTypes: trimAll(c.StringSlice("type")),
		Statuses:      lowerAll(c.StringSlice("status")),
		Severities:    lowerAll(c.StringSlice("severity")),
		AlertTypes:    lowerAll(c.StringSlice("alert-type")),
		Indicators:    trimAll(c.StringSlice("indicator")),
	}
	excluded = api.AlertFilters{
		Namespaces: trimAll(c.StringSlice("ex-namespace")),
		Statuses:   lowerAll(c.StringSlice("ex-status")),
		Severities: lowerAll(c.StringSlice("ex-severity")),
		AlertTypes: lowerAll(c.StringSlice("ex-alert-type")),
	}
	if c.Bool("acknowledged") {
		v := true
		selected.Acknowledged = &v
	}
	if c.Bool("unacknowledged") {
		v := false
		selected.Acknowledged = &v
	}

	for flag, check := range map[string]struct {
		values  []string
		allowed []string
	}{
		"--status":        {selected.Statuses, alertStatuses},
		"--ex-status":     {excluded.Statuses, alertStatuses},
		"--severity":      {selected.Severities, alertSeverities},
		"--ex-severity":   {excluded.Severities, alertSeverities},
		"--alert-type":    {selected.AlertTypes, alertTypes},
		"--ex-alert-type": {excluded.AlertTypes, alertTypes},
	} {
		for _, v := range check.values {
			if !containsFold(check.allowed, v) {
				return selected, excluded, clierr.Usage("%s must be one of %s, got %q", flag, strings.Join(check.allowed, ", "), v)
			}
		}
	}

	return selected, excluded, nil
}

func buildListAlertsInput(c *ucli.Context) (api.ListAlertsInput, error) {
	selected, excluded, err := buildAlertFilters(c)
	if err != nil {
		return api.ListAlertsInput{}, err
	}

	input := api.ListAlertsInput{
		Filters:   selected,
		Excluded:  excluded,
		PageToken: strings.TrimSpace(c.String("page-token")),
	}

	if size := c.Int("page-size"); size != 100 || c.IsSet("page-size") {
		if size < 1 || size > 1000 {
			return input, clierr.Usage("--page-size must be between 1 and 1000")
		}
		input.PageSize = size
	}

	if sortBy := strings.ToLower(strings.TrimSpace(c.String("sort"))); sortBy != "" {
		if !containsFold(alertSortFields, sortBy) {
			return input, clierr.Usage("--sort must be one of %s", strings.Join(alertSortFields, ", "))
		}
		input.SortBy = sortBy
	}
	if order := strings.ToLower(strings.TrimSpace(c.String("order"))); order != "" {
		if order != "asc" && order != "desc" {
			return input, clierr.Usage("--order must be asc or desc")
		}
		if input.SortBy == "" {
			return input, clierr.Usage("--order requires --sort")
		}
		desc := order == "desc"
		input.SortDesc = &desc
	}

	return input, nil
}

func renderAlerts(rt *Runtime, alerts []api.Alert, pagination api.AlertPagination, names map[string]string) error {
	writer := writerOrStdout(rt)

	switch rt.Config.Output {
	case "json":
		return output.WriteJSON(writer, map[string]any{"alerts": alerts, "pagination": pagination}, false)
	case "jsonl":
		values := make([]any, 0, len(alerts))
		for _, a := range alerts {
			values = append(values, a)
		}
		return output.WriteJSONL(writer, values)
	default:
		headers := []string{"ID", "TYPE", "STATUS", "SEVERITY", "INDICATOR", "CLUSTER", "NAMESPACE", "WORKLOAD", "ACK", "LAST_SEEN"}
		rows := make([][]string, 0, len(alerts))
		for _, a := range alerts {
			cluster := a.ClusterUID
			if name := names[a.ClusterUID]; name != "" {
				cluster = name
			}
			ack := "-"
			if a.Acknowledged {
				ack = a.AcknowledgedBy
			}
			rows = append(rows, []string{
				a.ID, a.AlertType, a.Status, a.Severity, orDash(a.Indicator), cluster, orDash(a.Namespace),
				orDash(a.WorkloadName), ack, a.LastSeen.UTC().Format(time.RFC3339),
			})
		}
		if err := output.WriteTable(writer, headers, rows); err != nil {
			return err
		}
		if pagination.Next != "" {
			fmt.Fprintf(writer, "\n%d of %d alerts shown. More available — pass --page-token %s (or use --all)\n", len(alerts), pagination.Total, pagination.Next)
		}
		return nil
	}
}

func ruleThreshold(amount *int, percentage *int) string {
	switch {
	case amount != nil && percentage != nil:
		return fmt.Sprintf("%d / %d%%", *amount, *percentage)
	case amount != nil:
		return fmt.Sprint(*amount)
	case percentage != nil:
		return fmt.Sprintf("%d%%", *percentage)
	default:
		return "-"
	}
}

func intPtr(v *uint16) *int {
	if v == nil {
		return nil
	}
	i := int(*v)
	return &i
}

func orDash(s string) string {
	if s == "" {
		return "-"
	}
	return s
}

func trimAll(in []string) []string {
	out := make([]string, 0, len(in))
	for _, v := range in {
		if v = strings.TrimSpace(v); v != "" {
			out = append(out, v)
		}
	}
	return out
}

func lowerAll(in []string) []string {
	out := trimAll(in)
	for i := range out {
		out[i] = strings.ToLower(out[i])
	}
	return out
}

func containsFold(list []string, v string) bool {
	for _, item := range list {
		if strings.EqualFold(item, v) {
			return true
		}
	}
	return false
}

func writerOrStdout(rt *Runtime) io.Writer {
	if rt.Writer == nil {
		return os.Stdout
	}
	return rt.Writer
}
