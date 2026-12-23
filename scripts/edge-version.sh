#!/bin/sh
# Prints the version of an edge build of HEAD: the release the commits lead
# to (next-version.sh) and the number of commits since the last one, for
# example v0.2.0-edge.4. Prints nothing when nothing needs a release.
#
# Commits on main only add up, so a later build is always the newer version,
# and the release itself comes after all of its edge builds.
set -eu

next="$("$(dirname "$0")/next-version.sh")"
if [ -z "$next" ]; then
	exit 0
fi
last="$(git tag --list 'v*' --sort=-v:refname | grep -E '^v[0-9]+\.[0-9]+\.[0-9]+$' | head -n 1 || true)"
echo "$next-edge.$(git rev-list --count "${last:+$last..}HEAD")"
