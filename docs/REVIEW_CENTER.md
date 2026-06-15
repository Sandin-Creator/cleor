# Cleor — Review Center UI & Workflow Specification

## Overview

The current Cleor detection pipeline finds bathrooms, detects fixtures, and generates counts.

The next phase is **not** improving AI detection.

The next phase is building the **Review Center**, which becomes the main product.

The Review Center is where the user reviews, corrects, verifies, and approves all bathroom detections before exporting the final report.

**The AI should never be considered the final authority. The user is always the final authority.**

---

## Core Philosophy

Cleor is **not**: "An AI that automatically counts fixtures."

Cleor **is**: "A blueprint review and verification platform that uses AI to save time."

### Workflow

```
Blueprint
  → OCR
  → Bathroom Detection
  → Fixture Detection
  → Initial AI Counts
  → User Review
  → User Corrections
  → User Approval
  → Final Export
```

Every exported report must be based on **user-approved data**, never on raw AI results.

---

## Project Management (implemented)

Normal users work entirely in the UI — no terminal required.

### Create New Project

1. Click **+ New Project** (or **Create New Project** on the empty state)
2. Enter project name (e.g. *School Renovation 2026*)
3. Drag & drop:
   - PDF or PNG blueprint (required)
   - Optional `annotations.json` (skips auto-detection)
4. Cleor runs automatically with status steps:
   - Uploading → Processing blueprint → Running OCR → Detecting bathrooms → Detecting fixtures → Generating review data → Complete
5. Review Center opens when processing finishes

### Project switcher

- Search by name
- Open / switch projects
- Rename (button or double-click name)
- Delete
- List shows: bathrooms found, approved count, status, created/updated dates

### Storage layout

```
projects/project_001/
  project.json
  original/blueprint.pdf
  output/annotated_blueprint.png
  output/annotations.json
  output/review.json
  rooms/room_*.png
```

`project.json` tracks metadata, processing state, approval progress, and file paths.

### Developer flow (unchanged)

```bash
./run.sh input/test1.pdf output/test1
```

Use **Dev load** in the UI for manual JSON + PNG, or run `./review/serve.sh` which starts `bin/cleor-review`.

---

## Main Layout

The Review Center is divided into **3 main sections**.

### Left — Project Navigation

- Project Name
- Upload Date
- Total Bathrooms Found
- Approved Bathrooms
- Bathrooms Remaining
- Project Progress

Example:

```
Bathrooms Found: 42
Approved: 39
Remaining: 3

Progress: 92%
```

#### Room List

Every bathroom with status indicator:

| Icon | Meaning |
|------|---------|
| 🟢 | High confidence — still requires manual approval |
| 🟡 | Needs review |
| 🔴 | Detection issue |

Example:

```
🟢 WC 1017
🟢 WC 1018
🟡 WC A128
🟡 WC A129
🔴 WC A130
```

Clicking a room opens it in the review panel.

---

### Center — Blueprint Viewer

The most important part of the system.

**Interactions:**

- Zoom (mouse wheel, touchpad)
- Pan (drag)
- Fit to screen
- Fullscreen mode

#### Fixture Markers

| Type | Visual |
|------|--------|
| Toilet | Transparent red circle |
| Sink | Transparent blue circle |
| Urinal | Transparent light blue circle |

Future types: mirror, toilet paper holder, soap dispenser, towel hook, hand dryer.

#### Fixture Editing

Users must be able to:

- Select fixture
- Move fixture
- Delete fixture
- Add fixture
- Duplicate fixture
- Change fixture type
- Undo / Redo

**Markers directly control counts.** Counts are derived from markers, not the other way around.

Examples:

| Action | Before | After |
|--------|--------|-------|
| Add toilet marker | Toilets = 2 | Toilets = 3 (immediate) |
| Delete sink marker | Sinks = 2 | Sinks = 1 (immediate) |
| Change sink → toilet | T=2, S=2 | T=3, S=1 (immediate) |

The blueprint is the **primary editing interface**.

#### Room Boundary Visualization

No large filled room overlays. **Outline only:**

| Color | Meaning |
|-------|---------|
| Thin green | Verified room |
| Thin yellow | Needs review |
| Thin red | Detection issue |

Blueprint must remain easy to read.

---

### Right — Room Detail Panel

Example fields:

- Room ID: `1017`
- Room Type: `WC/N`
- Area: `3.6 m²`
- Detection Source: `OCR + Template Matching`
- Review Status: Green
- Approval Status: Not Approved

#### AI Suggested Counts (read-only)

```
Toilets: 2
Sinks:  1
Urinals: 0
```

#### User Approved Counts (live)

Updates automatically when markers change. **Used in exports.**

```
Toilets: 3
Sinks:  2
Urinals: 0
```

#### Confidence Section

Split by category:

- Room Detection
- Boundary Detection
- Fixture Detection
- OCR Detection
- Overall

#### AI Explanation Tab

Human-readable reasoning, e.g.:

> Detected 2 toilets. One in upper stall, one in lower stall. Possible additional sink detected but confidence too low.

#### Sales Suggestions

Items detected but not in the requested fixture list:

```
Detected: 3 Mirrors, 2 TP Holders, 2 Soap Dispensers
Not included in request.
Potential Upsell Value: €450
[Add To Request]
```

---

## Room Approval

Every room requires **manual approval**, even green rooms.

Green = high confidence. Green ≠ approved.

### Room States

- Green + Not Approved
- Green + Approved
- Yellow + Not Approved
- Yellow + Approved
- Red + Not Approved
- Red + Approved

### Approve Room

On approval, store:

- Reviewer name
- Timestamp
- Final counts
- Final marker positions
- Final notes

Example:

```
Approved By: Christian Sandin
Approved: 2026-06-14 19:24
```

---

## Project Completion

Project cannot be finalized until every room is approved.

```
Bathrooms: 42
Approved: 39
Remaining: 3
Status: Review Required
```

Only when `Approved: 42 / 42`:

```
Project Status: Approved
```

---

## Export

Exports use **final approved counts only**, never raw AI counts.

| Format | Description |
|--------|-------------|
| PDF Report | Client-facing summary |
| Excel Report | Quantity spreadsheet |
| JSON | Machine-readable approved project |
| Annotated Blueprint | PNG with final markers |
| Quantity Summary | Per-room totals |
| Sales Suggestion Report | Upsell opportunities |

---

## Final Goal

Review an entire building by:

1. Clicking each bathroom
2. Checking fixture markers
3. Moving / adding / removing markers if needed
4. Approving the room

AI provides the first draft. The user provides the final truth.

---

## Review data model

Each room stores:

- `room_id`, `room_type`, `review_status`, `approval`
- `polygon` or `bbox` (polygon preferred for room fill)
- `ai_counts` — snapshot from pipeline `by_room`
- `markers` — editable fixture markers (source of truth after review)
- `final_counts` — derived from markers

Green / yellow / red = AI detection confidence. **Approved** = user verified (a room can be green but not yet approved).

## Implementation Notes

See `review/` for the MVP web UI and `pkg/models/review.go` for the review project data model.

Load a detection run:

```bash
./review/serve.sh
# Open http://localhost:8080 and load output/test1/annotations.json + blueprint image
```
