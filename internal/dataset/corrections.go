package dataset

import (
	"math"

	"github.com/cleor/cleor/pkg/models"
)

// ProjectCorrections captures detection vs approved deltas for training.
type ProjectCorrections struct {
	ProjectID  string           `json:"project_id"`
	ExportedAt string           `json:"exported_at"`
	Rooms      []RoomCorrections  `json:"rooms"`
}

// RoomCorrections is the delta between AI draft and human-approved truth.
type RoomCorrections struct {
	RoomID         string              `json:"room_id"`
	BBoxChanged    *BBoxChange         `json:"bbox_changed,omitempty"`
	MarkersAdded   []MarkerChange      `json:"markers_added,omitempty"`
	MarkersRemoved []MarkerChange      `json:"markers_removed,omitempty"`
	MarkersMoved   []MarkerMove        `json:"markers_moved,omitempty"`
	TypeChanges    []MarkerTypeChange  `json:"type_changes,omitempty"`
}

type BBoxChange struct {
	From [4]int `json:"from"`
	To   [4]int `json:"to"`
}

type MarkerChange struct {
	Type string `json:"type"`
	X    int    `json:"x"`
	Y    int    `json:"y"`
}

type MarkerMove struct {
	Type   string `json:"type"`
	FromX  int    `json:"from_x"`
	FromY  int    `json:"from_y"`
	ToX    int    `json:"to_x"`
	ToY    int    `json:"to_y"`
	Delta  float64 `json:"delta_px"`
}

type MarkerTypeChange struct {
	FromType string `json:"from_type"`
	ToType   string `json:"to_type"`
	X        int    `json:"x"`
	Y        int    `json:"y"`
}

func buildRoomCorrections(review models.ReviewProject, room models.ReviewRoom) RoomCorrections {
	out := RoomCorrections{RoomID: room.RoomID}
	aiMarkers := aiMarkersForRoom(review.AISnapshot, room.RoomID)
	aiBBox := aiBBoxForRoom(review.AISnapshot, room.RoomID)

	if !bboxEqual(aiBBox, room.BBox) && aiBBox[2] > 0 {
		out.BBoxChanged = &BBoxChange{From: aiBBox, To: room.BBox}
	}

	aiByKey := map[string]models.ReviewMarker{}
	for _, m := range aiMarkers {
		key := markerKey(m.Type, m.X, m.Y)
		aiByKey[key] = m
	}

	for _, m := range room.Markers {
		if m.Source == "user" {
			out.MarkersAdded = append(out.MarkersAdded, MarkerChange{Type: m.Type, X: m.X, Y: m.Y})
			continue
		}
		key := markerKey(m.Type, m.X, m.Y)
		if _, ok := aiByKey[key]; !ok {
			// try nearest ai marker of same type
			if ai := nearestMarker(aiMarkers, m.Type, m.X, m.Y, 48); ai != nil {
				if ai.Type != m.Type {
					out.TypeChanges = append(out.TypeChanges, MarkerTypeChange{
						FromType: ai.Type, ToType: m.Type, X: m.X, Y: m.Y,
					})
				} else if dist(ai.X, ai.Y, m.X, m.Y) > 8 {
					out.MarkersMoved = append(out.MarkersMoved, MarkerMove{
						Type: m.Type, FromX: ai.X, FromY: ai.Y, ToX: m.X, ToY: m.Y,
						Delta: dist(ai.X, ai.Y, m.X, m.Y),
					})
				}
			} else {
				out.MarkersAdded = append(out.MarkersAdded, MarkerChange{Type: m.Type, X: m.X, Y: m.Y})
			}
		}
	}

	for _, ai := range aiMarkers {
		if nearestMarker(room.Markers, ai.Type, ai.X, ai.Y, 48) == nil {
			out.MarkersRemoved = append(out.MarkersRemoved, MarkerChange{Type: ai.Type, X: ai.X, Y: ai.Y})
		}
	}
	return out
}

func aiMarkersForRoom(meta models.AnnotationMetadata, roomID string) []models.ReviewMarker {
	var out []models.ReviewMarker
	rid := roomID
	for i, f := range meta.Fixtures {
		if f.RoomID != rid || f.Location != "inside_bathroom" {
			continue
		}
		out = append(out, models.ReviewMarker{
			ID:         fmtID("ai", i),
			Type:       f.Type,
			X:          f.X,
			Y:          f.Y,
			Confidence: f.Confidence,
			Source:     "ai",
			RoomID:     rid,
		})
	}
	return out
}

func aiBBoxForRoom(meta models.AnnotationMetadata, roomID string) [4]int {
	for _, h := range meta.BathroomLabels {
		if h.RoomID == roomID {
			return h.BBox
		}
	}
	return [4]int{}
}

func fmtID(prefix string, i int) string {
	return prefix + "-" + itoa(i)
}

func itoa(i int) string {
	if i == 0 {
		return "0"
	}
	var b [20]byte
	n := len(b)
	neg := i < 0
	if neg {
		i = -i
	}
	for i > 0 {
		n--
		b[n] = byte('0' + i%10)
		i /= 10
	}
	if neg {
		n--
		b[n] = '-'
	}
	return string(b[n:])
}

func bboxEqual(a, b [4]int) bool {
	return a == b
}

func markerKey(t string, x, y int) string {
	return t + "@" + itoa(x/4) + "," + itoa(y/4)
}

func dist(x1, y1, x2, y2 int) float64 {
	return math.Hypot(float64(x2-x1), float64(y2-y1))
}

func nearestMarker(markers []models.ReviewMarker, typ string, x, y, maxDist int) *models.ReviewMarker {
	var best *models.ReviewMarker
	bestD := float64(maxDist) + 1
	for i := range markers {
		m := &markers[i]
		if m.Type != typ {
			continue
		}
		d := dist(m.X, m.Y, x, y)
		if d <= float64(maxDist) && d < bestD {
			best = m
			bestD = d
		}
	}
	return best
}
