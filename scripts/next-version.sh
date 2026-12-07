#!/bin/sh
# Prints the next release tag, read from the commits since the last release
# (CONTRIBUTING.md, "Commit messages"), or nothing when none of them needs a
# release.
#
#   breaking change (type! or a BREAKING CHANGE: footer)  major; minor before 1.0
#   feat                                                  minor
#   fix, perf                                             patch
#   anything else                                         no release
set -eu

last="$(git tag --list 'v*' --sort=-v:refname | grep -E '^v[0-9]+\.[0-9]+\.[0-9]+$' | head -n 1 || true)"
if [ -z "$last" ]; then
	# The first release starts the numbering.
	if git rev-parse -q --verify HEAD >/dev/null; then
		echo v0.1.0
	fi
	exit 0
fi

# 0 none, 1 patch, 2 minor, 3 breaking
level=0
for sha in $(git rev-list --no-merges "$last..HEAD"); do
	subject="$(git log -1 --format=%s "$sha")"
	if printf '%s\n' "$subject" | grep -Eq '^[a-z]+(\([a-z0-9-]+\))?!: ' ||
		git log -1 --format=%b "$sha" | grep -Eq '^BREAKING[ -]CHANGE: '; then
		level=3
		break
	fi
	case "$subject" in
	feat:* | feat\(*) [ "$level" -ge 2 ] || level=2 ;;
	fix:* | fix\(* | perf:* | perf\(*) [ "$level" -ge 1 ] || level=1 ;;
	esac
done

IFS=. read -r major minor patch <<VERSION
${last#v}
VERSION
case "$level" in
0) exit 0 ;;
1) patch=$((patch + 1)) ;;
2) minor=$((minor + 1)) patch=0 ;;
3)
	if [ "$major" -eq 0 ]; then
		minor=$((minor + 1)) patch=0
	else
		major=$((major + 1)) minor=0 patch=0
	fi
	;;
esac
echo "v$major.$minor.$patch"
