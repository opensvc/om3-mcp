#!/bin/sh
# Checks the API of a daemon against the contract of this MCP, at REF of
# opensvc/om3, a branch or a release tag:
#
# - the operations of routes.txt, as om3-api.yaml describes them: fails on a
#   change oasdiff calls breaking for a client of one of them, method and path:
#   an operation gone, a parameter required, a response of another shape. A
#   change of another method of a path in use is not one of them;
# - the fields of the cluster status the core reads, cluster-status-used.txt,
#   that no API describes: fails on one gone, renamed, or of another type.
#
#   contract/check.sh [REF]                 REF defaults to main
#   OM3_SOURCE=directory contract/check.sh  checks a local clone of om3 instead
set -eu
. "$(dirname "$0")/lib.sh"

om3_checkout "${1:-main}"
api=$om3/daemon/api/api.yaml
echo "contract: $(api_version "$dir/om3-api.yaml") at $(cat "$dir/om3-api.ref"), against $(api_version "$api") at $origin, $target"

# The paths the MCP uses, as one pattern, their braces and dots literal: the
# operations of other paths are left out of the comparison.
paths=$(cut -d' ' -f2 "$dir/routes.txt" | sort -u | sed 's/[][\.*^$(){}?+|]/\\&/g' | paste -sd'|' -)
go run "$oasdiff" breaking "$dir/om3-api.yaml" "$api" --match-path "^($paths)\$" --format json > "$work/changes.json"
# The errors on the operations in use, method and path.
jq -r --rawfile routes "$dir/routes.txt" '
	($routes | split("\n") | map(select(length > 0))) as $used
	| (. // [])[] | select(.level >= 3) | select((.operation + " " + .path) as $op | $used | index($op))
	| "\(.operation) \(.path): [\(.id)] \(.text)"' "$work/changes.json" > "$work/broken"

om3_status_fields > "$work/status"
LC_ALL=C sort "$work/status" > "$work/status.sorted"
# Each step in a file: a failure within a pipe would read as no field gone.
LC_ALL=C sort "$dir/cluster-status-used.txt" > "$work/status.used"
LC_ALL=C comm -23 "$work/status.used" "$work/status.sorted" > "$work/status.gone"
sed 's/\(.*\) \(.*\)/GET \/api\/cluster\/status: the field \1, read as \2, is gone or of another type/' "$work/status.gone" >> "$work/broken"

if [ ! -s "$work/broken" ]; then
	echo "no breaking change on the operations and the fields this MCP uses"
	exit 0
fi
cat "$work/broken"
exit 1
