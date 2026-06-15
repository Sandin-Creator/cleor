#!/usr/bin/env bash
# Cleor automated test suite
set -euo pipefail

cd "$(dirname "$0")"
ROOT="$(pwd)"

PASS=0
FAIL=0

pass() { echo "  PASS: $1"; PASS=$((PASS + 1)); }
fail() { echo "  FAIL: $1"; FAIL=$((FAIL + 1)); }

echo "============================================"
echo " Cleor Pipeline Test"
echo "============================================"
echo

# --- Prerequisites ---
echo "[1/5] Checking prerequisites..."

if [[ -x bin/cleor-annotate ]] || command -v go >/dev/null 2>&1; then
    pass "Go annotator available"
else
    fail "Go/cleor-annotate not found — run: make build"
fi

if command -v tesseract >/dev/null 2>&1; then
    pass "tesseract found"
else
    fail "tesseract not found"
fi

if tesseract --list-langs 2>&1 | grep -q "fin" && tesseract --list-langs 2>&1 | grep -q "eng"; then
    pass "tesseract fin+eng languages available"
else
    fail "tesseract missing fin or eng language pack"
fi

if command -v pdftoppm >/dev/null 2>&1; then
    pass "pdftoppm found"
else
    fail "pdftoppm not found (install poppler-utils)"
fi

if [[ -f "input/test1.pdf" ]]; then
    pass "test PDF input/test1.pdf exists"
else
    fail "test PDF input/test1.pdf missing"
fi

if [[ -f "input/test2.pdf" ]]; then
    pass "test PDF input/test2.pdf exists"
else
    fail "test PDF input/test2.pdf missing"
fi

echo

# --- Run annotation pipeline ---
echo "[2/5] Running blueprint annotation on test1.pdf..."

if ./run.sh input/test1.pdf output/test1; then
    pass "cleor-annotate test1 completed"
else
    fail "cleor-annotate test1 failed"
    echo
    echo "RESULT: $PASS passed, $FAIL failed"
    exit 1
fi

echo

echo "[3/5] Running blueprint annotation on test2.pdf..."

if ./run.sh input/test2.pdf output/test2; then
    pass "cleor-annotate test2 completed"
else
    fail "cleor-annotate test2 failed"
    echo
    echo "RESULT: $PASS passed, $FAIL failed"
    exit 1
fi

echo

# --- Verify outputs ---
echo "[4/5] Verifying outputs..."

check_file() {
    if [[ -f "$1" ]]; then
        pass "$1 exists ($(du -h "$1" | cut -f1))"
    else
        fail "$1 missing"
    fi
}

check_file "output/test1/annotated_blueprint.png"
check_file "output/test1/annotations.json"
check_file "output/test2/annotated_blueprint.png"
check_file "output/test2/annotations.json"

echo

# --- Validate metadata ---
echo "[5/5] Validating annotation metadata..."

GO=go
if ! command -v go >/dev/null 2>&1; then
    if [[ -x "$HOME/go/pkg/mod/golang.org/toolchain@v0.0.1-go1.24.7.linux-amd64/bin/go" ]]; then
        GO="$HOME/go/pkg/mod/golang.org/toolchain@v0.0.1-go1.24.7.linux-amd64/bin/go"
    fi
fi

if "$GO" run ./cmd/cleor-validate output/test1/annotations.json; then
    pass "test1 fixture counts match ground truth"
else
    fail "test1 fixture counts validation"
fi

if "$GO" run ./cmd/cleor-validate output/test2/annotations.json; then
    pass "test2 fixture counts match ground truth"
else
    fail "test2 fixture counts validation"
fi

echo
echo "============================================"
echo " RESULT: $PASS passed, $FAIL failed"
echo "============================================"
echo
echo "Outputs:"
echo "  test1 annotated: $ROOT/output/test1/annotated_blueprint.png"
echo "  test1 metadata:  $ROOT/output/test1/annotations.json"
echo "  test2 annotated: $ROOT/output/test2/annotated_blueprint.png"
echo "  test2 metadata:  $ROOT/output/test2/annotations.json"
echo

if [[ $FAIL -gt 0 ]]; then
    exit 1
fi

echo "All tests passed."
