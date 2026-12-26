#!/usr/bin/env bash
# Prints the tag of the next patch release, or nothing when none is due.
#
# A patch release is due when, since the last version tag, the content of the
# image changed only through its dependencies. As soon as the code itself has
# changed, a person decides about the version and sets the tag.
set -euo pipefail

last="$(git describe --tags --abbrev=0 --match 'v[0-9]*.[0-9]*.[0-9]*')"

# Everything that ends up in the image. Docs, CI and tests do not.
changed="$(git diff --name-only "$last" HEAD -- \
  cmd internal go.mod go.sum Dockerfile .dockerignore ':!*_test.go')"

if [ -z "$changed" ]; then
  echo "The image has not changed since $last." >&2
  exit 0
fi

code="$(grep -vxE 'go\.mod|go\.sum|Dockerfile' <<<"$changed" || true)"
if [ -n "$code" ]; then
  echo "The code has changed since $last, the next version is set by hand:" >&2
  echo "$code" >&2
  exit 0
fi

if [[ ! "$last" =~ ^v([0-9]+)\.([0-9]+)\.([0-9]+)$ ]]; then
  echo "The last tag $last is not a plain version." >&2
  exit 1
fi
echo "v${BASH_REMATCH[1]}.${BASH_REMATCH[2]}.$((10#${BASH_REMATCH[3]} + 1))"
