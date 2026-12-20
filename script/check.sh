#!/usr/bin/env bash
# The checks every change must pass, locally, as a pre-commit hook, and in CI.
# Hook: ln -s ../../script/check.sh .git/hooks/pre-commit
set -euo pipefail
cd "$(git rev-parse --show-toplevel)"

fail() { printf '\n✗ %s\n' "$*" >&2; exit 1; }

echo "→ Privacy: no vehicle data in tracked or staged files"
raw=$(git ls-files --cached | grep -iE '\.(log|asc|blf|trc|candump|pcapng?)$|(^|/)(captures?|dumps?|Sessions)/' || true)
[[ -z "$raw" ]] || fail "Raw logs or captures are staged. Reduce them to a small redacted test fixture:
$raw"
# shortcut: a VIN made only of hex characters isn't flagged; real Toyota VINs always carry a non-hex letter.
# Test VINs end in zeros plus one digit (JTDDEM00000000001); 1M8GDM9AXKP042788 is the standard's published example.
vins=$(git grep --cached -nIowE '[A-HJ-NPR-Z0-9]{17}' -- . \
  | grep -E ':[0-9A-Z]*[G-HJ-NPR-Z][0-9A-Z]*$' \
  | grep -vE '0000[0-9]$|:1M8GDM9AXKP042788$' || true)
[[ -z "$vins" ]] || fail "These look like real VINs. Use a placeholder such as JTDDEM00000000001:
$vins"
if command -v gitleaks >/dev/null; then
  gitleaks git --staged --no-banner --redact >/dev/null 2>&1 || fail "gitleaks found a secret in the staged changes (run: gitleaks git --staged --redact)"
else
  echo "  (gitleaks not installed; skipped the secret scan)"
fi

echo "→ gofmt"
unformatted=$(gofmt -l cmd internal)
[[ -z "$unformatted" ]] || fail "Run gofmt -w on: $unformatted"

echo "→ go vet"
go vet ./...

echo "→ go test"
go test -race -count=1 ./...

echo "→ build"
./script/build_and_run.sh --build-only >/dev/null

echo "✓ All checks passed"
