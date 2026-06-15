package review

import (
	"encoding/json"
	"os"
	"testing"

	"github.com/cleor/cleor/pkg/models"
)

func TestRoomBBoxFromFixturesContainsMarkers(t *testing.T) {
	fixtures := []models.FixtureMarker{
		{Type: models.FixtureToilet, X: 3723, Y: 6377, Confidence: 0.52, Location: "inside_bathroom", RoomID: "A128"},
		{Type: models.FixtureSink, X: 3837, Y: 6095, Confidence: 0.61, Location: "inside_bathroom", RoomID: "A128"},
	}
	labelBBox := [4]int{3832, 5733, 69, 40}
	bbox := RoomBBoxFromFixturesAndLabel(RoomGeometry{}, fixtures, labelBBox)
	for _, f := range fixtures {
		if !bboxContainsPoint(bbox, f.X, f.Y) {
			t.Fatalf("fixture (%d,%d) outside bbox %v", f.X, f.Y, bbox)
		}
	}
}

func TestProject004ImportBBoxContainsFixtureMarkers(t *testing.T) {
	data, err := os.ReadFile("../../projects/project_004/output/annotations.json")
	if err != nil {
		t.Skip("project_004 annotations not available")
	}
	var meta models.AnnotationMetadata
	if err := json.Unmarshal(data, &meta); err != nil {
		t.Fatal(err)
	}
	proj := FromAnnotations(meta, "p4", "bp.png", nil)
	for _, room := range proj.Rooms {
		for _, m := range room.Markers {
			if !bboxContainsPoint(room.BBox, m.X, m.Y) {
				t.Fatalf("room %s marker %s (%d,%d) outside bbox %v", room.RoomID, m.ID, m.X, m.Y, room.BBox)
			}
		}
	}
}
