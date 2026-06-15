package fixture

import (
	"image"
	"math"
	"strings"

	"github.com/cleor/cleor/pkg/models"
	"gocv.io/x/gocv"
)

// PlanAreaZoneBounds returns a search/assignment zone around a plan area label.
func PlanAreaZoneBounds(area models.PlanArea, imgW, imgH int) (x1, y1, x2, y2 int) {
	lx, ly, lw, lh := area.BBox[0], area.BBox[1], area.BBox[2], area.BBox[3]
	cx, cy := lx+lw/2, ly+lh/2
	scale := PlanScaleFactor(imgW, imgH)
	side := int(220 * scale)
	down := int(380 * scale)
	up := int(60 * scale)
	x1 = max(0, cx-side)
	x2 = min(imgW, cx+side)
	y1 = max(0, cy-up)
	y2 = min(imgH, cy+down)
	return x1, y1, x2, y2
}

// AssignFixtureAreas sets area_id, area_name, and area_kind on each fixture marker.
func AssignFixtureAreas(
	fixtures []models.FixtureMarker,
	bathroomHighlights []models.LabelHighlight,
	planAreas []models.PlanArea,
	imgW, imgH int,
) []models.FixtureMarker {
	bathroomNames := make(map[string]string)
	for _, h := range bathroomHighlights {
		id := strings.ToUpper(h.RoomID)
		if id == "" {
			continue
		}
		name := h.Label
		if name == "" {
			name = "WC " + id
		}
		bathroomNames[id] = name
	}

	out := make([]models.FixtureMarker, len(fixtures))
	for i, f := range fixtures {
		m := f
		if m.Location == "inside_bathroom" && m.RoomID != "" {
			rid := strings.ToUpper(m.RoomID)
			m.AreaID = rid
			m.AreaKind = "bathroom"
			if name, ok := bathroomNames[rid]; ok {
				m.AreaName = name
			} else {
				m.AreaName = "WC " + rid
			}
			out[i] = m
			continue
		}

		bestArea := ""
		bestName := ""
		bestDist := math.MaxFloat64
		for _, area := range planAreas {
			ax1, ay1, ax2, ay2 := PlanAreaZoneBounds(area, imgW, imgH)
			if m.X < ax1 || m.X > ax2 || m.Y < ay1 || m.Y > ay2 {
				continue
			}
			acx := area.BBox[0] + area.BBox[2]/2
			acy := area.BBox[1] + area.BBox[3]/2
			d := math.Hypot(float64(m.X-acx), float64(m.Y-acy))
			if d < bestDist {
				bestDist = d
				bestArea = area.ID
				bestName = area.Name
			}
		}
		if bestArea != "" {
			m.AreaID = bestArea
			m.AreaName = bestName
			m.AreaKind = "room"
		} else {
			m.AreaID = "other"
			m.AreaName = "Other / unlabeled"
			m.AreaKind = "other"
		}
		out[i] = m
	}
	return out
}

// DetectPlanAreaFixtures finds toilets/sinks inside OCR-labeled non-bathroom plan areas.
func DetectPlanAreaFixtures(
	gray gocv.Mat,
	planAreas []models.PlanArea,
	references []FixtureRef,
	bathroomHighlights []models.LabelHighlight,
	imgW, imgH int,
) []models.FixtureMarker {
	var sinkRefs, toiletRefs []FixtureRef
	for _, r := range references {
		switch r.Type {
		case models.FixtureSink:
			sinkRefs = append(sinkRefs, r)
		case models.FixtureToilet:
			toiletRefs = append(toiletRefs, r)
		}
	}

	var markers []models.FixtureMarker
	for _, area := range planAreas {
		x1, y1, x2, y2 := PlanAreaZoneBounds(area, imgW, imgH)
		roiRegion := gray.Region(image.Rect(x1, y1, x2, y2))
		roi := gocv.NewMat()
		roiRegion.CopyTo(&roi)
		roiRegion.Close()
		if roi.Empty() {
			roi.Close()
			continue
		}

		var sinks, toilets []PointScore
		for _, m := range MatchReferencesInROI(roi, x1, y1, sinkRefs, WithMatchThresholds(map[string]float64{
			models.FixtureSink: 0.50,
		})) {
			sinks = append(sinks, PointScore{m.X, m.Y, m.Confidence})
		}
		for _, m := range MatchReferencesInROI(roi, x1, y1, toiletRefs, WithMatchThresholds(map[string]float64{
			models.FixtureToilet: 0.42,
		})) {
			toilets = append(toilets, PointScore{m.X, m.Y, m.Confidence})
		}
		sinks = append(sinks, rotatedPeaksInROI(roi, x1, y1, references, models.FixtureSink, 0.38)...)
		toilets = append(toilets, rotatedPeaksInROI(roi, x1, y1, references, models.FixtureToilet, 0.40)...)

		for i, p := range NMSPoints(sinks, 24) {
			if i >= 2 {
				break
			}
			candidate := models.FixtureMarker{
				Type: models.FixtureSink, X: p.X, Y: p.Y, Confidence: p.Score,
				Location: "outside_bathroom", AreaID: area.ID, AreaName: area.Name, AreaKind: "room",
			}
			if MarkerOnLabel(candidate, bathroomHighlights, 6) {
				continue
			}
			markers = append(markers, candidate)
		}
		for i, p := range NMSPoints(toilets, 32) {
			if i >= 2 {
				break
			}
			candidate := models.FixtureMarker{
				Type: models.FixtureToilet, X: p.X, Y: p.Y, Confidence: p.Score,
				Location: "outside_bathroom", AreaID: area.ID, AreaName: area.Name, AreaKind: "room",
			}
			if MarkerOnLabel(candidate, bathroomHighlights, 6) {
				continue
			}
			markers = append(markers, candidate)
		}
		roi.Close()
	}
	return markers
}
