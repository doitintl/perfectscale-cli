package api

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/perfectscale/poc-cli/internal/publicapi"
)

// AuditLogsInput serves the HPA, Karpenter and bin packing audit logs. Namespaces applies to HPA only, NodeGroups to
// Karpenter and bin packing only; each is ignored where the endpoint doesn't take it. All fields are optional.
type AuditLogsInput struct {
	From        *time.Time
	To          *time.Time
	PageSize    *int
	PageToken   *string
	ClusterUIDs []string
	Namespaces  []string
	NodeGroups  []string
}

// AuditLogPage is a single page of one audit log plus pagination metadata.
type AuditLogPage[T any] struct {
	Entries    []T              `json:"entries"`
	Pagination CursorPagination `json:"pagination"`
}

// HPAAuditLogEntry is one change HPA automation applied to a HorizontalPodAutoscaler or a KEDA ScaledObject.
// A nil before/after value was not part of the change or was not set.
type HPAAuditLogEntry struct {
	EventID                      string    `json:"event_id"`
	StartedAt                    time.Time `json:"started_at"`
	ClusterUID                   string    `json:"cluster_uid"`
	ClusterName                  string    `json:"cluster_name"`
	Namespace                    string    `json:"namespace"`
	WorkloadID                   string    `json:"workload_id"`
	WorkloadName                 string    `json:"workload_name"`
	WorkloadType                 string    `json:"workload_type"`
	Container                    string    `json:"container"`
	ScalerKind                   string    `json:"scaler_kind"`
	ScalerName                   string    `json:"scaler_name"`
	MinReplicasBefore            *int32    `json:"min_replicas_before"`
	MinReplicasAfter             *int32    `json:"min_replicas_after"`
	PodCPUTriggerBefore          *int32    `json:"pod_cpu_trigger_before"`
	PodCPUTriggerAfter           *int32    `json:"pod_cpu_trigger_after"`
	PodMemoryTriggerBefore       *int32    `json:"pod_memory_trigger_before"`
	PodMemoryTriggerAfter        *int32    `json:"pod_memory_trigger_after"`
	ContainerCPUTriggerBefore    *int32    `json:"container_cpu_trigger_before"`
	ContainerCPUTriggerAfter     *int32    `json:"container_cpu_trigger_after"`
	ContainerMemoryTriggerBefore *int32    `json:"container_memory_trigger_before"`
	ContainerMemoryTriggerAfter  *int32    `json:"container_memory_trigger_after"`
}

// KarpenterAuditLogEntry is one Karpenter node group change attempted by automation.
type KarpenterAuditLogEntry struct {
	EventID         string                         `json:"event_id"`
	StartedAt       time.Time                      `json:"started_at"`
	ClusterUID      string                         `json:"cluster_uid"`
	ClusterName     string                         `json:"cluster_name"`
	Status          string                         `json:"status"`
	FailedReason    *string                        `json:"failed_reason"`
	NodeGroup       KarpenterAuditLogNodeGroup     `json:"node_group"`
	Rule            *string                        `json:"rule"`
	Changes         []KarpenterAuditLogChange      `json:"changes"`
	RealizedSavings []KarpenterAuditLogRemovedNode `json:"realized_savings"`
}

type KarpenterAuditLogNodeGroup struct {
	Kind string `json:"kind"`
	Name string `json:"name"`
	UID  string `json:"uid"`
}

// KarpenterAuditLogChange is one changed field. Before and After hold any JSON value, passed through verbatim.
type KarpenterAuditLogChange struct {
	Path      string          `json:"path"`
	Operation string          `json:"operation"`
	Before    json.RawMessage `json:"before"`
	After     json.RawMessage `json:"after"`
}

// KarpenterAuditLogRemovedNode is one node removed after the change.
type KarpenterAuditLogRemovedNode struct {
	Node            string    `json:"node"`
	InstanceType    string    `json:"instance_type"`
	PricePerHourUSD float64   `json:"price_per_hour_usd"`
	RemovedAt       time.Time `json:"removed_at"`
}

// BinpackingAuditLogEntry is one finished node drain. Price and IdleCost are hourly, RealizedSavings is monthly.
type BinpackingAuditLogEntry struct {
	DrainID              string                 `json:"drain_id"`
	StartedAt            time.Time              `json:"started_at"`
	ClusterUID           string                 `json:"cluster_uid"`
	ClusterName          string                 `json:"cluster_name"`
	Status               string                 `json:"status"`
	FailedReason         *string                `json:"failed_reason"`
	IsDryRun             bool                   `json:"is_dry_run"`
	Price                *float64               `json:"price"`
	PriceSource          *string                `json:"price_source"`
	RealizedSavings      *float64               `json:"realized_savings"`
	IdleCost             *float64               `json:"idle_cost"`
	PodsCount            int64                  `json:"pods_count"`
	UnevictablePodsCount int64                  `json:"unevictable_pods_count"`
	Node                 BinpackingAuditLogNode `json:"node"`
}

// BinpackingAuditLogNode is the drained node as it was when the drain started.
type BinpackingAuditLogNode struct {
	Name         string                      `json:"name"`
	NodeID       string                      `json:"node_id"`
	InstanceType string                      `json:"instance_type"`
	IsSpot       bool                        `json:"is_spot"`
	NodeGroup    string                      `json:"node_group"`
	CreatedAt    *time.Time                  `json:"created_at"`
	Capacity     BinpackingAuditLogResources `json:"capacity"`
	Allocatable  BinpackingAuditLogResources `json:"allocatable"`
	Allocated    BinpackingAuditLogResources `json:"allocated"`
}

type BinpackingAuditLogResources struct {
	CPUMillicores  int64   `json:"cpu_millicores"`
	MemoryBytes    int64   `json:"memory_bytes"`
	GPUCount       float64 `json:"gpu_count"`
	GPUMemoryBytes int64   `json:"gpu_memory_bytes"`
}

// ListHPAAuditLogs fetches a single page of HPA automation audit log entries, newest first.
func (c *Client) ListHPAAuditLogs(ctx context.Context, publicAPIBaseURL string, token string, input AuditLogsInput) (AuditLogPage[HPAAuditLogEntry], error) {
	client, err := c.newPublicClient(publicAPIBaseURL, token)
	if err != nil {
		return AuditLogPage[HPAAuditLogEntry]{}, err
	}

	res, err := client.HpaAutomationAuditLogsWithResponse(ctx, publicapi.HpaAutomationAuditLogsJSONRequestBody{
		From:        input.From,
		To:          input.To,
		PageSize:    input.PageSize,
		PageToken:   input.PageToken,
		ClusterUids: input.ClusterUIDs,
		Namespaces:  input.Namespaces,
	})
	if err != nil {
		return AuditLogPage[HPAAuditLogEntry]{}, fmt.Errorf("list hpa audit logs: %w", err)
	}
	if res.JSON200 == nil {
		return AuditLogPage[HPAAuditLogEntry]{}, unexpectedPublicAPIResponse("list hpa audit logs", res.StatusCode(), res.Body, res.HTTPResponse)
	}
	return toAuditLogPage(res.JSON200.Data, res.JSON200.Meta, toHPAAuditLogEntry), nil
}

// ListKarpenterAuditLogs fetches a single page of Karpenter automation audit log entries, newest first.
func (c *Client) ListKarpenterAuditLogs(ctx context.Context, publicAPIBaseURL string, token string, input AuditLogsInput) (AuditLogPage[KarpenterAuditLogEntry], error) {
	client, err := c.newPublicClient(publicAPIBaseURL, token)
	if err != nil {
		return AuditLogPage[KarpenterAuditLogEntry]{}, err
	}

	res, err := client.KarpenterAutomationAuditLogsWithResponse(ctx, publicapi.KarpenterAutomationAuditLogsJSONRequestBody{
		From:        input.From,
		To:          input.To,
		PageSize:    input.PageSize,
		PageToken:   input.PageToken,
		ClusterUids: input.ClusterUIDs,
		NodeGroups:  input.NodeGroups,
	})
	if err != nil {
		return AuditLogPage[KarpenterAuditLogEntry]{}, fmt.Errorf("list karpenter audit logs: %w", err)
	}
	if res.JSON200 == nil {
		return AuditLogPage[KarpenterAuditLogEntry]{}, unexpectedPublicAPIResponse("list karpenter audit logs", res.StatusCode(), res.Body, res.HTTPResponse)
	}
	return toAuditLogPage(res.JSON200.Data, res.JSON200.Meta, toKarpenterAuditLogEntry), nil
}

// ListBinpackingAuditLogs fetches a single page of bin packing automation audit log entries, newest first.
func (c *Client) ListBinpackingAuditLogs(ctx context.Context, publicAPIBaseURL string, token string, input AuditLogsInput) (AuditLogPage[BinpackingAuditLogEntry], error) {
	client, err := c.newPublicClient(publicAPIBaseURL, token)
	if err != nil {
		return AuditLogPage[BinpackingAuditLogEntry]{}, err
	}

	res, err := client.BinpackingAutomationAuditLogsWithResponse(ctx, publicapi.BinpackingAutomationAuditLogsJSONRequestBody{
		From:        input.From,
		To:          input.To,
		PageSize:    input.PageSize,
		PageToken:   input.PageToken,
		ClusterUids: input.ClusterUIDs,
		NodeGroups:  input.NodeGroups,
	})
	if err != nil {
		return AuditLogPage[BinpackingAuditLogEntry]{}, fmt.Errorf("list bin packing audit logs: %w", err)
	}
	if res.JSON200 == nil {
		return AuditLogPage[BinpackingAuditLogEntry]{}, unexpectedPublicAPIResponse("list bin packing audit logs", res.StatusCode(), res.Body, res.HTTPResponse)
	}
	return toAuditLogPage(res.JSON200.Data, res.JSON200.Meta, toBinpackingAuditLogEntry), nil
}

// ListAllAuditLogs walks every page of one audit log, starting from input.PageToken. When pageCap stops the walk, the
// entries fetched so far are returned together with an error wrapping ErrPageCap.
func ListAllAuditLogs[T any](input AuditLogsInput, pageCap int, list func(AuditLogsInput) (AuditLogPage[T], error)) (AuditLogPage[T], error) {
	var last CursorPagination
	entries, err := fetchAllPages(pageCap, func(pageToken *string) ([]T, *string, error) {
		if pageToken != nil {
			input.PageToken = pageToken
		}
		page, err := list(input)
		last = page.Pagination
		return page.Entries, page.Pagination.Next, err
	})
	if entries == nil {
		entries = []T{}
	}
	return AuditLogPage[T]{Entries: entries, Pagination: last}, err
}

func toAuditLogPage[S, T any](items []S, meta publicapi.AutomationCursorPaginationMeta, convert func(S) T) AuditLogPage[T] {
	entries := make([]T, 0, len(items))
	for _, item := range items {
		entries = append(entries, convert(item))
	}
	return AuditLogPage[T]{
		Entries: entries,
		Pagination: CursorPagination{
			Next:     meta.Pagination.Next,
			Prev:     meta.Pagination.Prev,
			PageSize: meta.Pagination.PageSize,
		},
	}
}

func toHPAAuditLogEntry(item publicapi.HpaAutomationLogEntry) HPAAuditLogEntry {
	return HPAAuditLogEntry{
		EventID:                      item.EventId,
		StartedAt:                    item.StartedAt,
		ClusterUID:                   item.ClusterUid,
		ClusterName:                  item.ClusterName,
		Namespace:                    item.Namespace,
		WorkloadID:                   item.WorkloadId,
		WorkloadName:                 item.WorkloadName,
		WorkloadType:                 item.WorkloadType,
		Container:                    item.Container,
		ScalerKind:                   item.ScalerKind,
		ScalerName:                   item.ScalerName,
		MinReplicasBefore:            item.MinReplicasBefore,
		MinReplicasAfter:             item.MinReplicasAfter,
		PodCPUTriggerBefore:          item.PodCpuTriggerBefore,
		PodCPUTriggerAfter:           item.PodCpuTriggerAfter,
		PodMemoryTriggerBefore:       item.PodMemoryTriggerBefore,
		PodMemoryTriggerAfter:        item.PodMemoryTriggerAfter,
		ContainerCPUTriggerBefore:    item.ContainerCpuTriggerBefore,
		ContainerCPUTriggerAfter:     item.ContainerCpuTriggerAfter,
		ContainerMemoryTriggerBefore: item.ContainerMemoryTriggerBefore,
		ContainerMemoryTriggerAfter:  item.ContainerMemoryTriggerAfter,
	}
}

func toKarpenterAuditLogEntry(item publicapi.KarpenterAutomationLogEntry) KarpenterAuditLogEntry {
	changes := make([]KarpenterAuditLogChange, 0, len(item.Changes))
	for _, change := range item.Changes {
		changes = append(changes, KarpenterAuditLogChange{
			Path:      change.Path,
			Operation: change.Operation,
			Before:    change.Before,
			After:     change.After,
		})
	}
	removed := make([]KarpenterAuditLogRemovedNode, 0, len(item.RealizedSavings))
	for _, node := range item.RealizedSavings {
		removed = append(removed, KarpenterAuditLogRemovedNode{
			Node:            node.Node,
			InstanceType:    node.InstanceType,
			PricePerHourUSD: node.PricePerHourUsd,
			RemovedAt:       node.RemovedAt,
		})
	}
	return KarpenterAuditLogEntry{
		EventID:      item.EventId,
		StartedAt:    item.StartedAt,
		ClusterUID:   item.ClusterUid,
		ClusterName:  item.ClusterName,
		Status:       string(item.Status),
		FailedReason: item.FailedReason,
		NodeGroup: KarpenterAuditLogNodeGroup{
			Kind: item.NodeGroup.Kind,
			Name: item.NodeGroup.Name,
			UID:  item.NodeGroup.Uid,
		},
		Rule:            item.Rule,
		Changes:         changes,
		RealizedSavings: removed,
	}
}

func toBinpackingAuditLogEntry(item publicapi.BinpackingAutomationLogEntry) BinpackingAuditLogEntry {
	return BinpackingAuditLogEntry{
		DrainID:              item.DrainId,
		StartedAt:            item.StartedAt,
		ClusterUID:           item.ClusterUid,
		ClusterName:          item.ClusterName,
		Status:               string(item.Status),
		FailedReason:         item.FailedReason,
		IsDryRun:             item.IsDryRun,
		Price:                item.Price,
		PriceSource:          (*string)(item.PriceSource),
		RealizedSavings:      item.RealizedSavings,
		IdleCost:             item.IdleCost,
		PodsCount:            item.PodsCount,
		UnevictablePodsCount: item.UnevictablePodsCount,
		Node: BinpackingAuditLogNode{
			Name:         item.Node.Name,
			NodeID:       item.Node.NodeId,
			InstanceType: item.Node.InstanceType,
			IsSpot:       item.Node.IsSpot,
			NodeGroup:    item.Node.NodeGroup,
			CreatedAt:    item.Node.CreatedAt,
			Capacity:     toBinpackingAuditLogResources(item.Node.Capacity),
			Allocatable:  toBinpackingAuditLogResources(item.Node.Allocatable),
			Allocated:    toBinpackingAuditLogResources(item.Node.Allocated),
		},
	}
}

func toBinpackingAuditLogResources(item publicapi.BinpackingResources) BinpackingAuditLogResources {
	return BinpackingAuditLogResources{
		CPUMillicores:  item.CpuMillicores,
		MemoryBytes:    item.MemoryBytes,
		GPUCount:       item.GpuCount,
		GPUMemoryBytes: item.GpuMemoryBytes,
	}
}
