package fixture

import (
	"image"
	"math"
	"sort"
	"strings"

	"github.com/cleor/cleor/pkg/models"
	"gocv.io/x/gocv"
)

// SymbolInkDensity returns fraction of dark pixels near (x, y).
func SymbolInkDensity(gray gocv.Mat, x, y, radius int) float64 {
	h, w := gray.Rows(), gray.Cols()
	x1, y1 := max(0, x-radius), max(0, y-radius)
	x2, y2 := min(w, x+radius), min(h, y+radius)
	if x2 <= x1 || y2 <= y1 {
		return 0
	}
	patch := gray.Region(image.Rect(x1, y1, x2, y2))
	defer patch.Close()
	n := patch.Rows() * patch.Cols()
	if n == 0 {
		return 0
	}
	dark := 0
	for row := 0; row < patch.Rows(); row++ {
		for col := 0; col < patch.Cols(); col++ {
			if patch.GetUCharAt(row, col) < 200 {
				dark++
			}
		}
	}
	return float64(dark) / float64(n)
}

// RecenterOnSymbol shifts marker to the centroid of nearby drawn ink.
func RecenterOnSymbol(gray gocv.Mat, x, y, window int) (int, int) {
	return RecenterOnNearestInk(gray, x, y, window, 80, 4000)
}

// RecenterOnNearestInk snaps to the centroid of the ink blob nearest (x, y).
func RecenterOnNearestInk(gray gocv.Mat, x, y, window, minArea, maxArea int) (int, int) {
	h, w := gray.Rows(), gray.Cols()
	x1, y1 := max(0, x-window), max(0, y-window)
	x2, y2 := min(w, x+window), min(h, y+window)
	if x2 <= x1 || y2 <= y1 {
		return x, y
	}
	patch := gray.Region(image.Rect(x1, y1, x2, y2))
	defer patch.Close()

	bw := gocv.NewMat()
	defer bw.Close()
	gocv.Threshold(patch, &bw, 185, 255, gocv.ThresholdBinaryInv)

	contours := gocv.FindContours(bw, gocv.RetrievalList, gocv.ChainApproxSimple)
	bestDist := math.MaxFloat64
	bestX, bestY := x, y
	found := false
	for i := 0; i < len(contours); i++ {
		area := gocv.ContourArea(contours[i])
		if area < float64(minArea) || area > float64(maxArea) {
			continue
		}
		gx, gy, ok := contourCentroid(contours[i])
		if !ok {
			continue
		}
		gx += x1
		gy += y1
		d := dist2(gx, gy, x, y)
		if d < bestDist {
			bestDist = d
			bestX, bestY = gx, gy
			found = true
		}
	}
	if !found {
		return RecenterOnSymbolMoments(bw, x1, y1, x, y)
	}
	return bestX, bestY
}

// findLocalInkPeak finds the darkest ink centroid inside a search rectangle.
func findLocalInkPeak(gray gocv.Mat, x1, y1, x2, y2, radius int) (int, int, bool) {
	return findLocalInkPeakMin(gray, x1, y1, x2, y2, radius, 0.30)
}

func findLocalInkPeakMin(gray gocv.Mat, x1, y1, x2, y2, radius int, minInk float64) (int, int, bool) {
	bestInk := 0.0
	bestX, bestY := 0, 0
	found := false
	step := max(6, radius/3)
	for y := y1; y <= y2; y += step {
		for x := x1; x <= x2; x += step {
			ink := SymbolInkDensity(gray, x, y, radius)
			if ink > bestInk {
				bestInk = ink
				bestX, bestY = x, y
				found = ink >= minInk
			}
		}
	}
	if !found {
		return 0, 0, false
	}
	return bestX, bestY, true
}

func RecenterOnSymbolMoments(bw gocv.Mat, x1, y1, fallbackX, fallbackY int) (int, int) {
	m := gocv.Moments(bw, true)
	if m["m00"] < 80 {
		return fallbackX, fallbackY
	}
	return x1 + int(m["m10"]/m["m00"]), y1 + int(m["m01"]/m["m00"])
}

// BestTemplatePeakNear finds the best same-type template peak near (x, y).
func BestTemplatePeakNear(gray gocv.Mat, x, y int, ftype string, references []FixtureRef, window, maxShift int) (int, int, float64) {
	var refs []FixtureRef
	for _, r := range references {
		if r.Type == ftype {
			refs = append(refs, r)
		}
	}
	if len(refs) == 0 {
		return x, y, 0
	}

	h, w := gray.Rows(), gray.Cols()
	x1, y1 := max(0, x-window), max(0, y-window)
	x2, y2 := min(w, x+window), min(h, y+window)
	if x2 <= x1 || y2 <= y1 {
		return x, y, 0
	}
	patch := gray.Region(image.Rect(x1, y1, x2, y2))
	defer patch.Close()

	bestX, bestY, bestScore := x, y, 0.0
	maxShift2 := float64(maxShift * maxShift)
	scales := []float64{0.75, 0.9, 1.0, 1.15, 1.3}

	for _, ref := range refs {
		thr := math.Min(RefMatchThreshold(ref, MinVerifyScore), 0.38)
		oriented := ReferenceOrientations(ref.Image, ftype)
		for _, orient := range oriented {
			rth, rtw := orient.Rows(), orient.Cols()
			for _, scale := range scales {
				tmplW := int(float64(rtw) * scale)
				tmplH := int(float64(rth) * scale)
				if tmplW < 8 || tmplH < 8 {
					continue
				}
				if tmplW >= patch.Cols() || tmplH >= patch.Rows() {
					continue
				}
				tmpl := gocv.NewMat()
				gocv.Resize(orient, &tmpl, image.Pt(tmplW, tmplH), 0, 0, gocv.InterpolationLinear)
				for _, p := range TemplateMatchPeaks(patch, tmpl, thr, 14) {
					gx, gy := x1+p.X, y1+p.Y
					if dist2(gx, gy, x, y) > maxShift2 {
						continue
					}
					if p.Score > bestScore {
						bestX, bestY, bestScore = gx, gy, p.Score
					}
				}
				tmpl.Close()
			}
		}
		ReleaseOrientations(oriented)
	}
	return bestX, bestY, bestScore
}

// snapFixturePosition places the marker on the template peak when the match is
// confident (same strategy as urinals). Ink-centroid recentring is only used for
// weak matches where the template score alone is unreliable.
func snapFixturePosition(gray gocv.Mat, ftype string, px, py int, score, effective float64) (int, int) {
	if ftype == models.FixtureUrinal {
		return px, py
	}
	minPeak := AuditMinScore[ftype]
	if minPeak == 0 {
		minPeak = MinVerifyScore[ftype]
	}
	if score >= minPeak || effective >= MinVerifyScore[ftype] {
		return px, py
	}
	return RecenterOnSymbol(gray, px, py, 28)
}

// VerifyMarker drops false positives and snaps markers onto verified template peaks.
func VerifyMarker(gray gocv.Mat, marker models.FixtureMarker, references []FixtureRef, highlights []models.LabelHighlight) *models.FixtureMarker {
	if MarkerOnLabel(marker, highlights, 6) {
		return nil
	}
	if (marker.Type == models.FixtureToilet || marker.Type == models.FixtureSink) && MarkerOnLabelRow(marker, highlights) {
		return nil
	}

	px, py, score := BestTemplatePeakNear(gray, marker.X, marker.Y, marker.Type, references, 45, 32)
	minScore := MinVerifyScore[marker.Type]
	if UsesASeriesRooms(highlights) {
		switch marker.Type {
		case models.FixtureToilet:
			minScore = 0.36
		case models.FixtureSink:
			minScore = 0.34
		}
	}
	ink := SymbolInkDensity(gray, marker.X, marker.Y, 20)
	effective := math.Max(score, marker.Confidence)

	if effective >= minScore {
		cx, cy := snapFixturePosition(gray, marker.Type, px, py, score, effective)
		out := marker
		out.X, out.Y, out.Confidence = cx, cy, effective
		return &out
	}

	if marker.Type == models.FixtureUrinal && ink >= 0.18 && effective >= 0.55 {
		out := marker
		out.X, out.Y, out.Confidence = px, py, effective
		return &out
	}

	if marker.Type == models.FixtureToilet && effective >= 0.42 && ink >= 0.05 {
		cx, cy := snapFixturePosition(gray, marker.Type, px, py, score, effective)
		out := marker
		out.X, out.Y, out.Confidence = cx, cy, effective
		return &out
	}

	if marker.Type == models.FixtureSink && marker.Confidence >= 0.55 && marker.Confidence <= 0.68 {
		if ink >= 0.06 {
			cx, cy := px, py
			if score < AuditMinScore[models.FixtureSink] {
				cx, cy = RecenterOnSymbol(gray, marker.X, marker.Y, 28)
			}
			out := marker
			out.X, out.Y = cx, cy
			return &out
		}
	}

	if marker.Type == models.FixtureSink && effective >= 0.42 && ink >= 0.07 {
		cx, cy := snapFixturePosition(gray, marker.Type, px, py, score, effective)
		out := marker
		out.X, out.Y, out.Confidence = cx, cy, effective
		return &out
	}

	return nil
}

// RefineFixtureMarkers drops false positives and snaps markers onto verified template peaks.
func RefineFixtureMarkers(gray gocv.Mat, markers []models.FixtureMarker, references []FixtureRef, highlights []models.LabelHighlight) []models.FixtureMarker {
	var verified []models.FixtureMarker
	for _, marker := range markers {
		if kept := VerifyMarker(gray, marker, references, highlights); kept != nil {
			verified = append(verified, *kept)
		}
	}
	return verified
}

// AuditFixtureMarkers performs final self-check: snap each marker onto nearest real symbol.
func AuditFixtureMarkers(
	gray gocv.Mat,
	markers []models.FixtureMarker,
	references []FixtureRef,
	highlights []models.LabelHighlight,
	imgW, imgH int,
) ([]models.FixtureMarker, []models.AuditNote) {
	highlightByRoom := make(map[string]models.LabelHighlight)
	for _, h := range highlights {
		if h.RoomID != "" {
			highlightByRoom[strings.ToUpper(h.RoomID)] = h
		}
	}

	sorted := append([]models.FixtureMarker(nil), markers...)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i].Confidence > sorted[j].Confidence })

	usedSnap := make(map[string][][2]int)
	var audited []models.FixtureMarker
	var notes []models.AuditNote

	for _, marker := range sorted {
		beforeX, beforeY := marker.X, marker.Y

		if MarkerOnLabel(marker, highlights, 4) {
			notes = append(notes, auditNote(marker, "dropped", "on_label", beforeX, beforeY, 0))
			continue
		}
		if (marker.Type == models.FixtureToilet || marker.Type == models.FixtureSink) && MarkerOnLabelRow(marker, highlights) {
			notes = append(notes, auditNote(marker, "dropped", "on_label_row", beforeX, beforeY, 0))
			continue
		}

		if marker.RoomID != "" {
			rid := strings.ToUpper(marker.RoomID)
			if roomH, ok := highlightByRoom[rid]; ok {
				inZone := MarkerInRoomZone(marker, roomH, imgW, imgH)
				if UsesLetterRooms(highlights) {
					inZone = markerInLetterRoomZone(marker, roomH, imgW, imgH)
				}
				if !inZone {
					notes = append(notes, auditNote(marker, "dropped", "outside_room_zone", beforeX, beforeY, 0))
					continue
				}
			}
		}

		px, py, score := BestTemplatePeakNear(gray, marker.X, marker.Y, marker.Type, references, 80, 55)
		ink := SymbolInkDensity(gray, px, py, 20)
		effective := math.Max(score, marker.Confidence)
		minAudit := AuditMinScore[marker.Type]
		if UsesLetterRooms(highlights) {
			switch marker.Type {
			case models.FixtureToilet:
				minAudit = 0.38
			case models.FixtureSink:
				minAudit = 0.38
			}
		}
		if UsesASeriesRooms(highlights) {
			switch marker.Type {
			case models.FixtureToilet:
				minAudit = 0.36
			case models.FixtureSink:
				minAudit = 0.34
			}
		}

		shapeSink := marker.Type == models.FixtureSink && marker.Confidence >= 0.55 && marker.Confidence <= 0.68
		if effective < minAudit && !(shapeSink && ink >= 0.06) {
			notes = append(notes, auditNote(marker, "dropped", "low_symbol_match", beforeX, beforeY, effective))
			continue
		}

		cx, cy := px, py
		if UsesLetterRooms(highlights) && marker.Type != models.FixtureUrinal && dist2(px, py, beforeX, beforeY) > 6*6 {
			cx, cy = beforeX, beforeY
		} else if marker.Type != models.FixtureUrinal && score < AuditMinScore[marker.Type] && effective < MinVerifyScore[marker.Type] {
			cx, cy = RecenterOnSymbol(gray, px, py, 28)
		}
		snapKey := marker.RoomID + "|" + marker.Type
		for _, pt := range usedSnap[snapKey] {
			if dist2(cx, cy, pt[0], pt[1]) < 24*24 {
				cx, cy = beforeX, beforeY
				break
			}
		}
		usedSnap[snapKey] = append(usedSnap[snapKey], [2]int{cx, cy})

		if shapeSink {
			dropBottom := false
			sinkMargin := 20
			for _, h := range highlights {
				if !strings.HasPrefix(h.RoomID, "10") {
					continue
				}
				x1, y1, x2, y2 := BathroomZoneBounds(h, imgW, imgH, 320, 220, 60, false)
				if cx < x1-sinkMargin || cx > x2+sinkMargin || cy < y1-sinkMargin || cy > y2+sinkMargin {
					continue
				}
				// Hough-circle sink hits (conf 0.55–0.68) often land on noise along the zone bottom edge.
				if cy > y1+int(0.92*float64(y2-y1)) {
					notes = append(notes, auditNote(marker, "dropped", "zone_bottom_noise", beforeX, beforeY, effective))
					dropBottom = true
					break
				}
			}
			if dropBottom {
				continue
			}
		}

		shift := int(math.Hypot(float64(cx-beforeX), float64(cy-beforeY)))
		out := marker
		out.X, out.Y, out.Confidence = cx, cy, effective
		audited = append(audited, out)

		if shift > 4 {
			note := auditNote(marker, "snapped", "", beforeX, beforeY, effective)
			note["shift_px"] = shift
			note["after"] = []int{cx, cy}
			notes = append(notes, note)
		}
	}
	return audited, notes
}

func auditNote(marker models.FixtureMarker, action, reason string, bx, by int, score float64) models.AuditNote {
	n := models.AuditNote{
		"type":    marker.Type,
		"action":  action,
		"before":  []int{bx, by},
		"room_id": marker.RoomID,
	}
	if reason != "" {
		n["reason"] = reason
	}
	if score > 0 {
		n["score"] = math.Round(score*1000) / 1000
	}
	return n
}
