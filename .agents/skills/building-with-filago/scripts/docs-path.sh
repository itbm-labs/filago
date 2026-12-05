#!/usr/bin/env sh
set -eu

if [ -d "./docs" ] && [ -f "./go.mod" ] && grep -q '^module github.com/itbm-labs/filago$' ./go.mod; then
  pwd_dir=$(pwd)
  printf '%s/docs\n' "$pwd_dir"
  exit 0
fi

go list -m -f '{{.Dir}}/docs' github.com/itbm-labs/filago
