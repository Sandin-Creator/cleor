#!/usr/bin/env bash
# Cleor — annotate blueprints: highlight bathroom labels + mark fixtures (Go)
set -euo pipefail

cd "$(dirname "$0")"

# Preserve explicit env overrides (e.g. VISION_REFINE=0 ./run.sh) across .env sourcing.
preset_vision_refine="${VISION_REFINE-}"
preset_gemini_only="${GEMINI_ONLY-}"
preset_vision_provider="${VISION_PROVIDER-}"

if [[ -f .env ]]; then
    set -a
    # shellcheck disable=SC1091
    source .env
    set +a
fi

if [[ -n "$preset_vision_refine" ]]; then
    VISION_REFINE="$preset_vision_refine"
fi
if [[ -n "$preset_gemini_only" ]]; then
    GEMINI_ONLY="$preset_gemini_only"
fi
if [[ -n "$preset_vision_provider" ]]; then
    VISION_PROVIDER="$preset_vision_provider"
fi

# Resolve Go binary
if command -v go >/dev/null 2>&1; then
    GO=go
elif [[ -x "$HOME/go/pkg/mod/golang.org/toolchain@v0.0.1-go1.24.7.linux-amd64/bin/go" ]]; then
    GO="$HOME/go/pkg/mod/golang.org/toolchain@v0.0.1-go1.24.7.linux-amd64/bin/go"
else
    echo "Error: Go not found. Install Go 1.21+ or run: make setup-opencv && make build"
    exit 1
fi

# Build annotator if missing
if [[ ! -x bin/cleor-annotate ]]; then
    echo "Building cleor-annotate..."
    make build 2>/dev/null || {
        echo "Go build failed — if gocv/OpenCV error, run: make setup-opencv"
        exit 1
    }
fi

INPUT="${1:-input/test1.pdf}"
OUTPUT="${2:-output}"
PDF_DPI="${PDF_DPI:-300}"

IMAGE="$INPUT"
PDF_IMAGE=""

if [[ "$INPUT" == *.pdf ]]; then
    if ! command -v pdftoppm >/dev/null 2>&1; then
        echo "Error: pdftoppm not found (install poppler-utils)"
        exit 1
    fi
    BASENAME="$(basename "$INPUT" .pdf)"
    mkdir -p tmp
    echo "Converting PDF to image (${PDF_DPI} DPI)..."
    pdftoppm -png -r "$PDF_DPI" "$INPUT" "tmp/${BASENAME}"
    PDF_IMAGE="tmp/${BASENAME}-1.png"
    if [[ ! -f "$PDF_IMAGE" ]]; then
        echo "Error: PDF conversion failed — expected $PDF_IMAGE"
        exit 1
    fi
    IMAGE="$PDF_IMAGE"
fi

if [[ ! -f "$IMAGE" ]]; then
    echo "Error: image not found: $IMAGE"
    echo
    echo "Usage: ./run.sh [image-or-pdf-path] [output-dir]"
    exit 1
fi

VISION_PROVIDER="${VISION_PROVIDER:-none}"
VISION_MODEL="${VISION_MODEL:-}"
VISION_REFINE="${VISION_REFINE:-0}"
GEMINI_ONLY="${GEMINI_ONLY:-0}"

echo "Cleor Blueprint Annotation (Go)"
if [[ "${GEMINI_ONLY}" == "1" && "${VISION_PROVIDER}" != "none" ]]; then
    echo "  Mode:   Vision-only fixture detection (${VISION_PROVIDER})"
else
    echo "  Mode:   Template matching + OpenCV (symbol-accurate markers)"
    if [[ "${VISION_REFINE}" == "1" && "${VISION_PROVIDER}" != "none" ]]; then
        echo "          + ${VISION_PROVIDER} vision refine"
    fi
fi
echo "  Input:  $INPUT"
if [[ -n "$PDF_IMAGE" ]]; then
    echo "  Image:  $PDF_IMAGE"
fi
echo "  Output: $OUTPUT/"
echo

EXTRA_FLAGS=()
EXTRA_FLAGS+=(-o "$OUTPUT")
if [[ -n "$VISION_MODEL" ]]; then
    EXTRA_FLAGS+=(--model "$VISION_MODEL")
fi
EXTRA_FLAGS+=(--provider "$VISION_PROVIDER")
if [[ "${GEMINI_ONLY}" == "1" && "${VISION_PROVIDER}" != "none" ]]; then
    EXTRA_FLAGS+=(--gemini-only)
fi
if [[ "${GEMINI_BLUEPRINT_ONLY:-1}" == "1" ]]; then
    EXTRA_FLAGS+=(--blueprint-only)
fi
if [[ "${GEMINI_TWO_PASS:-1}" != "1" ]]; then
    EXTRA_FLAGS+=(--no-gemini-two-pass)
fi
if [[ "${VISION_REFINE:-0}" == "1" && "${GEMINI_ONLY}" != "1" && "${VISION_PROVIDER}" != "none" ]]; then
    EXTRA_FLAGS+=(--vision-refine)
fi

./bin/cleor-annotate "${EXTRA_FLAGS[@]}" "$IMAGE"

echo
echo "Done. Open these files:"
echo "  $OUTPUT/annotated_blueprint.png"
echo "  $OUTPUT/annotations.json"
