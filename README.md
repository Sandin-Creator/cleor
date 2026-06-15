# Cleor

Cleor is a **blueprint review and verification platform** for Finnish architectural floor plans. It uses OCR and OpenCV template matching to detect bathroom labels (WC, KPH, room codes) and fixtures (toilet, sink, urinal), then provides a **Review Center** where quantity surveyors verify, correct, and approve every room before export.

The system has two layers:

1. **Detection pipeline** (Go) — automated first draft: OCR → labels → fixtures → `annotations.json`
2. **Review Center** (Go server + web UI) — the main product: human review → approval → määräluettelo export

Exports always use **user-approved counts**, never raw AI results.

## Quick start

### Review Center (recommended)

```bash
make build
./review/serve.sh
# Open http://localhost:8080/review/
```

1. Click **+ Uusi projekti**, enter a name, upload a PDF or PNG blueprint
2. Cleor runs detection automatically (OCR → bathrooms → fixtures → review data)
3. Review each room, adjust markers, and **Hyväksy** when correct
4. Export **Raportti** (HTML määräluettelo), **Excel** (CSV), or **PDF** (annotated PNG) when all rooms are approved

### CLI detection only

```bash
make build
./run.sh input/test1.pdf output/test1
```

Outputs:

- `output/test1/annotated_blueprint.png` — labeled blueprint with fixture markers
- `output/test1/annotations.json` — counts, room IDs, fixture positions

Regression tests:

```bash
./test.sh
```

## System overview

```mermaid
flowchart TB
    subgraph input [Input]
        PDF[PDF or PNG blueprint]
    end

    subgraph detection [Detection pipeline - Go]
        OCR[Tesseract OCR]
        Labels[Bathroom label pairing]
        Fixtures[Template matching]
        Ann[annotations.json]
        OCR --> Labels --> Fixtures --> Ann
    end

    subgraph server [Review server - cleor-review]
        API[HTTP API /api/projects]
        Proc[Project processor]
        Store[(projects/project_NNN/)]
        Proc --> Ann
        Proc --> Rev[review.json]
        API --> Store
        Proc --> Store
    end

    subgraph ui [Review Center - review/]
        Browser[Browser UI]
        Browser -->|REST| API
        Browser -->|load blueprint| Store
    end

    PDF --> Proc
    Ann --> Rev
    Rev --> Browser
    Browser -->|approved export| Export[Raportti / Excel / PDF]
```

| Layer | Entry point | Output |
|-------|-------------|--------|
| Detection | `run.sh` / `cleor-annotate` | `annotations.json`, annotated PNG |
| Review server | `review/serve.sh` / `cleor-review` | `review.json`, synced project state |
| Review UI | `http://localhost:8080/review/` | Approved määräluettelo, exports |

## Prerequisites

- Go 1.21+ (project uses Go 1.24.7)
- OpenCV (for `gocv`) — on first build failure: `make setup-opencv`
- Tesseract with **fin** and **eng** language packs
- `pdftoppm` (poppler-utils) for PDF input
- Modern browser for the Review Center UI

## How detection works

```mermaid
flowchart TD
    A[PDF or PNG input] --> B[run.sh / cleor-annotate]
    B --> C[pdftoppm 300 DPI if PDF]
    C --> D[OCR: Tesseract fin+eng]
    D --> E[Find bathroom labels]
    E --> F[Filter + build highlights]
    F --> G{Fixture mode?}
    G -->|default| H[TemplatePipeline]
    G -->|GEMINI_ONLY=1| I[Vision API only]
    G -->|VISION_REFINE=1| J[Template + vision refine]
    H --> K[Refine + Audit + Sanitize]
    I --> K
    J --> K
    K --> L[Assign fixtures to rooms]
    L --> M[annotated_blueprint.png]
    L --> N[annotations.json]
```

**Main entry:** `run.sh` → `bin/cleor-annotate` → `internal/annotate/pipeline.go`

### 1. OCR (`internal/ocr/tesseract.go`)

- Runs Tesseract with Finnish + English (`fin+eng`)
- Small/medium images: native resolution plus a **2× upscale** pass
- Large images (>6000 px or >25M pixels): **tiled 2× upscale** OCR (3200 px tiles, 400 px overlap)
- Output: `[]OcrWord` with text, confidence, and bounding box

### 2. Label detection (`internal/labels/`)

| File | Role |
|------|------|
| `patterns.go` | `IsBathroomToken`, `IsRoomCode`, `ExtractRoomCode` |
| `composite.go` | Merge split OCR tokens (e.g. `WC` + `/N`) |
| `find.go` | Pair `WC` tokens with nearby room codes |
| `aseriestalls.go` | A-series stalls (`A128`/`A129`/`A130`) on large plans |
| `filter.go` | Drop false positives; validate stall context |
| `highlights.go` | Build `LabelHighlight` bboxes for drawing and zones |
| `areas.go` | Area m² validation helpers |

**Supported room code formats:**

| Format | Example | Plan type |
|--------|---------|-----------|
| Numbered | `1017`, `1018` | Medium apartment plans (`test2.pdf`) |
| Letter | `N`, `M` via `WC/N`, `WC/M` | Small WC plans (`test1.pdf`) |
| A-series | `A128`, `A129`, `A130` | Large building plans, vertical WC stalls (`test.pdf`) |

### 3. Fixture detection (`internal/fixture/`)

Default path: **`TemplatePipeline`** (`detect.go`) selects strategy by plan type:

| Condition | Strategy |
|-----------|----------|
| Large plan + A-series rooms | `DetectFixturesPerRoom` per stall |
| Large plan (no A-series) | Full-sheet template scan + OpenCV near labels |
| Letter rooms (`N`/`M`) | Per-room ROI template matching |
| Numbered rooms (`10xx`) | Cluster + per-ROI + OpenCV |

**Per-room detection steps:**

1. `ExtractLabelROI` — crop search zone around label
2. `MatchReferencesInROI` — template match against `fixtures/reference/`
3. `rotatedPeaksInROI` — rotated template pass
4. `detectSinkShapesInROI` — shape-based sink fallback
5. NMS + zone filters (`MarkerInRoomZone`, `MarkerOnLabel`)
6. `RefineFixtureMarkers` — verify against templates
7. `AuditFixtureMarkers` — snap to symbol peaks
8. `SanitizeFixtures` — per-room caps, drop label overlaps

| File | Role |
|------|------|
| `template.go` | OpenCV `matchTemplate`, peak finding |
| `zone.go` | ROI extraction, bathroom zone bounds |
| `constants.go` | Thresholds, per-room caps (`LetterRoomCaps`, `ASeriesRoomCaps`) |
| `nms.go` | Non-maximum suppression |
| `merge.go` | Merge duplicate detections |
| `sanitize.go` | Classify inside/outside bathroom, apply caps |
| `audit.go` | Symbol verification and snap |
| `helpers.go` | Ink density, distance helpers |

### 4. Output (`internal/annotate/`)

- `pipeline.go` — orchestrates the full run
- `export.go` — builds `annotations.json`
- `Draw()` — green label boxes, colored fixture markers, legend

## Review Center

Detection produces a **first draft**. The Review Center is where users verify every bathroom, correct counts and geometry, and approve rooms before any määräluettelo leaves the system.

Full UI specification: [docs/REVIEW_CENTER.md](docs/REVIEW_CENTER.md)

### Philosophy

```
Blueprint → OCR → Detection → AI counts → User Review → User Approval → Export
```

- **AI counts** (`ai_counts`, `by_room` in annotations) are read-only suggestions
- **Final counts** (`final_counts`) are derived from editable markers after review
- **User approval** overrides AI confidence colors on the canvas (approved = green)
- **Määräluettelo export** is blocked until every room is approved

### Review pipeline (room → detect → markers)

1. Detect bathroom rooms (bbox; polygon when available from segment pipeline)
2. Read per-room AI counts from `annotations.json` (`by_room`)
3. Place review markers on detected fixture coordinates from `fixtures[]` (`internal/review/import.go`, `internal/review/markers.go`)
4. Fall back to grid layout inside the room only when coordinates are missing, low-confidence, or count exceeds known positions
5. User drags markers, adds/removes fixtures, edits room bbox/polygon
6. `final_counts` update live from marker list; user approves each room

Go import: `internal/review/import.go` (`FromAnnotations`) · JS mirror: `review/js/markers.js`

### User workflow

```bash
make build
./review/serve.sh
# http://localhost:8080/review/
```

1. **+ Uusi projekti** — name + drag/drop PDF/PNG (optional `annotations.json` skips auto-detection)
2. Processing overlay shows steps: upload → PDF convert → OCR → bathrooms → fixtures → review bootstrap
3. Review Center opens directly (no separate dashboard)
4. Select rooms from the left list; pan/zoom blueprint; edit markers and geometry
5. Enter reviewer name → **Hyväksy** each room (or **Hylkää** if rejected)
6. When all rooms approved → **Raportti** / **Excel** / **PDF**

**Project switcher** (header): search, open, rename, delete. Progress syncs to `projects/<id>/project.json`.

**Developer shortcut:** overflow menu **⋯** → Dev-lataus to open `annotations.json` + PNG manually without the API.

**Deep link:** `?project=project_001` opens a project on load.

### UI layout

Three-panel workspace (`review/index.html`, `review/css/review.css`):

| Area | Width | Contents |
|------|-------|----------|
| **Top bar** | full | Cleor logo, project switcher, approval progress, **Raportti** / **Excel** / **PDF**, overflow (JSON, Dev) |
| **Left sidebar** | 220px | Compact project summary (rooms, pending, fixture totals, progress bar) + scrollable room list |
| **Center** | flex | Two-row editing toolbar + pan/zoom blueprint canvas with SVG overlay |
| **Right panel** | 272px | Single compact detail card: room info, counts, confidence bar, review actions, notes |

**Room list** — status dot (green/yellow/red), room name, checkmark when approved, fixture counts per room.

**Toolbar** (two rows, no horizontal scroll):

- Row 1: Näkymä (Sovita, Kaikki) · Valinta (Valitse, Siirrä)
- Row 2: Huoneet (add/edit/polygon/vertices/delete) · Kalusteet (WC, Allas, Urinaali) · Historia (undo/redo)

**Right panel review actions:**

| Action | Behavior |
|--------|----------|
| **Hyväksy** | Lock room, record approver + timestamp, advance to next unapproved room |
| **Muokkaa** | Switch to room edit tool (bbox/polygon/label) |
| **Hylkää** | Mark room `review_status: red`, log history |
| **Avaa uudelleen** | Unlock approved room for further edits (requires re-approval) |

**Canvas overlays:**

- Room fills: green / yellow / red by AI confidence; **user approval overrides to green** (reopened = orange dashed)
- Fixture markers: T / S / U labels, red (WC) / blue (sink) / orange (urinal)
- Wheel/trackpad zoom; no zoom buttons in toolbar

### Frontend structure (`review/`)

Static SPA served at `/review/`. ES modules, no build step.

```
review/
├── serve.sh              # Builds cleor-review if needed, starts server on :8080
├── index.html            # Layout: header, workspace panels, modals
├── css/
│   └── review.css        # Commercial SaaS styling, compact density
└── js/
    ├── main.js           # App entry: tools, approval, exports, keyboard shortcuts
    ├── ui.js             # Render project header, room list, detail panel
    ├── store.js          # Review state: rooms, counts, approval, progress helpers
    ├── blueprint.js      # Pan/zoom canvas, SVG overlay, marker/room editing
    ├── markers.js        # Grid marker generation (mirrors Go markers.go)
    ├── projects.js       # ProjectManager: create, open, poll processing, save
    ├── api.js            # REST client for /api/projects
    ├── processing.js     # Processing overlay UI
    ├── history.js        # Visible history events (approved, reopened, rejected, …)
    ├── maaraluettelo.js  # HTML / JSON / CSV määräluettelo export
    ├── i18n.js           # Finnish UI strings
    └── icons.js          # Minimal SVG toolbar icons
```

**Auto-save:** edits debounce to `PUT /api/projects/{id}/review` (~800 ms).

### Backend structure

| Component | Path | Role |
|-----------|------|------|
| Review server | `cmd/cleor-review/main.go` | HTTP server entry |
| Project API | `internal/project/server.go` | Routes, CRUD, file serving |
| Project store | `internal/project/store.go` | `projects/` filesystem layout |
| Processor | `internal/project/process.go` | Runs `cleor-annotate`, builds `review.json` |
| Review import | `internal/review/import.go` | `annotations.json` → `ReviewProject` |
| Marker layout | `internal/review/markers.go` | Detected fixture coords → markers; grid fallback |
| Annotation sync | `internal/review/sync.go` | Write approved data back to `annotations.json` |
| Data models | `pkg/models/review.go` | `ReviewProject`, `ReviewRoom`, `ReviewMarker` |
| Project meta | `pkg/models/project.go` | `project.json` schema, processing states |

### HTTP API

| Method | Path | Purpose |
|--------|------|---------|
| `GET` | `/api/projects?q=` | List/search projects |
| `POST` | `/api/projects` | Create project (multipart: name, blueprint, optional annotations) |
| `GET` | `/api/projects/{id}` | Project metadata |
| `PATCH` | `/api/projects/{id}` | Rename project |
| `DELETE` | `/api/projects/{id}` | Delete project |
| `GET` | `/api/projects/{id}/status` | Processing progress polling |
| `GET` | `/api/projects/{id}/review` | Load `review.json` |
| `PUT` | `/api/projects/{id}/review` | Save review state |
| `POST` | `/api/projects/{id}/retry` | Retry failed processing |
| `GET` | `/api/projects/{id}/files/{path}` | Serve blueprint PNG, annotations, room crops |

Static files: `/review/` → `review/` directory.

### Project storage

```
projects/
  project_001/
    project.json              # Metadata, processing state, approval progress, file paths
    original/
      blueprint.pdf           # Uploaded source (or blueprint.png after convert)
    work/                     # Temp files during processing
    output/
      annotated_blueprint.png
      annotations.json        # Detection output (synced after review saves)
      review.json             # Full review state (rooms, markers, approvals, history)
    rooms/
      room_*.png              # Optional per-room crops
```

### Review data model (`review.json`)

Key fields per room (`pkg/models/review.go`):

| Field | Meaning |
|-------|---------|
| `room_id`, `label`, `room_type` | Identity |
| `bbox`, `polygon` | Room geometry on blueprint |
| `review_status` | `green` / `yellow` / `red` (AI confidence or rejection) |
| `ai_counts` | Read-only detection suggestion |
| `final_counts` | Live totals from `markers` |
| `markers[]` | Editable fixture positions (`toilet` / `sink` / `urinal`) |
| `approval` | `{ approved, approved_by, approved_at, notes }` |
| `history[]` | Audit trail (approved, reopened, rejected, counts_changed, …) |

Project-level `meta.status`: `review_required` → `approved` when all rooms locked.

### Exports

| Button | Format | Requires all approved |
|--------|--------|----------------------|
| **Raportti** | HTML määräluettelo | Yes |
| **Excel** | CSV määräluettelo | Yes |
| **PDF** | Annotated PNG (blueprint + overlay) | No |
| **Vie JSON** (overflow) | Full `review.json` project dump | No |

Määräluettelo uses **approved rooms' `final_counts` only** (`review/js/maaraluettelo.js`).

## Project structure

```
Cleor/
├── run.sh                    # CLI: PDF→PNG, loads .env, runs annotator
├── test.sh                   # Regression tests on test1.pdf + test2.pdf
├── Makefile                  # Builds all binaries; OpenCV setup target
├── go.mod
├── .env                      # API keys, VISION_REFINE, GEMINI_ONLY, etc.
│
├── input/                    # Test PDFs (test1.pdf, test2.pdf, test.pdf)
├── output/                   # CLI detection results per run
├── projects/                 # Review Center project storage (gitignored data)
├── tmp/                      # OCR TSV cache, converted PNGs
├── fixtures/reference/       # Template images for fixture matching
│
├── bin/                      # Built binaries
│
├── cmd/
│   ├── cleor-annotate/       # Main detection pipeline
│   ├── cleor-review/         # Review Center HTTP server
│   ├── cleor-segment/        # Room segmentation (flood-fill from labels)
│   ├── cleor-count/          # Vision-based fixture counting per room crop
│   └── cleor-validate/       # Validation helper
│
├── review/                   # Review Center web UI (static SPA)
│   ├── serve.sh
│   ├── index.html
│   ├── css/review.css
│   └── js/                   # See "Frontend structure" above
│
├── docs/
│   └── REVIEW_CENTER.md      # Detailed UI/workflow specification
│
├── pkg/models/
│   ├── types.go              # annotations.json schema
│   ├── review.go             # review.json schema
│   └── project.go            # project.json schema
│
└── internal/
    ├── annotate/             # Detection orchestration, drawing, JSON export
    ├── labels/               # Bathroom label finding (OCR pairing)
    ├── ocr/                  # Tesseract wrapper (tiling for large plans)
    ├── fixture/              # Template matching, zones, sanitize, audit
    ├── vision/               # OpenRouter/Gemini/Ollama API clients
    ├── room/                 # Room segmentation pipeline
    ├── count/                # Per-room vision counting
    ├── project/              # Review Center: API, store, processor
    ├── review/               # Review bootstrap: import, markers, sync
    ├── config/               # .env loading, defaults
    └── pdf/                  # PDF helpers
```

## Binaries

| Binary | Purpose |
|--------|---------|
| `cleor-annotate` | Main detection pipeline (used by `run.sh` and project processor) |
| `cleor-review` | Review Center HTTP server + project API (used by `review/serve.sh`) |
| `cleor-segment` | Flood-fill room segmentation from label seeds |
| `cleor-count` | Send room crops to Gemini for fixture counts |
| `cleor-validate` | Compare output against ground truth |

Build all:

```bash
make build
```

## Configuration (`.env`)

| Variable | Meaning |
|----------|---------|
| `VISION_REFINE=1` | Template matching + vision position refine |
| `GEMINI_ONLY=1` | Vision-only fixture detection |
| `VISION_PROVIDER` | `openrouter`, `gemini`, or `ollama` |
| `VISION_MODEL` | Model override (provider-specific default if unset) |
| `OPENROUTER_API_KEY` | For OpenRouter vision |
| `GEMINI_API_KEY` | For Gemini vision |
| `PDF_DPI` | PDF conversion DPI (default 300) |
| `PORT` | Review server port (default 8080, via `review/serve.sh`) |

Example:

```bash
# Template only (no API key)
./run.sh input/test1.pdf output/test1

# Large plan with A-series WC stalls
./run.sh input/test.pdf output/test

# Template + vision refine (test2)
VISION_REFINE=1 ./run.sh input/test2.pdf output/test2

# Review Center on custom port
PORT=8081 ./review/serve.sh
```

## Output format (`annotations.json`)

```json
{
  "source_image": "tmp/test1-1.png",
  "reference_images": ["fixtures/reference/toilet1.png", "..."],
  "bathroom_labels": [
    {
      "room_id": "N",
      "label": "WC N",
      "room_type": "WC",
      "confidence": 0.85,
      "bbox": [1603, 527, 80, 37],
      "source": "paired"
    }
  ],
  "fixtures": [
    {
      "type": "toilet",
      "x": 1500,
      "y": 600,
      "confidence": 0.52,
      "location": "inside_bathroom",
      "room_id": "N",
      "area_id": "N",
      "area_name": "WC N",
      "area_kind": "bathroom"
    }
  ],
  "totals": { "toilet": 3, "sink": 2, "urinal": 2 },
  "totals_inside_bathrooms": { "toilet": 3, "sink": 2, "urinal": 2 },
  "by_room": {
    "N": { "toilet": 2, "sink": 1, "urinal": 0 },
    "M": { "toilet": 1, "sink": 1, "urinal": 2 }
  },
  "areas": [
    { "id": "N", "name": "WC N", "kind": "bathroom", "bbox": [1603, 527, 80, 37] }
  ],
  "fixture_source": "template"
}
```

## Test plans

| Input | Room format | Expected fixtures |
|-------|-------------|-------------------|
| `input/test1.pdf` | `WC/N`, `WC/M` | 3 toilets, 2 sinks, 2 urinals |
| `input/test2.pdf` | `WC 1017`, `WC 1018` | 4 toilets, 5 sinks, 1 urinal |
| `input/test.pdf` | `A128`, `A129`, `A130` | 3 toilets, 3 sinks (1 per stall) |

---

## Mental model

Cleor has four layers:

1. **Text layer** — OCR finds “WC” and room numbers
2. **Symbol layer** — OpenCV matches small reference icons on the plan
3. **Reasoning layer** — zones, caps, and filters decide which matches belong to which bathroom
4. **Review layer** — humans verify counts, geometry, and approval before export

Plan-type branching is the main detection complexity: small letter-room plans, medium numbered plans, and large A-series stall columns each use different OCR pairing and fixture search strategies (`internal/labels/`, `internal/fixture/detect.go`).

The Review Center adds a fifth concern: **editable markers drive final counts**, not detection coordinates.

## Architecture notes for AI assistants

```
Detection entry:
  run.sh → bin/cleor-annotate → internal/annotate/pipeline.go::Run()

Detection pipeline:
  1. OCR (internal/ocr/tesseract.go)
  2. Labels (internal/labels/) — pair WC+room code; support 10xx, N/M, A###
  3. Fixtures (internal/fixture/) — TemplatePipeline per plan type
  4. Export — annotated_blueprint.png + annotations.json

Review entry:
  review/serve.sh → bin/cleor-review → internal/project/server.go
  UI: review/js/main.js (orchestrator) + blueprint.js (canvas) + store.js (state)

Review bootstrap:
  annotations.json → internal/review/import.go::FromAnnotations()
  → markers from fixtures[] coordinates (grid fallback in markers.go)
  → saved as projects/{id}/output/review.json

Review save:
  PUT /api/projects/{id}/review → review.json
  → internal/review/sync.go updates annotations.json
  → project.json metadata updated (approval progress)

Fixture pipeline branches (fixture/detect.go TemplatePipeline):
- largePlan + A-series → DetectFixturesPerRoom (caps: 1T/1S/0U per stall)
- largePlan → full template scan
- letter rooms N/M → per-room ROI
- numbered 10xx → cluster + ROI + OpenCV

Key UI rules:
- final_counts derived from markers[], not ai_counts
- Approved rooms locked; editing requires Avaa uudelleen
- Määräluettelo export gated on allRoomsApproved()
- Canvas room color: approval overrides AI review_status color
```
