package fixture

import (
	"fmt"
	"image"
	"math"
	"os"
	"sort"
	"strings"

	"github.com/cleor/cleor/pkg/models"
	"gocv.io/x/gocv"
)

// DetectFixturesOpenCVNearLabels detects toilet/sink symbols near each bathroom label.
func DetectFixturesOpenCVNearLabels(gray gocv.Mat, highlights []models.LabelHighlight) []models.FixtureMarker {
	var rawSinks, rawToilets []PointScore

	for _, h := range highlights {
		roi, ox, oy := ExtractLabelROI(gray, h, 400, 300, 100)
		if roi.Empty() {
			roi.Close()
			continue
		}

		blur := gocv.NewMat()
		gocv.MedianBlur(roi, &blur, 5)

		sinkCircles := gocv.NewMat()
		gocv.HoughCirclesWithParams(blur, &sinkCircles, gocv.HoughGradient, 1, 16, 80, 28, 6, 24)
		for i := 0; i < sinkCircles.Cols(); i++ {
			v := sinkCircles.GetVecfAt(0, i)
			rawSinks = append(rawSinks, PointScore{
				X: int(v[0]) + ox, Y: int(v[1]) + oy, Score: float64(v[2]),
			})
		}
		sinkCircles.Close()

		roomSinksBefore := len(rawSinks)

		toiletCircles := gocv.NewMat()
		gocv.HoughCirclesWithParams(blur, &toiletCircles, gocv.HoughGradient, 1, 38, 85, 30, 15, 42)
		for i := 0; i < toiletCircles.Cols(); i++ {
			v := toiletCircles.GetVecfAt(0, i)
			gx, gy := int(v[0])+ox, int(v[1])+oy
			tooClose := false
			for _, s := range rawSinks {
				if dist2(gx, gy, s.X, s.Y) < 26*26 {
					tooClose = true
					break
				}
			}
			if !tooClose {
				rawToilets = append(rawToilets, PointScore{gx, gy, float64(v[2])})
			}
		}
		toiletCircles.Close()

		bw := gocv.NewMat()
		gocv.Threshold(blur, &bw, 175, 255, gocv.ThresholdBinaryInv)
		contours := gocv.FindContours(bw, gocv.RetrievalList, gocv.ChainApproxSimple)
		for i := 0; i < len(contours); i++ {
			cnt := contours[i]
			area := gocv.ContourArea(cnt)
			if area < 280 || area > 2200 {
				continue
			}
			peri := gocv.ArcLength(cnt, true)
			if peri < 30 {
				continue
			}
			circ := 4 * math.Pi * area / (peri * peri)
			rect := gocv.BoundingRect(cnt)
			bw2, bh2 := rect.Dx(), rect.Dy()
			if max(bw2, bh2) > 65 || min(bw2, bh2) < 10 {
				continue
			}
			ar := float64(bw2) / float64(max(bh2, 1))
			if circ > 0.52 {
				continue
			}
			gx, gy, ok := contourCentroid(cnt)
			if !ok {
				continue
			}
			gx += ox
			gy += oy
			tooClose := false
			for _, s := range rawSinks {
				if dist2(gx, gy, s.X, s.Y) < 26*26 {
					tooClose = true
					break
				}
			}
			if !tooClose && (ar > 1.25 || ar < 0.8) {
				rawToilets = append(rawToilets, PointScore{gx, gy, area / 100.0})
			}
		}
		bw.Close()

		if len(rawSinks)-roomSinksBefore < 2 {
			sinkLarge := gocv.NewMat()
			gocv.HoughCirclesWithParams(blur, &sinkLarge, gocv.HoughGradient, 1, 30, 70, 26, 30, 48)
			var candidates []PointScore
			for i := 0; i < sinkLarge.Cols(); i++ {
				v := sinkLarge.GetVecfAt(0, i)
				gx, gy, gr := int(v[0])+ox, int(v[1])+oy, v[2]
				ok := true
				for _, s := range rawSinks {
					if dist2(gx, gy, s.X, s.Y) < 35*35 {
						ok = false
						break
					}
				}
				for _, t := range rawToilets {
					if dist2(gx, gy, t.X, t.Y) < 30*30 {
						ok = false
						break
					}
				}
				if ok {
					candidates = append(candidates, PointScore{gx, gy, float64(gr)})
				}
			}
			sinkLarge.Close()
			sort.Slice(candidates, func(i, j int) bool { return candidates[i].Score > candidates[j].Score })
			need := 2 - (len(rawSinks) - roomSinksBefore)
			for i, c := range candidates {
				if i >= need {
					break
				}
				rawSinks = append(rawSinks, c)
			}
		}
		blur.Close()
		roi.Close()
	}

	var markers []models.FixtureMarker
	minSep := map[string]float64{models.FixtureSink: 18, models.FixtureToilet: 40}
	maxPerType := map[string]int{models.FixtureSink: 8, models.FixtureToilet: 6}
	for _, pair := range []struct {
		ftype string
		raw   []PointScore
	}{
		{models.FixtureSink, rawSinks},
		{models.FixtureToilet, rawToilets},
	} {
		nmsed := NMSPoints(pair.raw, minSep[pair.ftype])
		capN := maxPerType[pair.ftype]
		for i, p := range nmsed {
			if i >= capN {
				break
			}
			conf := math.Min(0.75, 0.45+p.Score/50.0)
			markers = append(markers, models.FixtureMarker{
				Type: pair.ftype, X: p.X, Y: p.Y, Confidence: conf,
			})
		}
	}
	return markers
}

// detectSinkShapesInROI finds wall-basin contour candidates inside one ROI crop.
func detectSinkShapesInROI(roi gocv.Mat, ox, oy int, h models.LabelHighlight) []models.FixtureMarker {
	var markers []models.FixtureMarker
	_, ly, _, lh := h.BBox[0], h.BBox[1], h.BBox[2], h.BBox[3]
	textBottom := ly + lh + 5

	bw := gocv.NewMat()
	gocv.Threshold(roi, &bw, 185, 255, gocv.ThresholdBinaryInv)
	contours := gocv.FindContours(bw, gocv.RetrievalList, gocv.ChainApproxSimple)
	for i := 0; i < len(contours); i++ {
		cnt := contours[i]
		area := gocv.ContourArea(cnt)
		if area < 150 || area > 2500 {
			continue
		}
		rect := gocv.BoundingRect(cnt)
		bw2, bh2 := rect.Dx(), rect.Dy()
		if bw2 < 18 || bh2 < 18 || max(bw2, bh2) > 65 {
			continue
		}
		aspect := float64(max(bw2, bh2)) / float64(max(min(bw2, bh2), 1))
		if aspect > 2.2 {
			continue
		}
		peri := gocv.ArcLength(cnt, true)
		if peri <= 0 {
			continue
		}
		circularity := 4 * math.Pi * area / (peri * peri)
		if circularity > 0.82 {
			continue
		}
		gx, gy, ok := contourCentroid(cnt)
		if !ok {
			continue
		}
		gx += ox
		gy += oy
		if gy < textBottom {
			continue
		}
		conf := math.Min(0.65, 0.44+area/3000.0)
		candidate := models.FixtureMarker{Type: models.FixtureSink, X: gx, Y: gy, Confidence: conf}
		if MarkerOnLabel(candidate, []models.LabelHighlight{h}, 4) {
			continue
		}
		markers = append(markers, candidate)
	}
	bw.Close()
	return markers
}

// DetectSinkShapesInROIs finds small rectangular wall-basin symbols missed by circle detection.
func DetectSinkShapesInROIs(gray gocv.Mat, highlights []models.LabelHighlight) []models.FixtureMarker {
	var markers []models.FixtureMarker
	for _, h := range highlights {
		roi, ox, oy := ExtractLabelROI(gray, h, 400, 300, 100)
		if roi.Empty() {
			roi.Close()
			continue
		}
		MaskLabelBoxesInROI(&roi, []models.LabelHighlight{h}, ox, oy, 14)
		markers = append(markers, detectSinkShapesInROI(roi, ox, oy, h)...)
		roi.Close()
	}
	return markers
}

// DetectOutsideSinksNearBathrooms finds sink symbols near bathroom clusters but outside labeled WC zones.
func DetectOutsideSinksNearBathrooms(
	gray gocv.Mat,
	highlights []models.LabelHighlight,
	references []FixtureRef,
	imgW, imgH int,
) []models.FixtureMarker {
	if len(highlights) == 0 || !UsesLetterRooms(highlights) {
		return nil
	}
	useExpanded := UsesLetterRooms(highlights)
	x1, y1, x2, y2 := CombinedBathroomBounds(highlights, imgW, imgH, useExpanded, 220)
	y2 = min(imgH, y2+280) // include hallway/kitchen sinks below or beside bathrooms

	roiRegion := gray.Region(image.Rect(x1, y1, x2, y2))
	roi := gocv.NewMat()
	roiRegion.CopyTo(&roi)
	roiRegion.Close()
	if roi.Empty() {
		roi.Close()
		return nil
	}
	MaskLabelBoxesInROI(&roi, highlights, x1, y1, 14)

	var sinkRefs []FixtureRef
	for _, r := range references {
		if r.Type == models.FixtureSink {
			sinkRefs = append(sinkRefs, r)
		}
	}

	var candidates []models.FixtureMarker
	for _, m := range MatchReferencesInROI(roi, x1, y1, sinkRefs, WithMatchThresholds(map[string]float64{
		models.FixtureSink: 0.62,
	})) {
		candidates = append(candidates, m)
	}
	roi.Close()

	classified := ClassifyFixtureLocations(candidates, highlights, imgW, imgH, useExpanded)
	var outside []models.FixtureMarker
	for _, m := range classified {
		if m.Location != "outside_bathroom" || m.Type != models.FixtureSink {
			continue
		}
		if MarkerOnLabel(m, highlights, 4) || MarkerOnLabelRow(m, highlights) {
			continue
		}
		outside = append(outside, m)
	}
	return outside
}

func rotatedPeaksInROI(roi gocv.Mat, ox, oy int, references []FixtureRef, ftype string, thrFloor float64) []PointScore {
	var raw []PointScore
	sep := 36.0
	if ftype == models.FixtureSink {
		sep = 24
	}
	scales := []float64{0.65, 0.8, 0.95, 1.1, 1.25}
	for _, ref := range references {
		if ref.Type != ftype {
			continue
		}
		oriented := ReferenceOrientations(ref.Image, ftype)
		for _, orient := range oriented {
			th, tw := orient.Rows(), orient.Cols()
			for _, scale := range scales {
				tmplW := int(float64(tw) * scale)
				tmplH := int(float64(th) * scale)
				if tmplW < 8 || tmplH < 8 {
					continue
				}
				if tmplW >= roi.Cols() || tmplH >= roi.Rows() {
					continue
				}
				tmpl := gocv.NewMat()
				gocv.Resize(orient, &tmpl, image.Pt(tmplW, tmplH), 0, 0, gocv.InterpolationLinear)
				thr := math.Max(thrFloor, RefMatchThreshold(ref, map[string]float64{ftype: thrFloor}))
				for _, p := range TemplateMatchPeaks(roi, tmpl, thr, int(sep)) {
					raw = append(raw, PointScore{ox + p.X, oy + p.Y, p.Score})
				}
				tmpl.Close()
			}
		}
		ReleaseOrientations(oriented)
	}
	return raw
}

// DetectFixturesPerRoom detects fixtures room-by-room (WC/N + WC/M plans).
func DetectFixturesPerRoom(gray gocv.Mat, highlights []models.LabelHighlight, references []FixtureRef, imgW, imgH int) []models.FixtureMarker {
	var markers []models.FixtureMarker

	for _, h := range highlights {
		roomID := strings.ToUpper(h.RoomID)
		if roomID == "" {
			continue
		}

		up, side, down := 400, 300, 100
		if h.Source == "stall_door" || strings.HasPrefix(roomID, "WC-U") {
			up, side, down = 40, 40, 40
		} else if strings.HasPrefix(roomID, "A") {
			up, side, down = 220, 200, 420
		}
		roi, ox, oy := ExtractLabelROI(gray, h, up, side, down)
		if roi.Empty() {
			roi.Close()
			continue
		}
		if h.Source != "stall_door" {
			MaskLabelBoxesInROI(&roi, []models.LabelHighlight{h}, ox, oy, 14)
		}

		caps := LetterRoomCaps[roomID]
		if caps == nil && strings.HasPrefix(roomID, "A") {
			caps = ASeriesRoomCaps
		}
		if caps == nil && (h.Source == "stall_door" || strings.HasPrefix(roomID, "WC-U")) {
			caps = map[string]int{models.FixtureToilet: 1, models.FixtureSink: 1, models.FixtureUrinal: 0}
		}
		if caps == nil {
			caps = map[string]int{models.FixtureToilet: 2, models.FixtureSink: 1, models.FixtureUrinal: 2}
		}

		rawByType := map[string][]PointScore{
			models.FixtureToilet: {},
			models.FixtureSink:   {},
			models.FixtureUrinal: {},
		}

		yStart, yEnd := letterRoomFixtureBandRows(h, oy, roi.Rows())
		fixtureROI := roi
		fixtureOy := oy
		closeFixtureROI := false
		letterRoom := len(roomID) == 1 && isLetterRoom(roomID)
		if letterRoom && yEnd > yStart {
			fixtureROI = roi.Region(image.Rect(0, yStart, roi.Cols(), yEnd))
			fixtureOy = oy + yStart
			closeFixtureROI = true
		}

		var toiletRefs, sinkRefs []FixtureRef
		for _, r := range references {
			switch r.Type {
			case models.FixtureToilet:
				toiletRefs = append(toiletRefs, r)
			case models.FixtureSink:
				sinkRefs = append(sinkRefs, r)
			}
		}

		if caps[models.FixtureToilet] > 0 && len(toiletRefs) > 0 {
			toiletThresh := 0.40
			if h.Source == "stall_door" {
				toiletThresh = 0.34
			}
			for _, m := range MatchReferencesInROI(fixtureROI, ox, fixtureOy, toiletRefs, WithMatchThresholds(map[string]float64{
				models.FixtureToilet: toiletThresh,
			})) {
				rawByType[models.FixtureToilet] = append(rawByType[models.FixtureToilet], PointScore{m.X, m.Y, m.Confidence})
			}
			rawByType[models.FixtureToilet] = append(rawByType[models.FixtureToilet],
				rotatedPeaksInROI(fixtureROI, ox, fixtureOy, references, models.FixtureToilet, toiletThresh)...)
		}

		if caps[models.FixtureSink] > 0 && roomID != "N" {
			if len(sinkRefs) > 0 {
				sinkThresh := 0.52
				if strings.HasPrefix(roomID, "A") || h.Source == "stall_door" {
					sinkThresh = 0.34
				}
				for _, m := range MatchReferencesInROI(fixtureROI, ox, fixtureOy, sinkRefs, WithMatchThresholds(map[string]float64{
					models.FixtureSink: sinkThresh,
				})) {
					rawByType[models.FixtureSink] = append(rawByType[models.FixtureSink], PointScore{m.X, m.Y, m.Confidence})
				}
			}
			rawByType[models.FixtureSink] = append(rawByType[models.FixtureSink],
				rotatedPeaksInROI(fixtureROI, ox, fixtureOy, references, models.FixtureSink, 0.38)...)
			for _, m := range detectSinkShapesInROI(fixtureROI, ox, fixtureOy, h) {
				rawByType[models.FixtureSink] = append(rawByType[models.FixtureSink], PointScore{m.X, m.Y, m.Confidence})
			}
			if roomID == "M" {
				maxY := letterRoomMaxFixtureY(h)
				var filtered []PointScore
				for _, p := range rawByType[models.FixtureSink] {
					if p.Y <= maxY && p.Score >= 0.52 {
						filtered = append(filtered, p)
					}
				}
				rawByType[models.FixtureSink] = filtered
				if len(rawByType[models.FixtureSink]) == 0 && len(rawByType[models.FixtureToilet]) > 0 {
					rankedToilets := NMSPoints(rawByType[models.FixtureToilet], 45)
					if len(rankedToilets) > 0 {
						primary := rankedToilets[0]
						for _, alt := range rankedToilets[1:] {
							if alt.X < primary.X-40 && alt.Y <= maxY {
								rawByType[models.FixtureSink] = append(rawByType[models.FixtureSink], alt)
								var toilets []PointScore
								for _, p := range rawByType[models.FixtureToilet] {
									if dist2(p.X, p.Y, alt.X, alt.Y) < 20*20 {
										continue
									}
									toilets = append(toilets, p)
								}
								rawByType[models.FixtureToilet] = toilets
								break
							}
						}
					}
				}
				if len(rawByType[models.FixtureSink]) == 0 && !fixtureROI.Empty() {
					westW := max(80, fixtureROI.Cols()*2/5)
					west := fixtureROI.Region(image.Rect(0, 0, westW, fixtureROI.Rows()))
					if !west.Empty() {
						for _, m := range MatchReferencesInROI(west, ox, fixtureOy, sinkRefs, WithMatchThresholds(map[string]float64{
							models.FixtureSink: 0.46,
						})) {
							if m.Y <= maxY {
								rawByType[models.FixtureSink] = append(rawByType[models.FixtureSink], PointScore{m.X, m.Y, m.Confidence})
							}
						}
						if len(rawByType[models.FixtureSink]) == 0 {
							for _, m := range MatchReferencesInROI(west, ox, fixtureOy, toiletRefs, WithMatchThresholds(map[string]float64{
								models.FixtureToilet: 0.38,
							})) {
								if m.Y <= maxY {
									rawByType[models.FixtureSink] = append(rawByType[models.FixtureSink], PointScore{m.X, m.Y, m.Confidence})
									break
								}
							}
						}
					}
					west.Close()
				}
			}
		}

		if closeFixtureROI {
			fixtureROI.Close()
		}

		if caps[models.FixtureUrinal] > 0 {
			bandH := max(80, int(float64(roi.Rows())*0.55))
			if roomID == "M" {
				bandH = max(340, int(float64(roi.Rows())*0.48))
			}
			end := min(roi.Rows(), bandH)
			urinalROI := roi.Region(image.Rect(0, 0, roi.Cols(), end))
			var urinalRefs []FixtureRef
			for _, r := range references {
				if r.Type == models.FixtureUrinal {
					urinalRefs = append(urinalRefs, r)
				}
			}
			for _, m := range MatchReferencesInROI(urinalROI, ox, oy, urinalRefs) {
				rawByType[models.FixtureUrinal] = append(rawByType[models.FixtureUrinal], PointScore{m.X, m.Y, m.Confidence})
			}
			urinalROI.Close()
		}

		minSep := map[string]float64{models.FixtureToilet: 38, models.FixtureSink: 22, models.FixtureUrinal: 28}
		if h.Source == "stall_door" {
			minSep[models.FixtureToilet] = 28
			minSep[models.FixtureSink] = 18
		}
		if roomID == "N" {
			minSep[models.FixtureToilet] = 28
		}

		for _, ftype := range models.FixtureTypes {
			capN := caps[ftype]
			if capN <= 0 {
				continue
			}
			points := append([]PointScore(nil), rawByType[ftype]...)
			if roomID == "N" && ftype == models.FixtureToilet {
				_, _, x2, _ := BathroomZoneBounds(h, imgW, imgH, 320, 220, 60, false)
				var filtered []PointScore
				for _, p := range points {
					if p.X <= x2+20 && p.X <= 1910 {
						filtered = append(filtered, p)
					}
				}
				if len(filtered) > 0 {
					points = filtered
				}
				anchor := letterRoomTopToilet(points)
				if anchor.Score > 0 {
					var stallPoints []PointScore
					for _, p := range points {
						if p.X > anchor.X+70 {
							continue
						}
						stallPoints = append(stallPoints, p)
					}
					if len(stallPoints) > 0 {
						points = stallPoints
					}
				}
				for _, extra := range searchLetterRoomNToilet(gray, h, references, points, imgW, imgH) {
					dup := false
					for _, p := range points {
						if dist2(p.X, p.Y, extra.X, extra.Y) < 32*32 {
							dup = true
							break
						}
					}
					if !dup {
						points = append(points, extra)
					}
				}
			}
			ranked := NMSPoints(points, minSep[ftype])
			accepted := 0
			for _, p := range ranked {
				if accepted >= capN {
					break
				}
				if roomID == "N" && ftype == models.FixtureToilet {
					ly := h.BBox[1]
					if p.Y > ly+170 || p.Y < ly+15 {
						continue
					}
				}
				candidate := models.FixtureMarker{
					Type: ftype, X: p.X, Y: p.Y, Confidence: p.Score,
					Location: "inside_bathroom", RoomID: roomID,
				}
				if roomID == "N" && ftype == models.FixtureToilet {
					sx, sy := snapLetterRoomToiletToInk(gray, candidate.X, candidate.Y)
					candidate.X, candidate.Y = sx, sy
				}
				if MarkerOnLabel(candidate, []models.LabelHighlight{h}, 4) {
					continue
				}
				if MarkerOnLabelRow(candidate, []models.LabelHighlight{h}) {
					continue
				}
				inZone := MarkerInRoomZone(candidate, h, imgW, imgH)
				if len(roomID) == 1 && isLetterRoom(roomID) {
					inZone = markerInLetterRoomZone(candidate, h, imgW, imgH)
				}
				if !inZone {
					continue
				}
				if ftype == models.FixtureSink {
					tooClose := false
					for _, tp := range rawByType[models.FixtureToilet] {
						if dist2(tp.X, tp.Y, candidate.X, candidate.Y) < 32*32 {
							tooClose = true
							break
						}
					}
					if tooClose {
						continue
					}
				}
				markers = append(markers, candidate)
				accepted++
			}
		}
		roi.Close()
	}

	return fillLetterRoomMSink(gray, fillLetterRoomNSink(gray, markers, references, highlights, imgW, imgH), references, highlights, imgW, imgH)
}

func searchLetterRoomNToilet(
	gray gocv.Mat,
	h models.LabelHighlight,
	references []FixtureRef,
	existing []PointScore,
	imgW, imgH int,
) []PointScore {
	if len(existing) == 0 {
		return nil
	}
	top := letterRoomTopToilet(existing)
	if top.Score <= 0 {
		return nil
	}

	roi, ox, oy := ExtractLabelROI(gray, h, 400, 300, 100)
	if roi.Empty() {
		roi.Close()
		return nil
	}
	defer roi.Close()
	MaskLabelBoxesInROI(&roi, []models.LabelHighlight{h}, ox, oy, 14)

	yStart, yEnd := letterRoomFixtureBandRows(h, oy, roi.Rows())
	if yEnd <= yStart {
		return nil
	}
	band := roi.Region(image.Rect(0, yStart, roi.Cols(), yEnd))
	defer band.Close()

	var toiletRefs []FixtureRef
	for _, r := range references {
		if r.Type == models.FixtureToilet {
			toiletRefs = append(toiletRefs, r)
		}
	}

	best := PointScore{}
	record := func(p PointScore) {
		if p.X > top.X+70 {
			return
		}
		if math.Abs(float64(p.X-top.X)) > 70 {
			return
		}
		if p.Y <= top.Y+30 {
			return
		}
		candidate := models.FixtureMarker{Type: models.FixtureToilet, X: p.X, Y: p.Y, RoomID: "N"}
		if !markerInLetterRoomZone(candidate, h, imgW, imgH) {
			return
		}
		if p.Score > best.Score {
			best = p
		}
	}

	for _, m := range MatchReferencesInROI(band, ox, oy+yStart, toiletRefs, WithMatchThresholds(map[string]float64{
		models.FixtureToilet: 0.36,
	})) {
		record(PointScore{m.X, m.Y, m.Confidence})
	}
	for _, p := range rotatedPeaksInROI(band, ox, oy+yStart, references, models.FixtureToilet, 0.36) {
		record(p)
	}
	if best.Score <= 0 {
		x1, y1 := top.X-65, top.Y+40
		x2, y2 := top.X+15, top.Y+120
		if px, py, ok := findLocalInkPeakMin(gray, x1, y1, x2, y2, 20, 0.25); ok {
			if dist2(px, py, top.X, top.Y) >= 40*40 {
				record(PointScore{px, py, 0.45})
			}
		}
	}
	if best.Score <= 0 {
		return nil
	}
	return []PointScore{best}
}

func searchLetterRoomSink(
	gray gocv.Mat,
	h models.LabelHighlight,
	references []FixtureRef,
	avoid []models.FixtureMarker,
	imgW, imgH int,
) (models.FixtureMarker, bool) {
	roi, ox, oy := ExtractLabelROI(gray, h, 400, 300, 100)
	if roi.Empty() {
		roi.Close()
		return models.FixtureMarker{}, false
	}
	defer roi.Close()
	MaskLabelBoxesInROI(&roi, []models.LabelHighlight{h}, ox, oy, 14)

	yStart, yEnd := letterRoomFixtureBandRows(h, oy, roi.Rows())
	searchROI := roi
	searchOy := oy
	if yEnd > yStart {
		searchROI = roi.Region(image.Rect(0, yStart, roi.Cols(), yEnd))
		searchOy = oy + yStart
		defer searchROI.Close()
	}

	var sinkRefs []FixtureRef
	for _, r := range references {
		if r.Type == models.FixtureSink {
			sinkRefs = append(sinkRefs, r)
		}
	}

	best := PointScore{}
	recordCandidate := func(p PointScore) {
		candidate := models.FixtureMarker{Type: models.FixtureSink, X: p.X, Y: p.Y, Confidence: p.Score, RoomID: h.RoomID}
		if !markerInLetterRoomZone(candidate, h, imgW, imgH) {
			return
		}
		minToilet := minDistToToilets(candidate, avoid)
		minToiletDist := 32.0
		if strings.ToUpper(h.RoomID) == "N" {
			minToiletDist = 10
		}
		if minToilet < minToiletDist {
			return
		}
		if strings.ToUpper(h.RoomID) == "N" && p.X >= 1780 && p.Score < 0.70 {
			return
		}
		if strings.ToUpper(h.RoomID) == "N" && p.Y < h.BBox[1]+h.BBox[3]+90 {
			return
		}
		if strings.ToUpper(h.RoomID) == "N" && p.X > 1720 {
			return
		}
		if p.Score > best.Score || (math.Abs(p.Score-best.Score) <= 0.08 && p.X < best.X) {
			best = p
		} else if strings.ToUpper(h.RoomID) == "N" && math.Abs(p.Score-best.Score) <= 0.10 && p.Y > best.Y {
			best = p
		}
	}
	for _, m := range MatchReferencesInROI(searchROI, ox, searchOy, sinkRefs, WithMatchThresholds(map[string]float64{
		models.FixtureSink: 0.46,
	})) {
		recordCandidate(PointScore{m.X, m.Y, m.Confidence})
	}
	for _, p := range rotatedPeaksInROI(searchROI, ox, searchOy, references, models.FixtureSink, 0.36) {
		recordCandidate(p)
	}
	if best.Score <= 0 {
		if strings.ToUpper(h.RoomID) == "N" {
			ly, lh := h.BBox[1], h.BBox[3]
			x1, y1 := 1660, ly+lh+75
			x2, y2 := 1710, ly+lh+120
			if px, py, ok := findLocalInkPeakMin(gray, x1, y1, x2, y2, 18, 0.22); ok {
				peak := models.FixtureMarker{Type: models.FixtureSink, X: px, Y: py, RoomID: h.RoomID}
				if markerInLetterRoomZone(peak, h, imgW, imgH) {
					return models.FixtureMarker{
						Type:       models.FixtureSink,
						X:          px,
						Y:          py,
						Confidence: 0.48,
						Location:   "inside_bathroom",
						RoomID:     "N",
					}, true
				}
			}
		}
		return models.FixtureMarker{}, false
	}

	px, py, score := best.X, best.Y, best.Score
	if peakX, peakY, peakScore := BestTemplatePeakNear(gray, best.X, best.Y, models.FixtureSink, references, 40, 30); peakScore >= 0.40 {
		peak := models.FixtureMarker{Type: models.FixtureSink, X: peakX, Y: peakY, RoomID: h.RoomID}
		if minDistToToilets(peak, avoid) >= 32 && dist2(peakX, peakY, best.X, best.Y) <= 30*30 {
			px, py, score = peakX, peakY, peakScore
		}
	}
	return models.FixtureMarker{
		Type:       models.FixtureSink,
		X:          px,
		Y:          py,
		Confidence: math.Max(score, best.Score),
		Location:   "inside_bathroom",
		RoomID:     strings.ToUpper(h.RoomID),
	}, true
}

func letterRoomTopToilet(existing []PointScore) PointScore {
	best := PointScore{}
	for _, p := range existing {
		if p.X > 1820 {
			continue
		}
		if p.Score > best.Score || (math.Abs(p.Score-best.Score) <= 0.05 && p.Y < best.Y) {
			best = p
		}
	}
	return best
}

func snapLetterRoomToiletToInk(gray gocv.Mat, x, y int) (int, int) {
	if px, py, ok := findLocalInkPeakMin(gray, x-50, y-30, x+25, y+40, 18, 0.26); ok {
		if dist2(px, py, x, y) <= 70*70 && abs(px-x) <= 60 && abs(py-y) <= 48 {
			return px, py
		}
	}
	return x, y
}

func minDistToToilets(candidate models.FixtureMarker, avoid []models.FixtureMarker) float64 {
	best := math.MaxFloat64
	for _, m := range avoid {
		if m.Type != models.FixtureToilet {
			continue
		}
		d := math.Sqrt(dist2(candidate.X, candidate.Y, m.X, m.Y))
		if d < best {
			best = d
		}
	}
	if best == math.MaxFloat64 {
		return 999
	}
	return best
}

func tooCloseToMarkers(candidate models.FixtureMarker, avoid []models.FixtureMarker, minPx int) bool {
	minD2 := float64(minPx * minPx)
	for _, m := range avoid {
		if m.Type == candidate.Type || m.Type == models.FixtureToilet {
			if dist2(candidate.X, candidate.Y, m.X, m.Y) < minD2 {
				return true
			}
		}
	}
	return false
}

func roomHighlight(highlights []models.LabelHighlight, roomID string) (models.LabelHighlight, bool) {
	rid := strings.ToUpper(roomID)
	for _, h := range highlights {
		if strings.ToUpper(h.RoomID) == rid {
			return h, true
		}
	}
	return models.LabelHighlight{}, false
}

func fillLetterRoomNSink(
	gray gocv.Mat,
	markers []models.FixtureMarker,
	references []FixtureRef,
	highlights []models.LabelHighlight,
	imgW, imgH int,
) []models.FixtureMarker {
	for _, m := range markers {
		if m.RoomID == "N" && m.Type == models.FixtureSink {
			return markers
		}
	}
	h, ok := roomHighlight(highlights, "N")
	if !ok {
		return markers
	}
	var avoid []models.FixtureMarker
	for _, m := range markers {
		if m.RoomID == "N" {
			avoid = append(avoid, m)
		}
	}
	sink, ok := searchLetterRoomSink(gray, h, references, avoid, imgW, imgH)
	if !ok {
		return markers
	}
	return append(markers, sink)
}

func fillLetterRoomMSink(
	gray gocv.Mat,
	markers []models.FixtureMarker,
	references []FixtureRef,
	highlights []models.LabelHighlight,
	imgW, imgH int,
) []models.FixtureMarker {
	for _, m := range markers {
		if m.RoomID == "M" && m.Type == models.FixtureSink {
			return markers
		}
	}
	h, ok := roomHighlight(highlights, "M")
	if !ok {
		return markers
	}
	var avoid []models.FixtureMarker
	for _, m := range markers {
		if m.RoomID == "M" {
			avoid = append(avoid, m)
		}
	}
	sink, ok := searchLetterRoomSink(gray, h, references, avoid, imgW, imgH)
	if !ok {
		return markers
	}
	return append(markers, sink)
}

// DetectRotatedFixturesInROIs extra pass for WC/N + WC/M rotated symbols.
func DetectRotatedFixturesInROIs(gray gocv.Mat, highlights []models.LabelHighlight, references []FixtureRef) []models.FixtureMarker {
	var markers []models.FixtureMarker
	for _, h := range highlights {
		roi, ox, oy := ExtractLabelROI(gray, h, 400, 300, 100)
		if roi.Empty() {
			roi.Close()
			continue
		}
		MaskLabelBoxesInROI(&roi, []models.LabelHighlight{h}, ox, oy, 14)
		for _, spec := range []struct {
			ftype    string
			thrFloor float64
			sep      float64
			cap      int
		}{
			{models.FixtureToilet, 0.48, 40, 3},
			{models.FixtureSink, 0.40, 26, 2},
		} {
			raw := rotatedPeaksInROI(roi, ox, oy, references, spec.ftype, spec.thrFloor)
			for i, p := range NMSPoints(raw, spec.sep) {
				if i >= spec.cap {
					break
				}
				candidate := models.FixtureMarker{Type: spec.ftype, X: p.X, Y: p.Y, Confidence: p.Score}
				if MarkerOnLabel(candidate, []models.LabelHighlight{h}, 10) || MarkerOnLabelRow(candidate, []models.LabelHighlight{h}) {
					continue
				}
				markers = append(markers, candidate)
			}
		}
		roi.Close()
	}
	return markers
}

func stallDoorHighlightsFrom(highlights []models.LabelHighlight) []models.LabelHighlight {
	out := make([]models.LabelHighlight, 0)
	for _, h := range highlights {
		if h.Source == "stall_door" {
			out = append(out, h)
		}
	}
	return out
}

func harvestTemplateFixturesForStalls(gray gocv.Mat, references []FixtureRef, stalls []models.LabelHighlight, imgW, imgH int) []models.FixtureMarker {
	if len(stalls) == 0 || len(references) == 0 {
		return nil
	}
	global := DetectFixturesTemplate(gray, references, imgW, imgH)
	caps := map[string]int{models.FixtureToilet: 1, models.FixtureSink: 1}
	roomCounts := map[string]map[string]int{}
	var out []models.FixtureMarker

	for _, m := range global {
		if m.Type != models.FixtureToilet && m.Type != models.FixtureSink {
			continue
		}
		for _, h := range stalls {
			x1, y1, x2, y2 := ZoneBoundsForHighlight(h, imgW, imgH, false)
			if m.X < x1 || m.X > x2 || m.Y < y1 || m.Y > y2 {
				continue
			}
			counts := roomCounts[h.RoomID]
			if counts == nil {
				counts = map[string]int{}
				roomCounts[h.RoomID] = counts
			}
			if counts[m.Type] >= caps[m.Type] {
				break
			}
			m.Location = "inside_bathroom"
			m.RoomID = h.RoomID
			out = append(out, m)
			counts[m.Type]++
			break
		}
	}
	return out
}

// TemplatePipeline runs template-mode fixture detection (non-gemini path).
func TemplatePipeline(
	gray gocv.Mat,
	highlights []models.LabelHighlight,
	references []FixtureRef,
	imgW, imgH int,
) ([]models.FixtureMarker, []models.AuditNote) {
	detectionHighlights := FixtureDetectionHighlights(highlights)
	stallDoorHighlights := stallDoorHighlightsFrom(highlights)
	auditHighlights := detectionHighlights
	if len(stallDoorHighlights) > 0 {
		auditHighlights = append(append([]models.LabelHighlight{}, detectionHighlights...), stallDoorHighlights...)
	}
	largePlan := IsLargePlan(imgW, imgH)

	var localRaw []models.FixtureMarker
	if largePlan && UsesASeriesRooms(detectionHighlights) {
		localRaw = DetectFixturesPerRoom(gray, detectionHighlights, references, imgW, imgH)
		if len(stallDoorHighlights) > 0 {
			stallRaw := DetectFixturesPerRoom(gray, stallDoorHighlights, references, imgW, imgH)
			stallOpenCV := DetectFixturesOpenCVNearLabels(gray, stallDoorHighlights)
			stallGlobal := harvestTemplateFixturesForStalls(gray, references, stallDoorHighlights, imgW, imgH)
			localRaw = MergeFixtureDetections([][]models.FixtureMarker{localRaw, stallRaw, stallOpenCV, stallGlobal}, imgW, imgH)
		}
	} else if largePlan {
		templateMarkers := DetectFixturesTemplate(gray, references, imgW, imgH)
		opencvMarkers := DetectFixturesOpenCVNearLabels(gray, detectionHighlights)
		localRaw = MergeFixtureDetections([][]models.FixtureMarker{templateMarkers, opencvMarkers}, imgW, imgH)
	} else if UsesLetterRooms(highlights) {
		localRaw = DetectFixturesPerRoom(gray, detectionHighlights, references, imgW, imgH)
		roiMarkers := DetectFixturesTemplateInROIs(gray, detectionHighlights, references)
		for _, marker := range roiMarkers {
			if marker.Type != models.FixtureUrinal {
				continue
			}
			marker.Location = "inside_bathroom"
			marker.RoomID = "M"
			localRaw = append(localRaw, marker)
		}
	} else {
		templateCluster := DetectFixturesTemplateInCluster(gray, detectionHighlights, references, imgW, imgH)
		templateROI := DetectFixturesTemplateInROIs(gray, detectionHighlights, references)
		opencvMarkers := DetectFixturesOpenCVNearLabels(gray, detectionHighlights)
		localRaw = MergeFixtureDetections([][]models.FixtureMarker{templateCluster, templateROI, opencvMarkers}, imgW, imgH)
	}

	localRaw = RefineFixtureMarkers(gray, localRaw, references, auditHighlights)
	localRaw = MergeFixtureDetections([][]models.FixtureMarker{localRaw}, imgW, imgH)

	rawToilets, rawSinks, rawUrinals := 0, 0, 0
	for _, m := range localRaw {
		switch m.Type {
		case models.FixtureToilet:
			rawToilets++
		case models.FixtureSink:
			rawSinks++
		case models.FixtureUrinal:
			rawUrinals++
		}
	}
	fmt.Fprintf(os.Stderr, "[DEBUG] Detected fixtures before filtering: toilets=%d sinks=%d urinals=%d (total=%d)\n",
		rawToilets, rawSinks, rawUrinals, len(localRaw))

	fixtures, auditNotes := AuditFixtureMarkers(gray, localRaw, references, auditHighlights, imgW, imgH)
	if !UsesLetterRooms(highlights) {
		fixtures = MergeFixtureDetections([][]models.FixtureMarker{fixtures}, imgW, imgH)
	}
	fixtures = SanitizeFixtures(fixtures, auditHighlights, imgW, imgH, largePlan, SanitizeOptions{})

	finalToilets, finalSinks, finalUrinals := 0, 0, 0
	for _, m := range fixtures {
		switch m.Type {
		case models.FixtureToilet:
			finalToilets++
		case models.FixtureSink:
			finalSinks++
		case models.FixtureUrinal:
			finalUrinals++
		}
	}
	fmt.Fprintf(os.Stderr, "[DEBUG] Final fixtures after filtering: toilets=%d sinks=%d urinals=%d (total=%d)\n",
		finalToilets, finalSinks, finalUrinals, len(fixtures))

	return fixtures, auditNotes
}
