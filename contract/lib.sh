# The sources of om3 the scripts of this directory read. Sourced by them.

# om3_checkout REF sets om3 to a checkout of opensvc/om3 at REF, a branch, a
# release tag or a commit, target to its commit, and origin to what it was
# read from. OM3_SOURCE, a clone of om3 at hand, is read as it is instead,
# its files as they are on disk: modified tells when they are not the commit.
om3_checkout() {
	case "$1" in
	"" | -* | *[!A-Za-z0-9._/-]*) echo "unexpected om3 reference: $1" >&2; exit 1 ;;
	esac
	if [ -n "${OM3_SOURCE:-}" ]; then
		om3=$(cd "$OM3_SOURCE" && pwd)
		origin=$om3
	else
		om3=$work/om3
		origin=$1
		git init -q "$om3"
		om3_fetch "$1"
		git -C "$om3" checkout -q --detach FETCH_HEAD
	fi
	target=$(git -C "$om3" rev-parse HEAD)
	modified=$(git -C "$om3" status --porcelain --untracked-files=no)
	[ -z "$modified" ] || echo "warning: $om3 has changes its commit has not" >&2
}

om3_fetch() {
	git -C "$om3" fetch -q --depth 1 https://github.com/opensvc/om3 "$1"
}

# om3_status_fields lists the fields of the answer to GET /api/cluster/status,
# as status_fields.go does, run with the packages of the checkout.
om3_status_fields() {
	(cd "$om3" && go run "$dir/status_fields.go")
}

# api_version FILE is the version of the API a specification is of.
api_version() {
	sed -n 's/^  version: //p' "$1" | head -1
}

dir=$(cd "$(dirname "$0")" && pwd)
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
# Not every sh runs the trap above on a signal.
trap 'exit 130' INT TERM HUP
# Pinned: a release of oasdiff changes what it reports.
oasdiff=github.com/oasdiff/oasdiff@v1.35.0
