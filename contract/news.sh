#!/bin/sh
# Tells, in Markdown, what om3 has at REF that the contract of this MCP does
# not have yet, for its maintainers to choose what to follow: nothing of it
# breaks the MCP, which check.sh tells. Prints nothing when there is nothing.
#
#   contract/news.sh [REF]                 REF defaults to main
#   OM3_SOURCE=directory contract/news.sh  reads a local clone of om3 instead,
#                                          holding the commit of om3-api.ref
set -eu
. "$(dirname "$0")/lib.sh"

om3_checkout "${1:-main}"
followed=$(cat "$dir/om3-api.ref")

go run "$oasdiff" changelog "$dir/om3-api.yaml" "$om3/daemon/api/api.yaml" --format json > "$work/changes.json"
# A field shows once for each variant of the object holding it, and a code of
# error for each operation: one line for each change, its operations below,
# what is withdrawn before what is added.
jq -r --rawfile routes "$dir/routes.txt" '
	($routes | split("\n") | map(select(length > 0))) as $used
	| [(. // [])[] | select(.level < 3) | .op = .operation + " " + .path | select(.op as $op | $used | index($op))
		| .text |= (gsub("(any|all|one)Of\\[[^]]*\\]/"; "") | gsub("additionalProperties/"; "*/") | gsub("items/"; ""))]
	| group_by(.text) | sort_by(if .[0].level == 2 or (.[0].id | contains("removed")) then 0 else 1 end)[]
	| "- \(.[0].text)", (map(.op) | unique | (.[:5][] | "  - `\(.)`"), (if length > 5 then "  - and \(length - 5) more" else empty end))
' "$work/changes.json" > "$work/used"
jq -r '[(. // [])[] | select(.id == "endpoint-added") | "- `\(.operation) \(.path)`"] | unique[]' "$work/changes.json" > "$work/operations"

# Written before it is sorted, for a failure not to be read as no field.
om3_status_fields > "$work/status"
LC_ALL=C sort -o "$work/status" "$work/status"
LC_ALL=C sort "$dir/cluster-status.txt" > "$work/status.followed"
{
	LC_ALL=C comm -23 "$work/status.followed" "$work/status" | sed 's/\(.*\) \(.*\)/- gone: `\1`, \2/'
	LC_ALL=C comm -13 "$work/status.followed" "$work/status" | sed 's/\(.*\) \(.*\)/- new: `\1`, \2/'
} > "$work/fields"

# titles CHANGELOG writes the titles of its entries, the bold text opening
# each, or the whole entry when it does not close: a change of behavior shows
# in no description of the API.
titles() {
	awk 'function flush() { if (open) print "- " substr(entry, 5); open = 0 }
		/^\* \*\*/ { flush(); entry = ""; open = 1 }
		/^$/ { flush() }
		open { line = $0; sub(/^ +/, "", line); entry = entry (entry == "" ? "" : " ") line
			end = index(substr(entry, 5), "**")
			if (end > 0) { print "- " substr(entry, 5, end - 1); open = 0 } }
		END { flush() }' "$1" > "$work/titles"
	LC_ALL=C sort -u "$work/titles"
}
: > "$work/changelog"
if [ "$followed" != "$target" ]; then
	[ -n "${OM3_SOURCE:-}" ] || om3_fetch "$followed"
	git -C "$om3" show "$followed:CHANGELOG.md" > "$work/changelog.followed"
	titles "$work/changelog.followed" > "$work/titles.followed"
	titles "$om3/CHANGELOG.md" > "$work/titles.target"
	if [ -s "$work/titles.followed" ] && [ ! -s "$work/titles.target" ]; then
		echo "no entry read in the changelog of om3: is it written otherwise?" >&2
		exit 1
	fi
	LC_ALL=C comm -13 "$work/titles.followed" "$work/titles.target" > "$work/changelog"
fi

section() {
	[ -s "$work/$1" ] || return 0
	printf '\n### %s\n\n' "$2"
	cat "$work/$1"
}
{
	section used "On the operations this MCP uses"
	section fields "In the cluster status, which the API does not describe"
	section operations "New operations"
	section changelog "In the changelog of om3"
} > "$work/news"
[ -s "$work/news" ] || exit 0
echo "om3 at \`$origin\`, API $(api_version "$om3/daemon/api/api.yaml"), \`$target\`, against the one this MCP follows, API $(api_version "$dir/om3-api.yaml"), \`$followed\`. Once each is followed or left out, \`contract/update.sh\` takes om3 as the new reference."
cat "$work/news"
