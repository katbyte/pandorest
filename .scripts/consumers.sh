#!/usr/bin/env bash
# Says what a change to pandorest does to the servers built on it. Each is regenerated twice, with pandorest as it was at BASE and as
# it is in this tree, and the two are compared; the server is then vetted and its tests run on the new client. A server that worked before
# and does not now fails the run. One whose files only moved is listed, since a moved file is often what the change is for. A change the
# changelog lists under Unreleased as "Breaking" is meant to break them: what breaks is still listed, and the run passes.
#
#   BASE            what to compare with: a commit, branch or tag (HEAD, so the tree is held against the last commit)
#   CONSUMERS       the servers to check, by name ("sonarr unifi"); all of them when unset
#   CONSUMERS_DIR   where the servers are checked out, each as <name>-mcp (../mcp); one that is not there is cloned from GitHub
#   CONSUMERS_WORK  where to work, kept afterwards to look at (a temporary directory)
set -uo pipefail

root=$(cd "$(dirname "$0")/.." && pwd)
base=${BASE:-HEAD}
from=${CONSUMERS_DIR:-$root/../mcp}
work=${CONSUMERS_WORK:-$(mktemp -d)}
names=${CONSUMERS:-sonarr radarr prowlarr dockhand home-assistant abs truenas esphome embyfin forgejo technitium unifi pve pbs}
module=github.com/katbyte/pandorest
summary=${GITHUB_STEP_SUMMARY:-/dev/null}

export GOWORK=off GOFLAGS=-mod=mod

mkdir -p "$work/base"
if ! git -C "$root" archive "$base" | tar -x -C "$work/base"; then
	echo "cannot read pandorest at $base" >&2
	exit 2
fi

# regenerate <dir> <pandorest> <log>: point the server's copy at a pandorest, then import and generate
regenerate() {
	local program=./sdk/pandorest
	[ -d "$1/sdk/pandorest" ] || program=./sdk
	(cd "$1" && go mod edit -replace "$module=$2" && go run "$program" import && go run "$program" generate) >"$3" 2>&1
}

# checked <dir> <log>: vet the server and run its tests, the regenerated client's and those of the code written on it. Thousands of
# tests each with a test server of its own can use up the ports a machine hands out (a Mac's come back half a minute later), which
# is no fault of the server's: such a run is waited out and tried again
checked() {
	for _ in 1 2 3 4; do
		(cd "$1" && go vet ./... && go test ./...) >"$2" 2>&1 && return 0
		grep -q "can't assign requested address" "$2" || return 1
		sleep 45
	done

	return 1
}

meant=0
awk '/^## Unreleased/ { on = 1; next } /^## v/ { on = 0 } on && /^- \*\*Breaking/ { found = 1 } END { exit !found }' "$root/CHANGELOG.md" && meant=1

broken=0
{
	echo "### What this change does to the servers built on pandorest"
	echo
	echo "Compared with \`$base\`."
	echo
	echo "| server | result |"
	echo "| --- | --- |"
} >>"$summary"

for name in $names; do
	source=$from/$name-mcp
	if [ ! -d "$source" ]; then
		source=$work/clone/$name-mcp
		if ! git clone --quiet --depth 1 "https://github.com/katbyte/$name-mcp" "$source" 2>/dev/null || [ ! -f "$source/go.mod" ]; then
			result="not checked: no copy in $from and none to clone"
			printf '%-15s %s\n' "$name" "$result"
			echo "| $name | $result |" >>"$summary"
			continue
		fi
	fi

	before=$work/$name/before
	after=$work/$name/after
	mkdir -p "$before" "$after"
	rsync -a --delete --exclude .git --exclude .tools "$source/" "$before/"
	rsync -a --delete --exclude .git --exclude .tools "$source/" "$after/"

	regenerate "$before" "$work/base" "$work/$name/before.log"
	was=$?
	regenerate "$after" "$root" "$work/$name/after.log"
	now=$?

	if [ $now -ne 0 ] && [ $was -ne 0 ]; then
		result="does not regenerate, with or without this change: $(grep -v '^exit status' "$work/$name/after.log" | tail -1 | cut -c1-200)"
	elif [ $now -ne 0 ]; then
		result="BROKEN: no longer regenerates: $(grep -v '^exit status' "$work/$name/after.log" | tail -1 | cut -c1-200)"
		broken=$((broken + 1))
	else
		moved=$(diff -rq "$before/sdk" "$after/sdk" 2>/dev/null | grep -vc 'go\.mod\|go\.sum')
		if [ -d "$after/api-defs" ]; then
			moved=$((moved + $(diff -rq "$before/api-defs" "$after/api-defs" 2>/dev/null | grep -c '')))
		fi
		result="unchanged"
		[ "$moved" -eq 0 ] || result="$moved files moved"
		[ $was -eq 0 ] || result="regenerates now, and did not before"

		if ! checked "$after" "$work/$name/after-test.log"; then
			# the tests are held against the same tests before the change, so a server that was failing already is not blamed on it
			if [ $was -eq 0 ] && checked "$before" "$work/$name/before-test.log"; then
				result="BROKEN: $result, and its tests fail now: $(grep -m1 -e '--- FAIL' -e '^FAIL' -e 'vet:' "$work/$name/after-test.log" | cut -c1-160)"
				broken=$((broken + 1))
			else
				result="$result; its tests fail with or without this change: $(grep -m1 -e '--- FAIL' -e '^FAIL' -e 'vet:' "$work/$name/after-test.log" | cut -c1-160)"
			fi
		fi
	fi

	printf '%-15s %s\n' "$name" "$result"
	echo "| $name | ${result//|/\\|} |" >>"$summary"
done

echo
echo "The copies and logs are in $work"
if [ $broken -gt 0 ] && [ $meant -eq 1 ]; then
	echo "$broken broken by this change, which the changelog calls breaking"
	printf '\n%s broken by this change, which the changelog calls breaking.\n' "$broken" >>"$summary"
elif [ $broken -gt 0 ]; then
	echo "$broken broken by this change"
	exit 1
fi
