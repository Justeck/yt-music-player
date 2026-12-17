#!/bin/sh
# Version math and stamping for the custom release channel (our fork's own
# updates feed, see docs/fork-maintenance.md).
#
#   scripts/custom-release.sh version   print the next custom version
#   scripts/custom-release.sh stamp     bump mygo.json and roll the
#                                       CHANGELOG's Unreleased section into a
#                                       new version section, printing the
#                                       version it stamped
#
# The next version is one patch above the higher of: the version in
# mygo.json (which tracks upstream after a sync) and the highest existing
# custom-vX.Y.Z release on this repo. `version` lists releases via the gh
# CLI, so it needs to run where gh is authenticated (CI, or a logged-in dev).
set -eu

cd "$(dirname "$0")/.."

bump() { printf '%s\n' "$1" | awk -F. '{ printf "%s.%s.%d\n", $1, $2, $3 + 1 }'; }

next_version() {
	base=$(jq -r .version mygo.json)
	latest=$(gh release list --limit 100 --json tagName --jq '.[].tagName' 2>/dev/null |
		sed -n 's|^custom-v\([0-9][0-9.]*\)$|\1|p' | sort -V | tail -1 || true)
	candidate=$(bump "$base")
	if [ -n "$latest" ]; then
		top=$(printf '%s\n%s\n' "$candidate" "$latest" | sort -V | tail -1)
		[ "$top" = "$candidate" ] || candidate=$(bump "$top")
	fi
	printf '%s\n' "$candidate"
}

stamp_changelog() {
	ver=$1
	base=$2
	date=$(date +%Y-%m-%d)
	awk -v ver="$ver" -v date="$date" -v base="$base" '
		/^## \[Unreleased\]$/ { print; print ""; inunrel = 1; next }
		inunrel && /^## / {
			emit(); print; inunrel = 0; next
		}
		inunrel { body = body $0 "\n"; next }
		{ print }
		END { if (inunrel) emit() }
		function emit(  b) {
			b = body
			gsub(/[[:space:]]/, "", b)
			if (b == "") body = "\n- Custom build of upstream " base ".\n"
			printf "## [%s] - %s\n%s", ver, date, body
		}
	' CHANGELOG.md >CHANGELOG.md.new && mv CHANGELOG.md.new CHANGELOG.md
}

cmd=${1:-version}
case $cmd in
version)
	next_version
	;;
stamp)
	base=$(jq -r .version mygo.json)
	ver=$(next_version)
	jq --arg v "$ver" '.version = $v' mygo.json >mygo.json.new && mv mygo.json.new mygo.json
	stamp_changelog "$ver" "$base"
	printf '%s\n' "$ver"
	;;
*)
	sed -n '2,16s/^# \{0,1\}//p' "$0" >&2
	exit 2
	;;
esac