package tools

import (
	"context"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/opensvc/om3-mcp/internal/core"
)

type ObjectActionInput struct {
	Path string `json:"path" jsonschema:"the exact canonical OpenSVC object path; no wildcard or selector"`
}

type StopObjectInput struct {
	Path           string `json:"path" jsonschema:"the exact canonical OpenSVC object path; no wildcard or selector"`
	InterruptSyncs bool   `json:"interrupt_syncs,omitempty" jsonschema:"optional; true ends the data syncs running on the instances instead of waiting for them to end before stopping"`
}

type SwitchObjectInput struct {
	Path           string `json:"path" jsonschema:"the exact canonical OpenSVC object path; no wildcard or selector"`
	To             string `json:"to,omitempty" jsonschema:"optional exact name of the one node to move the service to; omitted, the daemon selects the first provisioned node where it is not up, in placement order"`
	Live           bool   `json:"live,omitempty" jsonschema:"optional; true migrates the service live when its resources allow it, such as a virtual machine; otherwise the switch stops and starts it"`
	InterruptSyncs bool   `json:"interrupt_syncs,omitempty" jsonschema:"optional; true ends the data syncs running on the instance stopped instead of waiting for them to end"`
}

type ObjectActionOutput = core.ObjectActionResult

// objectActionFollowUp tells the agent how to follow the queued orchestration.
const objectActionFollowUp = "Returns as soon as the daemon queued the orchestration, with its orchestration_id: follow it with list_daemon_orchestrations and get_node_logs filtered on that id, and check the outcome with get_object_status. " +
	"Requires operator access on the object namespace."

// RegisterObjectActionTools registers the tools that submit an orchestrated
// action on one object. They are registered only when actions are enabled.
func RegisterObjectActionTools(registrar *Registrar, service *core.Service) error {
	for _, declared := range []struct {
		action      core.ObjectAction
		name, title string
		description string
		destructive bool
		idempotent  bool
	}{
		{
			action: core.ObjectActionFreeze, name: "freeze_object", title: "Freeze object",
			description: "Freeze one OpenSVC svc or vol object on all its nodes: the daemon stops its automatic actions, such as an ha failover or a restart of a degraded monitored resource, until it is unfrozen. Running instances keep running. ",
			idempotent:  true,
		},
		{
			action: core.ObjectActionUnfreeze, name: "unfreeze_object", title: "Unfreeze object",
			description: "Unfreeze one OpenSVC svc or vol object on all its nodes: the daemon resumes its automatic actions, which may then start, fail over or restart instances to reach the object placement. ",
			// The automatic actions it resumes may interrupt the service.
			destructive: true, idempotent: true,
		},
		{
			action: core.ObjectActionAbort, name: "abort_object_orchestration", title: "Abort object orchestration",
			description: "Abort the orchestration running on one OpenSVC object: the daemon drops the pending target state. An action already running on an instance is not interrupted: the abort is queued and applies when that action ends. ",
			idempotent:  true,
		},
		{
			action: core.ObjectActionStart, name: "start_object", title: "Start object",
			description: "Start one OpenSVC svc object: the daemon starts the instances its placement and topology call for, a failover service on one node, a flex service on its target number of nodes. A frozen service is started too, and stays frozen. " +
				"The daemon refuses with 409 a service already started, and a start it cannot run, such as a failover service in warn state or an unprovisioned one, with the reason. ",
			idempotent: true,
		},
		{
			action: core.ObjectActionRestart, name: "restart_object", title: "Restart object",
			description: "Restart one OpenSVC svc object: the daemon stops then starts each running instance, one node after the other, so the service is interrupted on each node in turn. " +
				"Instances that are down or in standby are left as they are, and a service already stopped stays stopped; a restart still clears the stopped flag of its instances, so the daemon may then start an ha service on its own. ",
			destructive: true,
		},
		{
			action: core.ObjectActionGiveback, name: "giveback_object", title: "Give back object",
			description: "Give one OpenSVC svc object back to its preferred nodes: the daemon moves its running instances to the nodes its placement policy ranks first, stopping them where they run and starting them there. A service already on its preferred nodes is left as it is. ",
			destructive: true, idempotent: true,
		},
	} {
		declared := declared
		if err := addTool(
			registrar,
			&mcp.Tool{
				Name:        declared.name,
				Title:       declared.title,
				Description: declared.description + objectActionFollowUp,
				Annotations: actionAnnotations(declared.destructive, declared.idempotent),
			},
			func(ctx context.Context, _ *mcp.CallToolRequest, input ObjectActionInput) (*mcp.CallToolResult, ObjectActionOutput, error) {
				result, err := service.SubmitObjectAction(ctx, input.Path, declared.action, core.ObjectActionOptions{})
				if err != nil {
					return nil, ObjectActionOutput{}, err
				}
				return nil, result, nil
			},
		); err != nil {
			return err
		}
	}
	if err := addTool(
		registrar,
		&mcp.Tool{
			Name:  "switch_object",
			Title: "Switch object",
			Description: "Move one OpenSVC svc object to another node: the daemon stops the instance where it runs and starts it on the destination, so the service is interrupted during the move unless it is migrated live. " +
				"The destination is one exact node name, or, omitted, the first provisioned node where the service is not up, in placement order. A switch to the node already running the service changes nothing. " +
				"The daemon refuses with 409 a switch with no provisioned destination, with the reason. " +
				"From daemons of v3.0.0-rc51 on, a destination with a start_blocker no resync lifts, as a disk it does not have, or one no other node holds up to date, is refused at once with 409 and the reason, nothing stopped; list_object_resources with the destination node tells the blockers before the switch. " +
				"Otherwise, before it stops the source, the daemon waits for the blockers of the destination a resync lifts, as a replicated disk not up to date, at most the start_timeout of the object, else its timeout, one hour by default, which get_instance_status gives in config.start_timeout of the instance on the node running the service, default included, in nanoseconds, every other action on the object refused meanwhile. " +
				"A wait that fails, past that time, on a destination failing to prepare or publishing no status, or on a blocker no resync lifts any more, leaves the service running where it was, in the monitor state wait destination failed: a second or so on a source up, which then goes back to idle, longer on a source in warn. The reason is an error in get_instance_logs of the source, or get_node_logs filtered on the orchestration_id. " +
				objectActionFollowUp,
			Annotations: actionAnnotations(true, false),
		},
		func(ctx context.Context, _ *mcp.CallToolRequest, input SwitchObjectInput) (*mcp.CallToolResult, ObjectActionOutput, error) {
			result, err := service.SubmitObjectAction(ctx, input.Path, core.ObjectActionSwitch, core.ObjectActionOptions{To: input.To, Live: input.Live, InterruptSyncs: input.InterruptSyncs})
			if err != nil {
				return nil, ObjectActionOutput{}, err
			}
			return nil, result, nil
		},
	); err != nil {
		return err
	}
	return addTool(
		registrar,
		&mcp.Tool{
			Name:  "stop_object",
			Title: "Stop object",
			Description: "Stop one OpenSVC svc object on all its nodes: the daemon stops every running instance, which makes the service unavailable. A frozen service is stopped too, and stays frozen; an unfrozen ha service is not restarted by the daemon after this stop. " +
				"By default, a stop waits for the data syncs running on the instances to end; interrupt_syncs ends them instead. Stopping a service already stopped is accepted and changes nothing. " +
				objectActionFollowUp,
			Annotations: actionAnnotations(true, true),
		},
		func(ctx context.Context, _ *mcp.CallToolRequest, input StopObjectInput) (*mcp.CallToolResult, ObjectActionOutput, error) {
			result, err := service.SubmitObjectAction(ctx, input.Path, core.ObjectActionStop, core.ObjectActionOptions{InterruptSyncs: input.InterruptSyncs})
			if err != nil {
				return nil, ObjectActionOutput{}, err
			}
			return nil, result, nil
		},
	)
}
