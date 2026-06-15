package review

import (
	"testing"

	"github.com/cleor/cleor/pkg/models"
)

func TestGenerateMarkersFromCountsSpread(t *testing.T) {
	counts := models.ReviewRoomCounts{Toilet: 1, Sink: 1}
	bbox := [4]int{100, 200, 300, 200}
	markers := GenerateMarkersFromCounts("R1", counts, bbox, nil)
	if len(markers) != 2 {
		t.Fatalf("expected 2 markers")
	}
	if markers[0].X == markers[1].X && markers[0].Y == markers[1].Y {
		t.Fatalf("markers should not stack: %+v %+v", markers[0], markers[1])
	}
}

func TestGenerateMarkersFromCounts(t *testing.T) {
	counts := models.ReviewRoomCounts{Toilet: 2, Sink: 1, Urinal: 0}
	bbox := [4]int{100, 200, 300, 200}
	markers := GenerateMarkersFromCounts("1017", counts, bbox, nil)

	if len(markers) != 3 {
		t.Fatalf("expected 3 markers, got %d", len(markers))
	}
	toilet, sink := 0, 0
	for _, m := range markers {
		if m.RoomID != "1017" {
			t.Fatalf("wrong room_id: %s", m.RoomID)
		}
		if m.X < bbox[0] || m.X > bbox[0]+bbox[2] {
			t.Fatalf("marker x %d outside bbox", m.X)
		}
		if m.Y < bbox[1] || m.Y > bbox[1]+bbox[3] {
			t.Fatalf("marker y %d outside bbox", m.Y)
		}
		switch m.Type {
		case models.FixtureToilet:
			toilet++
		case models.FixtureSink:
			sink++
		}
	}
	if toilet != 2 || sink != 1 {
		t.Fatalf("wrong types: toilet=%d sink=%d", toilet, sink)
	}
}

func TestGenerateMarkersFromCountsZero(t *testing.T) {
	markers := GenerateMarkersFromCounts("X", models.ReviewRoomCounts{}, [4]int{0, 0, 100, 100}, nil)
	if len(markers) != 0 {
		t.Fatalf("expected no markers for zero counts")
	}
}

func TestFixturesForRoomMatchesPolygon(t *testing.T) {
	meta := models.AnnotationMetadata{
		Fixtures: []models.FixtureMarker{
			{Type: models.FixtureSink, X: 150, Y: 150, Confidence: 0, Location: "inside_bathroom", RoomID: ""},
		},
	}
	polygon := [][2]int{{100, 100}, {200, 100}, {200, 200}, {100, 200}}
	got := fixturesForRoom(meta, "WC", polygon)
	if len(got) != 1 {
		t.Fatalf("expected polygon match, got %d fixtures", len(got))
	}
}
