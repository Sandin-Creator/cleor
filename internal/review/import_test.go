package review

import (
	"encoding/json"
	"os"
	"strings"
	"testing"

	"github.com/cleor/cleor/pkg/models"
)

func TestFromAnnotationsUsesDetectedFixturePositions(t *testing.T) {
	data, err := os.ReadFile("../../output/test1/annotations.json")
	if err != nil {
		t.Skip("test1 annotations not available")
	}
	var meta models.AnnotationMetadata
	if err := json.Unmarshal(data, &meta); err != nil {
		t.Fatal(err)
	}

	proj := FromAnnotations(meta, "test", "bp.png", nil)
	if len(proj.Rooms) == 0 {
		t.Fatal("expected rooms")
	}

	for _, room := range proj.Rooms {
		detected := 0
		for _, m := range room.Markers {
			if strings.HasPrefix(m.ID, "det-") {
				detected++
			}
		}
		roomFixtures := fixturesForRoom(meta, room.RoomID, room.Polygon)
		usable := 0
		for _, f := range roomFixtures {
			if isUsableFixtureDetection(f) {
				usable++
			}
		}
		if usable > 0 && detected == 0 {
			t.Fatalf("room %s: expected detected markers from %d fixtures, got 0", room.RoomID, usable)
		}
		if usable > 0 && detected != usable {
			t.Fatalf("room %s: expected %d coordinate markers, got %d", room.RoomID, usable, detected)
		}
	}
}

func TestGenerateMarkersForRoomFromDetections(t *testing.T) {
	fixtures := []models.FixtureMarker{
		{Type: models.FixtureToilet, X: 120, Y: 340, Confidence: 0.88, Location: "inside_bathroom", RoomID: "WC N"},
		{Type: models.FixtureToilet, X: 180, Y: 350, Confidence: 0.82, Location: "inside_bathroom", RoomID: "WC N"},
		{Type: models.FixtureSink, X: 250, Y: 360, Confidence: 0.79, Location: "inside_bathroom", RoomID: "WC N"},
	}
	counts := models.ReviewRoomCounts{Toilet: 2, Sink: 1}
	bbox := [4]int{100, 300, 400, 200}

	markers := GenerateMarkersForRoom("WC N", fixtures, counts, bbox, nil)
	if len(markers) != 3 {
		t.Fatalf("expected 3 markers, got %d", len(markers))
	}
	for _, m := range markers {
		if !strings.HasPrefix(m.ID, "det-") {
			t.Fatalf("expected detected marker, got %s", m.ID)
		}
	}
	if markers[0].X != 120 || markers[0].Y != 340 {
		t.Fatalf("toilet marker position wrong: %+v", markers[0])
	}
	if markers[2].X != 250 || markers[2].Y != 360 {
		t.Fatalf("sink marker position wrong: %+v", markers[2])
	}
}

func TestGenerateMarkersForRoomZeroConfidenceUsesCoordinates(t *testing.T) {
	fixtures := []models.FixtureMarker{
		{Type: models.FixtureToilet, X: 1564, Y: 643, Confidence: 0, Location: "inside_bathroom", RoomID: "M"},
		{Type: models.FixtureSink, X: 1804, Y: 643, Confidence: 0, Location: "inside_bathroom", RoomID: "M"},
	}
	counts := models.ReviewRoomCounts{Toilet: 1, Sink: 1}
	bbox := [4]int{1623, 706, 122, 55}

	markers := GenerateMarkersForRoom("M", fixtures, counts, bbox, nil)
	if len(markers) != 2 {
		t.Fatalf("expected 2 markers, got %d", len(markers))
	}
	for _, m := range markers {
		if !strings.HasPrefix(m.ID, "det-") {
			t.Fatalf("expected detected marker for confidence=0 fixture, got %s", m.ID)
		}
	}
	if markers[0].X != 1564 || markers[1].X != 1804 {
		t.Fatalf("coordinates should match fixtures: %+v", markers)
	}
}

func TestGenerateMarkersForRoomPartialFallback(t *testing.T) {
	fixtures := []models.FixtureMarker{
		{Type: models.FixtureToilet, X: 120, Y: 340, Confidence: 0.88, Location: "inside_bathroom", RoomID: "R1"},
		{Type: models.FixtureToilet, X: 0, Y: 0, Confidence: 0.4, Location: "inside_bathroom", RoomID: "R1"},
	}
	counts := models.ReviewRoomCounts{Toilet: 2}
	bbox := [4]int{100, 300, 400, 200}

	markers := GenerateMarkersForRoom("R1", fixtures, counts, bbox, nil)
	if len(markers) != 1 {
		t.Fatalf("expected 1 detected marker only (no grid when coords exist), got %d", len(markers))
	}
	if !strings.HasPrefix(markers[0].ID, "det-") {
		t.Fatalf("expected detected marker, got %s", markers[0].ID)
	}
}

func TestGenerateMarkersForRoomFullGridFallback(t *testing.T) {
	counts := models.ReviewRoomCounts{Toilet: 2, Sink: 1}
	bbox := [4]int{100, 200, 300, 200}

	markers := GenerateMarkersForRoom("R1", nil, counts, bbox, nil)
	if len(markers) != 3 {
		t.Fatalf("expected 3 grid markers, got %d", len(markers))
	}
	for _, m := range markers {
		if !strings.HasPrefix(m.ID, "gen-") {
			t.Fatalf("expected grid marker, got %s", m.ID)
		}
	}
}
