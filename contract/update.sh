#!/bin/sh
# Takes the API of opensvc/om3 at REF as the one this MCP follows: writes
# om3-api.yaml, om3-api.ref and cluster-status.txt. The tests of internal/core
# then write what the core uses of it.
#
#   contract/update.sh [REF]                 REF defaults to main
#   OM3_SOURCE=directory contract/update.sh  reads a local clone of om3 instead
set -eu
. "$(dirname "$0")/lib.sh"

om3_checkout "${1:-main}"
if [ -n "$modified" ]; then
	echo "om3-api.ref would name a commit these files are not of" >&2
	exit 1
fi
om3_status_fields > "$work/status"
cp "$work/status" "$dir/cluster-status.txt"
cp "$om3/daemon/api/api.yaml" "$dir/om3-api.yaml"
echo "$target" > "$dir/om3-api.ref"
echo "contract: API $(api_version "$dir/om3-api.yaml") at $target; now run OM3MCP_UPDATE_ROUTES=1 go test ./internal/core/"
