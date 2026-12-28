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
go test -count=1 ./...
go run ./cmd/hextler --packs=standard,cities-and-knights,conquestor,farm,iron-world validate all
