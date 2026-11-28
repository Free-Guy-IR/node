#!/usr/bin/env bash
set -eu
set -o pipefail

repo_root=$(cd "$(dirname "$0")/.." && pwd)
runner=$repo_root/scripts/go_test_visible.py

tmp=$(mktemp -d "${TMPDIR:-/tmp}/go-test-visible.XXXXXX")
trap 'rm -rf "$tmp"' EXIT

mkdir -p "$tmp/fixture/quiet" "$tmp/fixture/broken"
printf 'module example.com/fixture\n\ngo 1.21\n' >"$tmp/fixture/go.mod"
cat >"$tmp/fixture/fixture_test.go" <<'EOF'
package fixture

import (
	"os"
	"testing"
)

func TestPasses(t *testing.T) {}

func TestSkips(t *testing.T) {
	t.Skip("the fixture host has no such address")
}

func TestFailsOnDemand(t *testing.T) {
	if os.Getenv("FIXTURE_FAIL") == "1" {
		t.Fatal("the fixture failed on demand")
	}
}
EOF
printf 'package quiet\n\nimport "testing"\n\nfunc TestQuiet(t *testing.T) {}\n' >"$tmp/fixture/quiet/quiet_test.go"
printf 'package broken\n\nfunc broken() int { return "not an int" }\n' >"$tmp/fixture/broken/broken.go"
printf 'package broken\n\nimport "testing"\n\nfunc TestBroken(t *testing.T) { broken() }\n' >"$tmp/fixture/broken/broken_test.go"

pass=0
failed=0

case_() {
  name=$1 want=$2 want_text=$3
  shift 3
  set +e
  (cd "$tmp/fixture" && python3 -I "$runner" "$@") >"$tmp/$name.out" 2>&1
  got=$?
  set -e
  if [ "$got" = "$want" ] && grep -qF -- "$want_text" "$tmp/$name.out"; then
    printf 'ok       %-24s exit %s\n' "$name" "$got"
    pass=$((pass + 1))
  else
    printf 'FAIL     %-24s exit %s, want %s and output "%s"\n' "$name" "$got" "$want" "$want_text"
    sed 's/^/         | /' "$tmp/$name.out" | tail -8
    failed=$((failed + 1))
  fi
}

case_ skip-is-reported 0 "::warning title=Skipped patch test::example.com/fixture TestSkips: fixture_test.go:11: the fixture host has no such address" -count=1 -run 'TestPasses|TestSkips' .
case_ pass-is-quiet 0 "patch tests: 0 skipped, 0 package(s) ran no test, 0 package(s) skipped every test, go test exited 0" -count=1 -run 'TestPasses' .
case_ no-test-ran-fails 1 "::error title=No patch test ran::example.com/fixture/quiet" -count=1 -run 'TestPasses' . ./quiet/
export FIXTURE_FAIL=1
case_ failure-fails 1 "the fixture failed on demand" -count=1 -run 'TestFailsOnDemand' .
unset FIXTURE_FAIL
case_ build-failure-fails 1 "not an int" -count=1 ./broken/
case_ all-skipped-fails 1 "::error title=Every patch test skipped::example.com/fixture" -count=1 -run 'TestSkips' .
export GO_TEST_VISIBLE_ALLOW_ALL_SKIPPED="example.com/other example.com/fixture"
case_ all-skipped-allowed 0 "::warning title=Every patch test skipped::example.com/fixture" -count=1 -run 'TestSkips' .
unset GO_TEST_VISIBLE_ALLOW_ALL_SKIPPED

printf '%d passed, %d failed\n' "$pass" "$failed"
[ "$failed" = 0 ]
