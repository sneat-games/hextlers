#!/usr/bin/env bash
# Run every check from a trusted checkout.
set -euo pipefail
cd "$(dirname "$0")/.."
export HEXTLERS_REQUIRE_PROGRESS=1
if [[ "$(go env GOVERSION)" != go1.27.3 ]]; then echo "Use Go 1.27.3" >&2; exit 1; fi
if [[ "$(lean --version)" != "Lean (version 4.36.0, "* ]]; then echo "Use Lean 4.36.0" >&2; exit 1; fi
python3 -B scripts/layout.py
specscore spec lint --severity warning
specscore code deps --check
python3 -B scripts/extensions.py
python3 -B scripts/extensions_test.py
if [[ "${GITHUB_ACTIONS:-}" == true ]]; then python3 -B scripts/extensions.py --upstream; fi
go mod tidy -diff
go mod verify
files=$(gofmt -l cmd engine match packs spec)
if [[ -n "$files" ]]; then echo "Run gofmt on $files" >&2; exit 1; fi
go vet ./...
coverage_dir=$(mktemp -d)
trap 'rm -rf -- "$coverage_dir"' EXIT
go test -count=1 -covermode=atomic -coverpkg=./... -coverprofile="$coverage_dir/statements.out" ./...
# Inspect the raw counters. A rounded 100.0% can still conceal missed statements.
awk '
  NR == 1 { if ($0 != "mode: atomic") invalid = 1; next }
  NF != 3 || $2 !~ /^[0-9]+$/ || $3 !~ /^[0-9]+$/ { invalid = 1; next }
  {
    if ($1 in size && size[$1] != $2) invalid = 1
    size[$1] = $2
    if ($3 > 0) hit[$1] = 1
  }
  END {
    for (block in size) {
      statements += size[block]
      if (size[block] > 0 && !(block in hit)) {
        print "Uncovered statements:", block > "/dev/stderr"
        missed += size[block]
      }
    }
    if (invalid || statements == 0) { print "Missing or invalid Go coverage data" > "/dev/stderr"; exit 1 }
    if (missed) { print missed " of " statements " Go statements uncovered" > "/dev/stderr"; exit 1 }
    print "Go statement coverage: 100% (" statements " of " statements ")"
  }
' "$coverage_dir/statements.out"
go run ./cmd/hextler --packs=standard,cities-and-knights,conquestor,farm,iron-world,storm-ports validate all
