package review

import (
	"fmt"
	"math"
	"strings"

	"github.com/cleor/cleor/internal/config"
	"github.com/cleor/cleor/pkg/models"
)

const (
	defaultPad  = 20
	minBBoxW    = 280
	minBBoxH    = 220
)

// MinFixtureMarkerConfidence is the minimum detection score to trust fixture x/y.
var MinFixtureMarkerConfidence = 0.5

func init() {
	config.LoadEnvFile(config.DefaultEnvFile)
	MinFixtureMarkerConfidence = config.EnvFloat("MIN_FIXTURE_CONFIDENCE", 0.5)
}

type roomBounds struct {
	x, y, w, h int
}

// EnsureRoomBBox expands label-sized boxes so markers can spread inside the room.
func EnsureRoomBBox(bbox [4]int) [4]int {
	x, y, w, h := bbox[0], bbox[1], bbox[2], bbox[3]
	if w <= 0 || h <= 0 {
		return [4]int{x, y, minBBoxW, minBBoxH}
	}
	if w >= minBBoxW && h >= minBBoxH {
		return bbox
	}
	cx := x + w/2
	cy := y + h/2
	nw := maxInt(w, minBBoxW)
	nh := maxInt(h, minBBoxH)
	return [4]int{cx - nw/2, cy - nh/2, nw, nh}
}

func boundsForRoom(bbox [4]int, polygon [][2]int) roomBounds {
	expanded := EnsureRoomBBox(bbox)
	if len(polygon) >= 3 {
		minX, minY := polygon[0][0], polygon[0][1]
		maxX, maxY := minX, minY
		for _, p := range polygon[1:] {
			if p[0] < minX {
				minX = p[0]
			}
			if p[1] < minY {
				minY = p[1]
			}
			if p[0] > maxX {
				maxX = p[0]
			}
			if p[1] > maxY {
				maxY = p[1]
			}
		}
		return roomBounds{minX, minY, maxX - minX, maxY - minY}
	}
	return roomBounds{expanded[0], expanded[1], expanded[2], expanded[3]}
}

func pointInPolygon(x, y int, polygon [][2]int) bool {
	if len(polygon) < 3 {
		return true
	}
	inside := false
	j := len(polygon) - 1
	for i := 0; i < len(polygon); i++ {
		xi, yi := polygon[i][0], polygon[i][1]
		xj, yj := polygon[j][0], polygon[j][1]
		if (yi > y) != (yj > y) && x < (xj-xi)*(y-yi)/(yj-yi)+xi {
			inside = !inside
		}
		j = i
	}
	return inside
}

func hasFixtureCoordinates(f models.FixtureMarker) bool {
	if f.Type != models.FixtureToilet && f.Type != models.FixtureSink && f.Type != models.FixtureUrinal {
		return false
	}
	return !(f.X == 0 && f.Y == 0)
}

func isUsableFixtureDetection(f models.FixtureMarker) bool {
	if !hasFixtureCoordinates(f) {
		return false
	}
	// Confidence 0 means unset in template pipeline output — coordinates are still authoritative.
	if f.Confidence > 0 && f.Confidence < MinFixtureMarkerConfidence {
		return false
	}
	return true
}

// fixturesForRoom returns annotation fixtures assigned to a bathroom room.
func fixturesForRoom(meta models.AnnotationMetadata, roomID string, polygon [][2]int) []models.FixtureMarker {
	rid := strings.ToUpper(strings.TrimSpace(roomID))
	out := make([]models.FixtureMarker, 0)
	for _, f := range meta.Fixtures {
		if f.Location != "" && f.Location != "inside_bathroom" {
			continue
		}
		fRoom := strings.ToUpper(strings.TrimSpace(f.RoomID))
		fArea := strings.ToUpper(strings.TrimSpace(f.AreaID))
		inRoom := fRoom == rid || fArea == rid
		if !inRoom && len(polygon) >= 3 && hasFixtureCoordinates(f) {
			inRoom = pointInPolygon(f.X, f.Y, polygon)
		}
		if !inRoom {
			continue
		}
		out = append(out, f)
	}
	return out
}

// GenerateMarkersForRoom places review markers on detected fixture coordinates when
// available, falling back to grid layout only for missing or low-confidence detections.
func GenerateMarkersForRoom(roomID string, roomFixtures []models.FixtureMarker, counts models.ReviewRoomCounts, bbox [4]int, polygon [][2]int) []models.ReviewMarker {
	usable := make([]models.FixtureMarker, 0, len(roomFixtures))
	for _, f := range roomFixtures {
		if isUsableFixtureDetection(f) {
			usable = append(usable, f)
		}
	}

	if len(usable) > 0 {
		typeIdx := map[string]int{
			models.FixtureToilet: 0,
			models.FixtureSink:   0,
			models.FixtureUrinal: 0,
		}
		markers := make([]models.ReviewMarker, 0, len(usable))
		for _, f := range usable {
			i := typeIdx[f.Type]
			typeIdx[f.Type] = i + 1
			conf := f.Confidence
			markers = append(markers, models.ReviewMarker{
				ID:         fmt.Sprintf("det-%s-%s-%d", roomID, f.Type, i),
				Type:       f.Type,
				X:          f.X,
				Y:          f.Y,
				Confidence: conf,
				Source:     "ai",
				RoomID:     roomID,
			})
		}

		placed := map[string]int{
			models.FixtureToilet: 0,
			models.FixtureSink:   0,
			models.FixtureUrinal: 0,
		}
		for _, m := range markers {
			placed[m.Type]++
		}
		deficits := models.ReviewRoomCounts{
			Toilet: maxInt(0, counts.Toilet-placed[models.FixtureToilet]),
			Sink:   maxInt(0, counts.Sink-placed[models.FixtureSink]),
			Urinal: maxInt(0, counts.Urinal-placed[models.FixtureUrinal]),
		}
		deficitTotal := deficits.Toilet + deficits.Sink + deficits.Urinal
		if deficitTotal > 0 {
			markers = append(markers, GenerateMarkersFromCounts(roomID, deficits, bbox, polygon)...)
		}
		return markers
	}

	total := counts.Toilet + counts.Sink + counts.Urinal
	if total > 0 {
		return GenerateMarkersFromCounts(roomID, counts, bbox, polygon)
	}
	return nil
}

// GenerateMarkersFromCounts places editable markers from per-room AI counts.
// Positions are a starting layout inside the room; the user adjusts during review.
func GenerateMarkersFromCounts(roomID string, counts models.ReviewRoomCounts, bbox [4]int, polygon [][2]int) []models.ReviewMarker {
	b := boundsForRoom(bbox, polygon)
	if b.w <= 0 || b.h <= 0 {
		return nil
	}

	total := counts.Toilet + counts.Sink + counts.Urinal
	if total == 0 {
		return nil
	}

	cols := int(math.Ceil(math.Sqrt(float64(total))))
	if cols < 1 {
		cols = 1
	}
	rows := int(math.Ceil(float64(total) / float64(cols)))

	pad := defaultPad
	innerW := maxInt(1, b.w-pad*2)
	innerH := maxInt(1, b.h-pad*2)
	spacingX := 0
	spacingY := 0
	if cols > 1 {
		spacingX = innerW / (cols - 1)
	}
	if rows > 1 {
		spacingY = innerH / (rows - 1)
	}

	markers := make([]models.ReviewMarker, 0, total)
	idx := 0

	entries := []struct {
		t string
		n int
	}{
		{models.FixtureToilet, counts.Toilet},
		{models.FixtureSink, counts.Sink},
		{models.FixtureUrinal, counts.Urinal},
	}

	for _, e := range entries {
		for i := 0; i < e.n; i++ {
			col := idx % cols
			row := idx / cols
			x := b.x + pad + col*spacingX
			y := b.y + pad + row*spacingY

			if len(polygon) >= 3 && !pointInPolygon(x, y, polygon) {
				fallback := 48
				if spacingX > 0 && spacingX < fallback {
					fallback = spacingX
				}
				if spacingY > 0 && spacingY < fallback {
					fallback = spacingY
				}
				x = b.x + b.w/2 + int(math.Round((float64(col)-float64(cols-1)/2)*float64(fallback)))
				y = b.y + b.h/2 + int(math.Round((float64(row)-float64(rows-1)/2)*float64(fallback)))
			}

			x = clampInt(x, b.x+pad, b.x+b.w-pad)
			y = clampInt(y, b.y+pad, b.y+b.h-pad)

			markers = append(markers, models.ReviewMarker{
				ID:     fmt.Sprintf("gen-%s-%s-%d", roomID, e.t, i),
				Type:   e.t,
				X:      x,
				Y:      y,
				Source: "ai",
				RoomID: roomID,
			})
			idx++
		}
	}
	return markers
}

func aiCountsForRoom(rid string, meta models.AnnotationMetadata) models.ReviewRoomCounts {
	if bc, ok := meta.ByRoom[rid]; ok {
		return models.ReviewRoomCounts{
			Toilet: bc[models.FixtureToilet],
			Sink:   bc[models.FixtureSink],
			Urinal: bc[models.FixtureUrinal],
		}
	}
	return models.ReviewRoomCounts{}
}

func clampInt(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

// RoomLabelPos returns the label pin position for a room.
func RoomLabelPos(room models.ReviewRoom) (int, int) {
	if room.LabelX != 0 || room.LabelY != 0 {
		return room.LabelX, room.LabelY
	}
	x, y, w, h := room.BBox[0], room.BBox[1], room.BBox[2], room.BBox[3]
	return x + w/2, y + h/2
}
