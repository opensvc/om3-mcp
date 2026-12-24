#!/bin/sh
# Keeps one issue of OWNER/REPO telling the news of om3, FILE being what
# news.sh prints: opens it, updates it when they change, and closes it when
# there are none, which the caller says rather than an empty file.
#
#   contract/issue.sh OWNER/REPO some FILE
#   contract/issue.sh OWNER/REPO none
set -eu

repo=$1
state=$2
title="om3 has what this MCP does not follow yet"
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
trap 'exit 130' INT TERM HUP

case "$state" in
none) ;;
some)
	if [ ! -s "$3" ]; then
		echo "the news are missing" >&2
		exit 1
	fi
	# The text is the one of om3: it names nobody here, and is bounded, an
	# issue holding 65536 characters.
	sed 's/@/@\&#8203;/g' "$3" > "$work/news"
	if [ "$(wc -c < "$work/news")" -gt 60000 ]; then
		head -c 60000 "$work/news" | sed '$d' > "$work/body"
		printf '\nCut here: `contract/news.sh` prints the whole.\n' >> "$work/body"
	else
		cp "$work/news" "$work/body"
	fi
	;;
*)
	echo "unexpected state of the news: $state" >&2
	exit 1
	;;
esac

# The issue of this workflow only, never one of the same title by somebody.
# --app github-actions would not find it. Each answer of gh goes in a file: a
# failure within a pipe would read as no issue, and open another.
gh issue list -R "$repo" --state open --author 'github-actions[bot]' --limit 100 --json number,title > "$work/issues"
number=$(jq -r --arg title "$title" '[.[] | select(.title == $title) | .number] | first // empty' "$work/issues")
if [ "$state" = none ]; then
	if [ -n "$number" ]; then
		gh issue close "$number" -R "$repo" --comment "The contract follows om3: nothing is left to look at."
	fi
elif [ -z "$number" ]; then
	gh issue create -R "$repo" --title "$title" --body-file "$work/body"
else
	gh issue view "$number" -R "$repo" --json body --jq .body > "$work/answer"
	tr -d '\r' < "$work/answer" > "$work/current"
	# The one line gh ends its output with is not of the body.
	if [ "$(cat "$work/current")" != "$(cat "$work/body")" ]; then
		gh issue edit "$number" -R "$repo" --body-file "$work/body"
	fi
fi
