#!/usr/bin/env bash
set -euo pipefail
echo "==> English-only check"
bash scripts/check-english.sh
echo "==> go vet"
go vet ./...
echo "==> go test -race -cover"
go test -race -cover ./...
echo "OK: push-gate passed."
