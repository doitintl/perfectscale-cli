package cli

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/perfectscale/poc-cli/internal/api"
	"github.com/perfectscale/poc-cli/internal/clierr"
	"github.com/perfectscale/poc-cli/internal/output"
	ucli "github.com/urfave/cli/v2"
)

// Page sizes the endpoints accept. Karpenter and bin packing default to their maximum.
const (
	hpaAuditMaxPageSize        = 5000
	hpaAuditDefaultPageSize    = 1000
	karpenterAuditMaxPageSize  = 100
	binpackingAuditMaxPageSize = 1000
)

const auditRangeAndPaginationHelp = `Time range:
  --from / --to accept RFC3339 (e.g. 2026-12-01T00:00:00Z). A --from
  more than 30 days ago is rejected by the server.
  --since accepts a relative duration (e.g. 24h, 7d, 30m) and sets --from to
  now-since when --from is not provided.

Pagination:
  --page-token consumes the cursor printed by a previous page; repeat the same
  filters and time range with it.
  --all follows cursors until the last page (capped by --page-cap).
`

func auditLogFlags(scope ucli.Flag, defaultPageSize, maxPageSize int) []ucli.Flag {
	return []ucli.Flag{
		&ucli.StringSliceFlag{Name: "cluster", Aliases: []string{"c"}, Usage: "Filter by cluster name or UID. Repeatable, up to 50."},
		scope,
		&ucli.StringFlag{Name: "from", Usage: "Lower time bound (RFC3339, UTC). Defaults server-side to 30 days ago."},
		&ucli.StringFlag{Name: "to", Usage: "Upper time bound (RFC3339, UTC). Defaults server-side to now."},
		&ucli.StringFlag{Name: "since", Usage: "Relative duration applied as --from (e.g. 24h, 7d). Ignored if --from is set."},
		&ucli.IntFlag{Name: "page-size", Usage: fmt.Sprintf("Server page size (1-%d)", maxPageSize), Value: defaultPageSize},
		&ucli.StringFlag{Name: "page-token", Usage: "Cursor token from a previous response's pagination.next"},
		&ucli.BoolFlag{Name: "all", Usage: "Auto-paginate forward until the last page"},
		&ucli.IntFlag{Name: "page-cap", Usage: "Safety cap on pages fetched when --all is used", Value: 50},
	}
}

func auditNodeGroupFlag() ucli.Flag {
	return &ucli.StringSliceFlag{Name: "node-group", Aliases: []string{"g"}, Usage: "Filter by node group name. Repeatable, up to 50."}
}

func hpaAuditLogsCommand() *ucli.Command {
	return &ucli.Command{
		Name:  "hpa-audit-logs",
		Usage: "List HPA automation audit log entries (cursor-paginated, last 30 days)",
		Description: withCommandName(`Examples:
  {{cmd}} automation hpa-audit-logs
  {{cmd}} automation hpa-audit-logs -c prod-a -n payments
  {{cmd}} automation hpa-audit-logs --since 24h --all -o jsonl
  {{cmd}} automation hpa-audit-logs --page-size 200 --page-token BASE64URLCURSOR

Lists the changes HPA automation applied to HorizontalPodAutoscalers and KEDA
ScaledObjects, newest first. Failed attempts are not returned.

--cluster (-c) and --namespace (-n) are repeatable server-side filters. Cluster
values may be a name or a UID; names are resolved to UIDs locally.

` + auditRangeAndPaginationHelp + `
Table columns show before→after; "-" means the value was not part of the change
or was not set. CPU and memory triggers are utilization targets in percent.

Output schema:
  --output json: { "entries": [ <entry>, ... ], "pagination": { "next": string|null, "prev": string|null, "page_size": int } }
  --output jsonl: one <entry> per line (pagination cursors are not emitted).
  Each <entry>:
    { "event_id", "started_at", "cluster_uid", "cluster_name", "namespace",
      "workload_id", "workload_name", "workload_type",
      "container": string (empty for a workload-level change),
      "scaler_kind": string (HorizontalPodAutoscaler | ScaledObject), "scaler_name",
      "min_replicas_before": int|null, "min_replicas_after": int|null,
      "pod_cpu_trigger_before": int|null, "pod_cpu_trigger_after": int|null,
      "pod_memory_trigger_before": int|null, "pod_memory_trigger_after": int|null,
      "container_cpu_trigger_before": int|null, "container_cpu_trigger_after": int|null,
      "container_memory_trigger_before": int|null, "container_memory_trigger_after": int|null }
  Entries of one change share event_id and differ by container.`),
		Flags: auditLogFlags(
			&ucli.StringSliceFlag{Name: "namespace", Aliases: []string{"n"}, Usage: "Filter by Kubernetes namespace. Repeatable, up to 50."},
			hpaAuditDefaultPageSize, hpaAuditMaxPageSize),
		Action: func(c *ucli.Context) error {
			return runAuditLogs(c, hpaAuditMaxPageSize, (*api.Client).ListHPAAuditLogs,
				[]string{"STARTED_AT", "CLUSTER", "NAMESPACE", "WORKLOAD", "TYPE", "SCALER", "MIN_REPLICAS", "POD_CPU%", "POD_MEM%", "CONTAINER", "CONTAINER_CPU%", "CONTAINER_MEM%"},
				hpaAuditRow)
		},
	}
}

func karpenterAuditLogsCommand() *ucli.Command {
	return &ucli.Command{
		Name:  "karpenter-audit-logs",
		Usage: "List Karpenter automation audit log entries (cursor-paginated, last 30 days)",
		Description: withCommandName(`Examples:
  {{cmd}} automation karpenter-audit-logs
  {{cmd}} automation karpenter-audit-logs -c prod-a -g default
  {{cmd}} automation karpenter-audit-logs --since 24h --all -o jsonl
  {{cmd}} automation karpenter-audit-logs --page-size 20 --page-token BASE64URLCURSOR

Lists the Karpenter node group changes made by automation, successful and
failed, newest first.

--cluster (-c) and --node-group (-g) are repeatable server-side filters. Cluster
values may be a name or a UID; names are resolved to UIDs locally.

` + auditRangeAndPaginationHelp + `
The table shows only how many fields changed and how many nodes were removed
after the change; use -o json for the changed values and node prices.

Output schema:
  --output json: { "entries": [ <entry>, ... ], "pagination": { "next": string|null, "prev": string|null, "page_size": int } }
  --output jsonl: one <entry> per line (pagination cursors are not emitted).
  Each <entry>:
    { "event_id", "started_at", "cluster_uid", "cluster_name",
      "status": string (success | failure), "failed_reason": string|null,
      "node_group": { "kind", "name", "uid" }, "rule": string|null,
      "changes": [ { "path": string (JSONPath without the leading $),
                     "operation": string (add | replace | remove),
                     "before": any JSON value, "after": any JSON value } ],
      "realized_savings": [ { "node", "instance_type", "price_per_hour_usd": float64, "removed_at" } ] }`),
		Flags: auditLogFlags(auditNodeGroupFlag(), karpenterAuditMaxPageSize, karpenterAuditMaxPageSize),
		Action: func(c *ucli.Context) error {
			return runAuditLogs(c, karpenterAuditMaxPageSize, (*api.Client).ListKarpenterAuditLogs,
				[]string{"STARTED_AT", "CLUSTER", "NODE_GROUP", "STATUS", "RULE", "CHANGES", "NODES_REMOVED", "FAILED_REASON"},
				karpenterAuditRow)
		},
	}
}

func binpackingAuditLogsCommand() *ucli.Command {
	return &ucli.Command{
		Name:  "binpacking-audit-logs",
		Usage: "List bin packing automation audit log entries (cursor-paginated, last 30 days)",
		Description: withCommandName(`Examples:
  {{cmd}} automation binpacking-audit-logs
  {{cmd}} automation binpacking-audit-logs -c prod-a -g default
  {{cmd}} automation binpacking-audit-logs --since 24h --all -o jsonl
  {{cmd}} automation binpacking-audit-logs --page-size 200 --page-token BASE64URLCURSOR

Lists the finished node drains of bin packing automation, successful and failed,
newest first. Drains still running are not returned.

--cluster (-c) and --node-group (-g) are repeatable server-side filters. Cluster
values may be a name or a UID; names are resolved to UIDs locally.

` + auditRangeAndPaginationHelp + `
Output schema:
  --output json: { "entries": [ <entry>, ... ], "pagination": { "next": string|null, "prev": string|null, "page_size": int } }
  --output jsonl: one <entry> per line (pagination cursors are not emitted).
  Each <entry>:
    { "drain_id", "started_at", "cluster_uid", "cluster_name",
      "status": string (success | cordon_failed | eviction_failed | rescheduling_failed |
                        termination_failed | stuck_terminating),
      "failed_reason": string|null, "is_dry_run": bool,
      "price": float64|null (USD per hour; null for a dry run),
      "price_source": string|null (cur | list),
      "realized_savings": float64|null (USD per month; null for a failed drain or a dry run),
      "idle_cost": float64|null (USD per hour),
      "pods_count": int, "unevictable_pods_count": int,
      "node": { "name", "node_id", "instance_type", "is_spot": bool, "node_group",
                "created_at": string|null,
                "capacity": <resources>, "allocatable": <resources>, "allocated": <resources> } }
  Each <resources>:
    { "cpu_millicores": int, "memory_bytes": int, "gpu_count": float64, "gpu_memory_bytes": int }`),
		Flags: auditLogFlags(auditNodeGroupFlag(), binpackingAuditMaxPageSize, binpackingAuditMaxPageSize),
		Action: func(c *ucli.Context) error {
			return runAuditLogs(c, binpackingAuditMaxPageSize, (*api.Client).ListBinpackingAuditLogs,
				[]string{"STARTED_AT", "CLUSTER", "NODE", "NODE_GROUP", "INSTANCE_TYPE", "STATUS", "DRY_RUN", "PODS", "PRICE_USD/H", "SAVINGS_USD/MO", "FAILED_REASON"},
				binpackingAuditRow)
		},
	}
}

type auditLogLister[T any] func(*api.Client, context.Context, string, string, api.AuditLogsInput) (api.AuditLogPage[T], error)

func runAuditLogs[T any](c *ucli.Context, maxPageSize int, list auditLogLister[T], headers []string, row func(T) []string) error {
	input, err := buildAuditLogsInput(c, maxPageSize)
	if err != nil {
		return err
	}

	resources, err := loadCommandResources(c)
	if err != nil {
		return err
	}
	if targets := c.StringSlice("cluster"); len(targets) > 0 {
		clusters, err := listClustersForProfile(c.Context, resources.Runtime, resources.Profile, resources.Token)
		if err != nil {
			return err
		}
		if input.ClusterUIDs, err = resolveClusterUIDs(clusters, targets); err != nil {
			return err
		}
	}

	listPage := func(input api.AuditLogsInput) (api.AuditLogPage[T], error) {
		return list(resources.Runtime.API, c.Context, resources.Profile.PublicAPIURL, resources.Token, input)
	}
	var page api.AuditLogPage[T]
	if c.Bool("all") {
		page, err = api.ListAllAuditLogs(input, c.Int("page-cap"), listPage)
	} else {
		page, err = listPage(input)
	}
	// As in alerts list: a hit page cap still prints what was fetched, then fails so the truncation is not silent.
	if err != nil && !errors.Is(err, api.ErrPageCap) {
		return err
	}
	if renderErr := renderAuditLogs(resources.Runtime, page, headers, row); renderErr != nil {
		return renderErr
	}
	return err
}

func buildAuditLogsInput(c *ucli.Context, maxPageSize int) (api.AuditLogsInput, error) {
	from, to, err := parseAuditTimeRange(c)
	if err != nil {
		return api.AuditLogsInput{}, err
	}
	pageSize := c.Int("page-size")
	if pageSize < 1 || pageSize > maxPageSize {
		return api.AuditLogsInput{}, clierr.Usage("--page-size must be between 1 and %d", maxPageSize)
	}

	namespaces, err := auditFilterValues(c, "namespace")
	if err != nil {
		return api.AuditLogsInput{}, err
	}
	nodeGroups, err := auditFilterValues(c, "node-group")
	if err != nil {
		return api.AuditLogsInput{}, err
	}

	input := api.AuditLogsInput{
		From:       from,
		To:         to,
		PageSize:   &pageSize,
		Namespaces: namespaces,
		NodeGroups: nodeGroups,
	}
	if pageToken := strings.TrimSpace(c.String("page-token")); pageToken != "" {
		input.PageToken = &pageToken
	}
	return input, nil
}

// auditFilterValues rejects a blank value: dropping it (e.g. an unset shell variable) would silently widen the query.
func auditFilterValues(c *ucli.Context, flag string) ([]string, error) {
	values := c.StringSlice(flag)
	trimmed := trimAll(values)
	if len(trimmed) != len(values) {
		return nil, clierr.Usage("--%s must not be empty", flag)
	}
	return trimmed, nil
}

func renderAuditLogs[T any](rt *Runtime, page api.AuditLogPage[T], headers []string, row func(T) []string) error {
	writer := writerOrStdout(rt)

	switch rt.Config.Output {
	case "json":
		return output.WriteJSON(writer, page, false)
	case "jsonl":
		values := make([]any, 0, len(page.Entries))
		for _, item := range page.Entries {
			values = append(values, item)
		}
		return output.WriteJSONL(writer, values)
	default:
		rows := make([][]string, 0, len(page.Entries))
		for _, item := range page.Entries {
			rows = append(rows, row(item))
		}
		if err := output.WriteTable(writer, headers, rows); err != nil {
			return err
		}
		if next := page.Pagination.Next; next != nil && *next != "" {
			fmt.Fprintf(writer, "\n%d entries shown. More available — pass --page-token %s (or use --all)\n", len(page.Entries), *next)
		}
		return nil
	}
}

func hpaAuditRow(item api.HPAAuditLogEntry) []string {
	return []string{
		item.StartedAt.UTC().Format(time.RFC3339),
		item.ClusterName,
		item.Namespace,
		item.WorkloadName,
		item.WorkloadType,
		item.ScalerKind + "/" + item.ScalerName,
		beforeAfter(item.MinReplicasBefore, item.MinReplicasAfter),
		beforeAfter(item.PodCPUTriggerBefore, item.PodCPUTriggerAfter),
		beforeAfter(item.PodMemoryTriggerBefore, item.PodMemoryTriggerAfter),
		orDash(item.Container),
		beforeAfter(item.ContainerCPUTriggerBefore, item.ContainerCPUTriggerAfter),
		beforeAfter(item.ContainerMemoryTriggerBefore, item.ContainerMemoryTriggerAfter),
	}
}

func karpenterAuditRow(item api.KarpenterAuditLogEntry) []string {
	return []string{
		item.StartedAt.UTC().Format(time.RFC3339),
		item.ClusterName,
		item.NodeGroup.Name,
		item.Status,
		singleLine(item.Rule),
		strconv.Itoa(len(item.Changes)),
		strconv.Itoa(len(item.RealizedSavings)),
		singleLine(item.FailedReason),
	}
}

func binpackingAuditRow(item api.BinpackingAuditLogEntry) []string {
	return []string{
		item.StartedAt.UTC().Format(time.RFC3339),
		item.ClusterName,
		item.Node.Name,
		orDash(item.Node.NodeGroup),
		item.Node.InstanceType,
		item.Status,
		strconv.FormatBool(item.IsDryRun),
		strconv.FormatInt(item.PodsCount, 10),
		optionalUSD(item.Price, 4),
		optionalUSD(item.RealizedSavings, 2),
		singleLine(item.FailedReason),
	}
}

// beforeAfter renders a change as "before→after", or "-" when neither side is known.
func beforeAfter(before, after *int32) string {
	if before == nil && after == nil {
		return "-"
	}
	side := func(v *int32) string {
		if v == nil {
			return "-"
		}
		return strconv.Itoa(int(*v))
	}
	return side(before) + "→" + side(after)
}

// singleLine keeps multi-line error text from breaking the table layout.
func singleLine(value *string) string {
	if value == nil {
		return "-"
	}
	return orDash(strings.Join(strings.Fields(*value), " "))
}

func optionalUSD(value *float64, decimals int) string {
	if value == nil {
		return "-"
	}
	return strconv.FormatFloat(*value, 'f', decimals, 64)
}
