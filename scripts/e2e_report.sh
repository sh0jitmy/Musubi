#!/usr/bin/env bash
# Copyright 2026 Musubi Contributors
#
# Licensed under the Apache License, Version 2.0 (the "License");
# you may not use this file except in compliance with the License.
# You may obtain a copy of the License at
#
#     http://www.apache.org/licenses/LICENSE-2.0
#
# Unless required by applicable law or agreed to in writing, software
# distributed under the License is distributed on an "AS IS" BASIS,
# WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
# See the License for the specific language governing permissions and
# limitations under the License.
#
# Author: sh0jitmy

# E2E Test Report Generator Wrapper
# Runs Go unit + E2E tests with `go test -json`, then generates
# a sanitized, standalone HTML dashboard via generate_e2e_report.py for GitHub Pages.

set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "$0")" && pwd)"
PROJECT_ROOT="$(cd "$SCRIPT_DIR/.." && pwd)"
REPORT_DIR="${PROJECT_ROOT}/test_reports"
RAW_JSON="${REPORT_DIR}/e2e_raw.json"
HTML_REPORT="${REPORT_DIR}/index.html"
HISTORY_FILE="${REPORT_DIR}/history.json"

export E2E_REPORT_TITLE="${E2E_REPORT_TITLE:-Musubi}"

echo "============================================================"
echo "  Musubi E2E Test Report Generation"
echo "============================================================"

mkdir -p "$REPORT_DIR"

cd "$PROJECT_ROOT"

echo "==> Running Go unit & E2E tests with JSON output..."
set +e
go test -v -json -race -count=1 ./internal/... ./cmd/... 2>&1 | tee "$RAW_JSON"
TEST_EXIT=${PIPESTATUS[0]}
set -e

echo "==> Test execution completed (exit code: $TEST_EXIT)"

echo "==> Generating HTML report from test results..."
python3 "$SCRIPT_DIR/generate_e2e_report.py" "$RAW_JSON" "$HTML_REPORT" "$HISTORY_FILE"

echo ""
echo "============================================================"
echo "  Report Generated Successfully"
echo "  HTML:    $HTML_REPORT"
echo "  History: $HISTORY_FILE"
echo "============================================================"

if [ "$TEST_EXIT" -ne 0 ]; then
    echo "WARNING: Some tests failed. See report for details."
fi

exit "$TEST_EXIT"
