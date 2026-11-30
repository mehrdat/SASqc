#!/usr/bin/env bash
# test_sasqc.sh - tests for sasqc.sh.
#
# Each test runs sasqc.sh and compares what it prints (and the HTML report)
# with a saved "expected" file in testdata/expected/.
# The expected files were made by the Go version of sasqc, so these tests
# also prove that the bash version gives the same results.
#
# Run:            bash bash/test_sasqc.sh
# Remake expected files (only after a deliberate change):
#                 bash bash/test_sasqc.sh --update

# set -u stops on unset variables.
set -u
export LC_ALL=C

# Folders used by the tests.
# ${BASH_SOURCE[0]} is the path of this test file; dirname takes its folder.
TEST_DIR=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)
REPO_DIR=$(dirname "$TEST_DIR")
SCRIPT="$TEST_DIR/sasqc.sh"
EXPECTED="$TEST_DIR/testdata/expected"

# --update writes new expected files instead of comparing.
UPDATE=0
if [ "${1:-}" = "--update" ]; then UPDATE=1; fi

# Count the results.
PASSED=0
FAILED=0

# check compares actual text with an expected file and prints ok / FAIL.
#   $1 = test name, $2 = expected file, $3 = actual text
check() {
  local name=$1 file=$2 actual=$3
  if [ "$UPDATE" -eq 1 ]; then
    printf '%s\n' "$actual" > "$file"
    echo "updated  $name"
    return
  fi
  # diff shows the lines that differ; it returns 0 when there are none.
  if diff -u "$file" <(printf '%s\n' "$actual") > /dev/null; then
    PASSED=$((PASSED + 1))
    echo "ok       $name"
  else
    FAILED=$((FAILED + 1))
    echo "FAIL     $name"
    diff -u "$file" <(printf '%s\n' "$actual") | head -20
  fi
}

# check_value compares an actual value with the expected value.
#   $1 = test name, $2 = expected value, $3 = actual value
check_value() {
  if [ "$2" = "$3" ]; then
    PASSED=$((PASSED + 1))
    echo "ok       $1"
  else
    FAILED=$((FAILED + 1))
    echo "FAIL     $1"
    echo "  expected: $2"
    echo "  actual:   $3"
  fi
}

# normalize_report removes the lines that change on every run
# (the date and the folder path).
normalize_report() {
  # grep -v keeps only the lines that do NOT match.
  grep -v '<div class="meta">' "$1"
}

# ------------------------------------------------------------
# Test 1: one log at a time -> screen summary and exit code.
# ------------------------------------------------------------
for log in "$REPO_DIR"/testlogs/*.log "$REPO_DIR"/bash/testdata/edge/*.log "$REPO_DIR"/bash/testdata/edge/*.LOG; do
  # basename keeps only the file name, e.g. "02_error.log".
  name=$(basename "$log")
  # cd so the printed file name is short and the same on every machine.
  actual=$(cd "$(dirname "$log")" && "$SCRIPT" "$name"; echo "exit $?")
  check "file $name" "$EXPECTED/file_$name.txt" "$actual"
done

# ------------------------------------------------------------
# Test 2: a whole folder -> screen lines, exit code, HTML report.
# The folder is copied first, so the test never writes into the repo.
# ------------------------------------------------------------
for folder in testlogs edge; do
  # mktemp -d makes a new empty folder for this test.
  work=$(mktemp -d)
  if [ "$folder" = "testlogs" ]; then
    cp "$REPO_DIR"/testlogs/*.log "$work/"
  else
    cp -R "$REPO_DIR"/bash/testdata/edge/. "$work/"
  fi

  actual=$(cd "$work" && "$SCRIPT" . ; echo "exit $?")
  check "folder $folder (screen)" "$EXPECTED/folder_$folder.txt" "$actual"
  check "folder $folder (report)" "$EXPECTED/folder_$folder.html" "$(normalize_report "$work/qc_report.html")"

  # rm -rf deletes the test folder again.
  rm -rf "$work"
done

# ------------------------------------------------------------
# Test 3: wrong arguments and missing files give exit code 1.
# ------------------------------------------------------------
"$SCRIPT" > /dev/null; code=$?
check_value "no arguments -> exit 1" "1" "$code"
"$SCRIPT" /no/such/file.log > /dev/null; code=$?
check_value "missing file -> exit 1" "1" "$code"

# ------------------------------------------------------------
# Test 4: the script must not use the network or risky commands.
# ------------------------------------------------------------
# grep -E searches with a pattern; -w matches whole words only.
risky=$(grep -nEw 'curl|wget|nc|ncat|ssh|scp|telnet|eval|sudo|mktemp' "$SCRIPT" | grep -v '^[0-9]*: *#'; grep -n '/dev/tcp\|/dev/udp' "$SCRIPT" | grep -v '^[0-9]*: *#')
check_value "no network or risky commands" "" "$risky"

# Final result: exit 1 when any test failed.
echo
echo "$PASSED passed, $FAILED failed"
if [ "$FAILED" -gt 0 ]; then exit 1; fi
exit 0
