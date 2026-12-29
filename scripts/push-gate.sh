#!/usr/bin/env bash
set -euo pipefail
echo "==> English-only check"
bash scripts/check-english.sh
echo "==> go vet"
go vet ./...
echo "==> go test -race -cover"
go test -race -cover ./...
echo "==> pkg/cms coverage gate (>= 85%)"
COV=$(go test -cover ./pkg/cms | awk '{for (i=1;i<=NF;i++) if ($i=="coverage:") {gsub("%","",$(i+1)); print $(i+1)}}')
echo "pkg/cms coverage: ${COV}%"
awk -v v="$COV" 'BEGIN { exit (v+0 >= 85.0) ? 0 : 1 }' || {
  echo "FAIL: pkg/cms coverage ${COV}% < 85.0%"
  exit 1
}
echo "OK: push-gate passed."
