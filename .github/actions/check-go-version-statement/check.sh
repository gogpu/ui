#!/usr/bin/env bash
# Go-version statement parity check, called by action.yml (the standard: references/versions.md §1).
# go.mod's `go` line is the source of truth; the README carries exactly one line
#   **Requirements:** Go <V> or newer
# with V = the go line, a trailing .0 normalised away (go 1.27.0 -> 1.27; a program's go 1.27.4
# stays 1.27.4), no other Go-version claim, and no static Go-version badge.
# Fail closed: a missing go line or README line, a duplicate or a second claim exits non-zero.
# Usage: check.sh [repo-root]   (default: the current directory)
set -euo pipefail
{
root="${1:-.}"
if [ ! -d "$root" ]; then echo "check-go-version: no such directory: $root"; exit 2; fi
cd "$root"

if [ ! -f go.mod ]; then echo "check-go-version: go.mod not found"; exit 1; fi
v="$(sed -nE 's/^go[[:space:]]+([^[:space:]]+).*/\1/p' go.mod | head -1 || true)"
if [ -z "$v" ]; then echo "check-go-version: go.mod has no go directive"; exit 1; fi
v="${v%.0}"

want="**Requirements:** Go $v or newer"
if [ ! -f README.md ]; then echo "check-go-version: README.md not found"; exit 1; fi

found="$(grep -cxF -- "$want" README.md || true)"
if [ "$found" -ne 1 ]; then
  echo "check-go-version: README.md must contain exactly one line: $want (found $found)"
  exit 1
fi

other="$(grep -nvxF -- "$want" README.md | grep -iE '(^|[^[:alnum:]_])go[[:space:]]+1\.[0-9]' || true)"
if [ -n "$other" ]; then
  echo "check-go-version: README.md states Go versions outside the canonical line:"
  echo "$other"
  exit 1
fi

badge="$(grep -inE 'shields\.io/badge/go-' README.md || true)"
if [ -n "$badge" ]; then
  echo "check-go-version: README.md has a static Go-version badge:"
  echo "$badge"
  exit 1
fi

echo "check-go-version: OK - $want"
}
