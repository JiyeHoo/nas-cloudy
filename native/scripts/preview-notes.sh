#!/usr/bin/env bash
# Says what changed in the app between two commits, for the notes of a
# preview: the titles of the commits that touch what the app is built of,
# newest first, without the numbers of their issues and pull requests.
# Nothing for versions, for the supporters of the thanks wall, or when the app
# did not change.
#
#   scripts/preview-notes.sh <from> <to>
set -euo pipefail

git log --format=%s "$1..$2" -- main.go go.mod mygo.json icon resources internal ':!internal/**/*_test.go' \
  ':!internal/app/support/supporters.json' ':!internal/app/support/avatars' |
  grep -vE '^[0-9]+\.[0-9]+\.[0-9]+$' |
  sed -E 's/( *\(#[0-9]+\))+$//; s/^/- /' || true
