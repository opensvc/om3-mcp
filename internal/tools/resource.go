package tools

import (
	"context"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/opensvc/om3-mcp/internal/core"
)

type ListObjectResourcesInput struct {
	Path   string `json:"path" jsonschema:"the exact canonical OpenSVC object path returned by list_cluster_objects"`
	Node   string `json:"node,omitempty" jsonschema:"optional exact OpenSVC node name used to filter resources"`
	RID    string `json:"rid,omitempty" jsonschema:"optional OpenSVC resource id or resource match expression"`
	Limit  int    `json:"limit,omitempty" jsonschema:"optional page size between 1 and 200; defaults to 100"`
	Cursor string `json:"cursor,omitempty" jsonschema:"optional opaque next_cursor returned by a previous call with the same filters"`
}

type ListObjectResourcesOutput = core.ObjectResourceList

type ListResourceInfoInput struct {
	Scope  string `json:"scope" jsonschema:"required exact scope: object or instance"`
	Path   string `json:"path" jsonschema:"the exact canonical OpenSVC svc or vol path returned by list_cluster_objects"`
	Node   string `json:"node,omitempty" jsonschema:"required exact OpenSVC node name for instance scope; omit for object scope"`
	RID    string `json:"rid,omitempty" jsonschema:"optional exact resource id filter applied locally by the MCP"`
	Key    string `json:"key,omitempty" jsonschema:"optional exact resource information key filter applied locally by the MCP"`
	Limit  int    `json:"limit,omitempty" jsonschema:"optional page size between 1 and 200; defaults to 100"`
	Cursor string `json:"cursor,omitempty" jsonschema:"optional opaque next_cursor returned by a previous call with the same scope, path, node, and filters"`
}

type ListResourceInfoOutput = core.ResourceInfoList

type ListClusterIPResourcesInput struct {
	Path   string `json:"path,omitempty" jsonschema:"optional exact canonical OpenSVC object path used to restrict the cluster inventory"`
	Node   string `json:"node,omitempty" jsonschema:"optional exact OpenSVC node name used to restrict the cluster inventory"`
	Limit  int    `json:"limit,omitempty" jsonschema:"optional page size between 1 and 200; defaults to 100"`
	Cursor string `json:"cursor,omitempty" jsonschema:"optional opaque next_cursor returned by a previous call with the same filters"`
}

type ListClusterIPResourcesOutput = core.ClusterIPResourceList

type GetContainerLogsInput struct {
	Path       string `json:"path" jsonschema:"the exact canonical OpenSVC object path returned by list_cluster_objects"`
	Node       string `json:"node" jsonschema:"the exact node hosting the container resource"`
	ResourceID string `json:"resource_id" jsonschema:"the exact OpenSVC container resource id returned by list_object_resources; example: container#redis"`
	Lines      int    `json:"lines,omitempty" jsonschema:"optional maximum recent container log records requested from OpenSVC between 1 and 200; defaults to 50"`
}

type GetContainerLogsOutput = core.ContainerLogs

func RegisterResourceTools(registrar *Registrar, service *core.Service) error {
	if err := addTool(
		registrar,
		&mcp.Tool{
			Name:        "list_resource_info",
			Title:       "List resource information",
			Description: "Read bounded cached OpenSVC resource information key-value entries for one exact svc or vol, either aggregated across visible instances or restricted to one exact node. Values remain strings without type coercion, may contain sensitive driver or application data, and have no daemon-provided cache timestamp; the MCP filters, sorts, paginates, and bounds the response without running resource drivers; refresh_resource_info recomputes the cache.",
			Annotations: readOnlyClosedWorldAnnotations(),
		},
		func(ctx context.Context, _ *mcp.CallToolRequest, input ListResourceInfoInput) (*mcp.CallToolResult, ListResourceInfoOutput, error) {
			info, err := service.ListResourceInfo(ctx, core.ListResourceInfoOptions{
				Scope: input.Scope, Path: input.Path, Node: input.Node, RID: input.RID, Key: input.Key,
				Limit: input.Limit, Cursor: input.Cursor,
			})
			if err != nil {
				return nil, ListResourceInfoOutput{}, err
			}
			return nil, info, nil
		},
	); err != nil {
		return err
	}

	if err := addTool(
		registrar,
		&mcp.Tool{
			Name:        "list_cluster_ip_resources",
			Title:       "List cluster IP resources",
			Description: "List visible OpenSVC IP resources across the cluster from last-known daemon status. Returns the daemon-reported address, device, netmask, exposure, resource status, and ownership facts without probing drivers or deriving a network diagnosis; optionally restrict to one exact object or node.",
			Annotations: readOnlyClosedWorldAnnotations(),
		},
		func(ctx context.Context, _ *mcp.CallToolRequest, input ListClusterIPResourcesInput) (*mcp.CallToolResult, ListClusterIPResourcesOutput, error) {
			resources, err := service.ListClusterIPResources(ctx, core.ListClusterIPResourcesOptions{
				Path:   input.Path,
				Node:   input.Node,
				Limit:  input.Limit,
				Cursor: input.Cursor,
			})
			if err != nil {
				return nil, ListClusterIPResourcesOutput{}, err
			}
			return nil, resources, nil
		},
	); err != nil {
		return err
	}

	if err := addTool(
		registrar,
		&mcp.Tool{
			Name:        "get_container_logs",
			Title:       "Get container logs",
			Description: "Read bounded recent stdout and stderr logs for one exact OpenSVC container resource. This finite read never follows the stream; application logs may contain sensitive data, and the daemon currently requires root access for this endpoint.",
			Annotations: readOnlyClosedWorldAnnotations(),
		},
		func(ctx context.Context, _ *mcp.CallToolRequest, input GetContainerLogsInput) (*mcp.CallToolResult, GetContainerLogsOutput, error) {
			logs, err := service.GetContainerLogs(ctx, core.GetContainerLogsOptions{
				Path:       input.Path,
				Node:       input.Node,
				ResourceID: input.ResourceID,
				Lines:      input.Lines,
			})
			if err != nil {
				return nil, GetContainerLogsOutput{}, err
			}
			return nil, logs, nil
		},
	); err != nil {
		return err
	}

	if err := addTool(
		registrar,
		&mcp.Tool{
			Name:        "list_object_resources",
			Title:       "List object resources",
			Description: "Inspect the last-known resource status, provisioning, separate configuration and status flags, restart state, and bounded status messages for one exact OpenSVC object, with start_blocker, what would refuse the start of a resource on its node now, such as a replicated disk not up to date, which makes a switch to that node wait for a resync from another node holding the data up to date, or be refused, and config_error, the configuration error an undef status is due to. It also gives what a resource holds: configured_holds, the mount points, devices, addresses or names it holds as configured, which a configuration of another object is refused on the same node, and holds, the block devices it holds while up; and the objects it uses, whether it is shared, and whether its status reads the peers. The MCP preserves flag provenance and does not merge configuration intent with reported status. This read-only call does not probe drivers; filter by node or resource id after checking the parent instance updated_at.",
			Annotations: readOnlyClosedWorldAnnotations(),
		},
		func(ctx context.Context, _ *mcp.CallToolRequest, input ListObjectResourcesInput) (*mcp.CallToolResult, ListObjectResourcesOutput, error) {
			resources, err := service.ListObjectResources(ctx, core.ListObjectResourcesOptions{
				Path:   input.Path,
				Node:   input.Node,
				RID:    input.RID,
				Limit:  input.Limit,
				Cursor: input.Cursor,
			})
			if err != nil {
				return nil, ListObjectResourcesOutput{}, err
			}
			return nil, resources, nil
		},
	); err != nil {
		return err
	}
	return nil
}
