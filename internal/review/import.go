package review

import (
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/cleor/cleor/pkg/models"
)

// FromAnnotations builds a ReviewProject from pipeline output (AI first draft).
// Fixture coordinates from annotations.json drive initial marker placement; grid layout is fallback only.
// roomGeo is optional segment geometry from output/rooms.json.
func FromAnnotations(meta models.AnnotationMetadata, projectName, blueprintPath string, roomGeo map[string]RoomGeometry) models.ReviewProject {
	importStart := time.Now()
	logImportFixtures(meta)
	fmt.Fprintf(os.Stderr, "[review-import] bathroom labels: %d, segment rooms: %d\n",
		len(meta.BathroomLabels), len(roomGeo))
	logImportDebugComparison(meta)

	rooms := make([]models.ReviewRoom, 0)
	seen := map[string]bool{}
	validSeen := map[string]bool{}
	accepted := make([]acceptedRoomCenter, 0)
	totalDetMarkers := 0
	totalGridMarkers := 0

	areaByID := map[string]models.PlanArea{}
	for _, a := range meta.Areas {
		areaByID[strings.ToUpper(a.ID)] = a
	}

	labelStart := time.Now()
	orderedLabels := orderBathroomLabelsForImport(meta.BathroomLabels)
	for _, h := range orderedLabels {
		resolvedRID := ResolveImportRoomID(h)
		logImportLabel(h, resolvedRID)

		geom := resolveRoomGeometry(resolvedRID, h, roomGeo)
		polygon := geom.Polygon

		countKey := strings.ToUpper(strings.TrimSpace(h.RoomID))
		if countKey == "" {
			countKey = resolvedRID
		}
		aiCounts := aiCountsForRoom(countKey, meta)
		if aiCounts.Toilet+aiCounts.Sink+aiCounts.Urinal == 0 && resolvedRID != "" {
			aiCounts = aiCountsForRoom(resolvedRID, meta)
		}

		roomFixtures := fixturesForRoom(meta, resolvedRID, polygon)
		nearbyFixtures := unclaimedFixturesNearLabel(h, meta, validSeen)
		markerFixtures := roomFixtures
		if len(markerFixtures) == 0 && !IsValidImportRoomID(resolvedRID) {
			markerFixtures = nearbyFixtures
		}

		bbox := RoomBBoxFromFixturesAndLabel(geom, markerFixtures, h.BBox)
		if !isValidImportBBox(bbox) {
			bbox = EnsureRoomBBox(h.BBox)
		}
		geom.BBox = bbox

		label := strings.TrimSpace(h.Label)
		if label == "" {
			label = "WC"
		}

		if skip, reason := ShouldSkipBathroomLabel(h, resolvedRID, geom, markerFixtures); skip {
			logSkippedBathroomLabel(label, reason)
			continue
		}
		if len(markerFixtures) == 0 && (h.Source == "label_only" || h.Source == "stall_inferred") {
			logSkippedBathroomLabel(label, "no fixtures")
			continue
		}
		if IsDuplicateUnpairedLabel(h, resolvedRID, accepted) {
			logSkippedBathroomLabel(label, "duplicate area near valid room")
			continue
		}

		rid := resolvedRID
		displayLabel := h.Label
		roomSource := h.Source
		if !IsValidImportRoomID(rid) {
			rid = nextUnidentifiedRoomID(seen)
			displayLabel = unidentifiedLabelFI
			roomSource = "fixture_boundary"
		}
		if rid == "" || seen[rid] {
			if rid != "" {
				logSkippedBathroomLabel(label, "duplicate room id")
			}
			continue
		}
		seen[rid] = true
		if IsValidImportRoomID(resolvedRID) {
			validSeen[resolvedRID] = true
		}

		markers := GenerateMarkersForRoom(rid, markerFixtures, aiCounts, bbox, polygon)
		markers, markerNeedsReview := validateMarkersInRoom(markers, geom)
		for _, m := range markers {
			if strings.HasPrefix(m.ID, "det-") {
				totalDetMarkers++
			} else if strings.HasPrefix(m.ID, "gen-") {
				totalGridMarkers++
			}
		}
		logImportRoomMarkers(rid, markerFixtures, markers)

		lx, ly := highlightCenter(h)
		if lx == 0 && ly == 0 {
			lx = bbox[0] + bbox[2]/2
			ly = bbox[1] + bbox[3]/2
		}

		status := reviewStatusFromCounts(h.Confidence, aiCounts)
		if h.Source == "stall_inferred" || h.Source == "label_only" || h.Source == "stall_door" || !IsValidImportRoomID(resolvedRID) {
			status = models.ReviewYellow
		}
		if markerNeedsReview {
			status = models.ReviewYellow
		}
		if geom.FromSegment && len(geom.Polygon) >= 3 {
			if status == models.ReviewGreen {
				status = models.ReviewYellow
			}
		}

		areaSqM := ""
		if a, ok := areaByID[rid]; ok {
			areaSqM = a.AreaSqM
		}

		finalCounts := models.CountMarkers(markers)
		logImportRoomCreated(rid, displayLabel, geom, roomSource)

		rooms = append(rooms, models.ReviewRoom{
			RoomID:          rid,
			Label:           displayLabel,
			RoomType:        h.RoomType,
			AreaSqM:         areaSqM,
			DetectionSource: detectionSource(meta.FixtureSource),
			ReviewStatus:    status,
			BBox:            bbox,
			Polygon:         polygon,
			LabelX:          lx,
			LabelY:          ly,
			Approval:        models.RoomApproval{Approved: false},
			AICounts:        aiCounts,
			FinalCounts:     finalCounts,
			Confidence:      confidenceFromMarkers(h, markers),
			AIExplanation:   buildMarkerExplanation(rid, aiCounts, markers, meta),
			Markers:         ensureMarkers(markers),
		})
		accepted = append(accepted, acceptedRoomCenter{RoomID: rid, X: lx, Y: ly})
	}

	// Fixture-cluster fallback: bathrooms detected by fixtures without a valid label.
	clusterStart := time.Now()
	clusters := findUnassignedFixtureClusters(meta, seen)
	for _, cl := range clusters {
		if len(cl.Fixtures) == 0 {
			continue
		}
		segRID, segGeom := findSegmentGeometryForPoint(cl.CenterX, cl.CenterY, roomGeo)
		geom := segGeom
		if !HasValidRoomBoundary(geom) {
			geom = RoomGeometry{BBox: RoomBBoxFromFixturesAndLabel(geom, cl.Fixtures, [4]int{}), FromSegment: false}
		}
		if !HasValidRoomBoundary(geom) && !HasFixtureClusterBoundary(cl.Fixtures) {
			fmt.Fprintf(os.Stderr, "[review-import] Skipping fixture cluster (%d fixtures): no valid boundary\n", len(cl.Fixtures))
			continue
		}

		rid := segRID
		if !IsValidImportRoomID(rid) || seen[rid] {
			rid = nextUnidentifiedRoomID(seen)
		}
		if seen[rid] {
			continue
		}
		seen[rid] = true

		markers := markersFromFixtureCluster(rid, cl.Fixtures)
		if len(markers) == 0 {
			continue
		}
		markers, _ = validateMarkersInRoom(markers, geom)
		aiCounts := models.CountMarkers(markers)
		bbox := geom.BBox
		if !isValidImportBBox(bbox) {
			bbox = RoomBBoxFromFixturesAndLabel(geom, cl.Fixtures, cl.BBox)
		}
		for _, m := range markers {
			if strings.HasPrefix(m.ID, "det-") {
				totalDetMarkers++
			} else if strings.HasPrefix(m.ID, "gen-") {
				totalGridMarkers++
			}
		}

		logImportRoomMarkers(rid, cl.Fixtures, markers)
		logImportRoomCreated(rid, unidentifiedLabelFI, geom, "fixture_cluster")

		rooms = append(rooms, models.ReviewRoom{
			RoomID:          rid,
			Label:           unidentifiedLabelFI,
			RoomType:        "WC",
			DetectionSource: detectionSource(meta.FixtureSource),
			ReviewStatus:    models.ReviewYellow,
			BBox:            bbox,
			Polygon:         geom.Polygon,
			LabelX:          cl.CenterX,
			LabelY:          cl.CenterY,
			Approval:        models.RoomApproval{Approved: false},
			AICounts:        aiCounts,
			FinalCounts:     aiCounts,
			Confidence:      models.ReviewConfidence{Room: 0.5, Boundary: 0.45, Fixtures: 0.55, OCR: 0.4, Overall: 0.48},
			AIExplanation:   fmt.Sprintf("Room %s: fixture cluster detected (%d fixtures) without paired room label. Needs review.", rid, len(markers)),
			Markers:         ensureMarkers(markers),
		})
		accepted = append(accepted, acceptedRoomCenter{RoomID: rid, X: cl.CenterX, Y: cl.CenterY})
	}
	fmt.Fprintf(os.Stderr, "[review-import] label pass: %v (%d rooms)\n", time.Since(labelStart), len(rooms))
	fmt.Fprintf(os.Stderr, "[review-import] fixture-cluster pass: %v\n", time.Since(clusterStart))
	fmt.Fprintf(os.Stderr,
		"[review-import] summary: fixtures=%d markers_from_coords=%d markers_from_grid=%d rooms=%d total=%v\n",
		len(meta.Fixtures), totalDetMarkers, totalGridMarkers, len(rooms), time.Since(importStart),
	)

	uploaded := time.Now().UTC()
	return models.ReviewProject{
		Meta: models.ReviewProjectMeta{
			Name:       projectName,
			UploadedAt: uploaded,
			Status:     models.ProjectReviewRequired,
			Blueprint:  blueprintPath,
		},
		AISnapshot: meta,
		Rooms:      rooms,
	}
}

func boolMarkers(has bool) []models.ReviewMarker {
	if has {
		return []models.ReviewMarker{{}}
	}
	return nil
}

func ensureMarkers(markers []models.ReviewMarker) []models.ReviewMarker {
	if markers == nil {
		return []models.ReviewMarker{}
	}
	return markers
}

// logImportDebugComparison logs annotation vs expected import layer for debugging.
func logImportDebugComparison(meta models.AnnotationMetadata) {
	usable := 0
	byRoom := make(map[string]int)
	for _, f := range meta.Fixtures {
		if isUsableFixtureDetection(f) {
			usable++
			rid := strings.ToUpper(strings.TrimSpace(f.RoomID))
			if rid == "" {
				rid = strings.ToUpper(strings.TrimSpace(f.AreaID))
			}
			byRoom[rid]++
		}
	}
	fmt.Fprintf(os.Stderr,
		"[review-import] debug: annotations fixtures=%d usable_coords=%d by_room=%v labels=%d\n",
		len(meta.Fixtures), usable, byRoom, len(meta.BathroomLabels),
	)
	if usable > 0 {
		fmt.Fprintf(os.Stderr, "[review-import] debug: if review markers mismatch fixture coords, fix review import; if coords wrong here, fix fixture detection\n")
	} else if len(meta.BathroomLabels) > 0 {
		fmt.Fprintf(os.Stderr, "[review-import] debug: no usable fixture coords in annotations — check fixture detection or label/room detection\n")
	}
}

// orderBathroomLabelsForImport processes paired/numbered rooms before generic WC tokens.
func orderBathroomLabelsForImport(labels []models.LabelHighlight) []models.LabelHighlight {
	out := make([]models.LabelHighlight, len(labels))
	copy(out, labels)
	for i := 0; i < len(out); i++ {
		for j := i + 1; j < len(out); j++ {
			pi := IsValidImportRoomID(ResolveImportRoomID(out[i]))
			pj := IsValidImportRoomID(ResolveImportRoomID(out[j]))
			if pj && !pi {
				out[i], out[j] = out[j], out[i]
			}
		}
	}
	return out
}

func detectionSource(src string) string {
	switch src {
	case "template":
		return "Room detection + fixture counting"
	case "openrouter_only", "gemini_only":
		return "Room detection + vision counting"
	default:
		if src == "" {
			return "Room detection + fixture counting"
		}
		return src
	}
}

func reviewStatusFromCounts(labelConf float64, counts models.ReviewRoomCounts) string {
	total := counts.Toilet + counts.Sink + counts.Urinal
	if total == 0 {
		return models.ReviewRed
	}
	if labelConf >= 0.75 {
		return models.ReviewGreen
	}
	if labelConf >= 0.5 {
		return models.ReviewYellow
	}
	return models.ReviewRed
}

func confidenceFromMarkers(h models.LabelHighlight, markers []models.ReviewMarker) models.ReviewConfidence {
	room := h.Confidence
	ocr := h.Confidence
	fixtures := fixtureConfidenceFromMarkers(markers, room)
	boundary := room * 0.97
	if len(markers) > 0 {
		boundary = room * 0.85
	}
	overall := (room + boundary + fixtures + ocr) / 4
	return models.ReviewConfidence{
		Room: room, Boundary: boundary, Fixtures: fixtures, OCR: ocr, Overall: overall,
	}
}

func fixtureConfidenceFromMarkers(markers []models.ReviewMarker, labelConf float64) float64 {
	if len(markers) == 0 {
		return 0.3
	}
	sum := 0.0
	n := 0
	for _, m := range markers {
		if m.Confidence > 0 {
			sum += m.Confidence
			n++
		}
	}
	if n > 0 {
		return sum / float64(n)
	}
	total := 0
	for _, m := range markers {
		if strings.HasPrefix(m.ID, "det-") {
			total++
		}
	}
	if total == len(markers) && total > 0 {
		return labelConf * 0.9
	}
	return labelConf * 0.85
}

func buildMarkerExplanation(roomID string, counts models.ReviewRoomCounts, markers []models.ReviewMarker, meta models.AnnotationMetadata) string {
	detected, generated := 0, 0
	for _, m := range markers {
		if strings.HasPrefix(m.ID, "det-") {
			detected++
		} else if strings.HasPrefix(m.ID, "gen-") {
			generated++
		}
	}
	parts := []string{fmt.Sprintf(
		"Room %s: counted %d toilet(s), %d sink(s), %d urinal(s).",
		roomID, counts.Toilet, counts.Sink, counts.Urinal,
	)}
	if detected > 0 {
		parts = append(parts, fmt.Sprintf("%d marker(s) placed on detected fixture positions.", detected))
	}
	if generated > 0 {
		parts = append(parts, fmt.Sprintf("%d marker(s) placed with estimated layout (position unknown or low confidence).", generated))
	}
	if detected == 0 && generated == 0 {
		parts = append(parts, "No fixture markers — add during review.")
	}
	for _, n := range meta.FixtureAudit {
		if rid, _ := n["room_id"].(string); strings.ToUpper(rid) == roomID {
			if action, _ := n["action"].(string); action == "dropped" {
				if reason, _ := n["reason"].(string); reason != "" {
					parts = append(parts, "Note: "+reason+".")
				}
			}
		}
	}
	return strings.Join(parts, " ")
}

func logImportFixtures(meta models.AnnotationMetadata) {
	fmt.Fprintf(os.Stderr, "[review-import] annotations.json fixtures: %d total\n", len(meta.Fixtures))
	for i, f := range meta.Fixtures {
		fmt.Fprintf(os.Stderr,
			"[review-import] fixture[%d] type=%s x=%d y=%d room_id=%q area_id=%q confidence=%.3f usable=%v\n",
			i, f.Type, f.X, f.Y, f.RoomID, f.AreaID, f.Confidence, isUsableFixtureDetection(f),
		)
	}
}

func logImportRoomMarkers(roomID string, roomFixtures []models.FixtureMarker, markers []models.ReviewMarker) {
	detected, grid := 0, 0
	for _, m := range markers {
		if strings.HasPrefix(m.ID, "det-") {
			detected++
		} else if strings.HasPrefix(m.ID, "gen-") {
			grid++
		}
	}
	fmt.Fprintf(os.Stderr,
		"[review-import] room %s: %d matched fixtures -> %d markers (%d from coordinates, %d grid fallback)\n",
		roomID, len(roomFixtures), len(markers), detected, grid,
	)
	for _, m := range markers {
		src := "grid"
		if strings.HasPrefix(m.ID, "det-") {
			src = "detected"
		}
		fmt.Fprintf(os.Stderr,
			"[review-import]   marker %s type=%s x=%d y=%d source=%s confidence=%.3f\n",
			m.ID, m.Type, m.X, m.Y, src, m.Confidence,
		)
	}
}

// SyncProjectStatus updates meta status when all rooms approved.
func SyncProjectStatus(p *models.ReviewProject) {
	prog := p.Progress()
	if prog.Total > 0 && prog.Approved == prog.Total {
		p.Meta.Status = models.ProjectApproved
	} else {
		p.Meta.Status = models.ProjectReviewRequired
	}
}
