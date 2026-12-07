#!/bin/sh
# Checks commit subjects against the rule the release number is read from
# (CONTRIBUTING.md, "Commit messages"):
#
#   <type>[(<scope>)][!]: <description>
#
#   scripts/check-commits.sh <revision range>   every commit in the range
#   scripts/check-commits.sh --file <path>      a message file (commit-msg hook)
set -eu

types='feat|fix|perf|refactor|docs|test|build|ci|chore|revert'
pattern="^($types)(\\([a-z0-9-]+\\))?!?: [^ ]"
# Git writes these subjects itself when it merges or reverts.
generated='^(Merge |Revert ")'

valid() {
	printf '%s\n' "$1" | grep -Eq "$pattern|$generated"
}

explain() {
	echo "Use <type>[(<scope>)][!]: <description>, where type is one of" >&2
	echo "$types" | tr '|' ' ' >&2
	echo "For example: fix(runner): keep the log of a canceled test" >&2
}

case "${1:-}" in
--file)
	[ $# -eq 2 ] || { echo "usage: check-commits.sh --file <path>" >&2; exit 2; }
	subject="$(grep -v '^#' "$2" | sed -n '/[^[:space:]]/{p;q;}')"
	if ! valid "$subject"; then
		echo "commit message: \"$subject\" does not follow the commit rule." >&2
		explain
		exit 1
	fi
	;;
"" | -*)
	echo "usage: check-commits.sh <revision range> | --file <path>" >&2
	exit 2
	;;
*)
	bad=0
	for sha in $(git rev-list "$1"); do
		subject="$(git log -1 --format=%s "$sha")"
		if ! valid "$subject"; then
			echo "$(git rev-parse --short "$sha") \"$subject\" does not follow the commit rule." >&2
			bad=1
		fi
	done
	if [ "$bad" -ne 0 ]; then
		explain
		exit 1
	fi
	;;
esac
