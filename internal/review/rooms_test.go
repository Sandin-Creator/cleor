package review

import (
	"strings"
	"testing"

	"github.com/cleor/cleor/pkg/models"
)

func markersAsFixtures(markers []models.ReviewMarker) []models.FixtureMarker {
	out := make([]models.FixtureMarker, 0, len(markers))
	for _, m := range markers {
		out = append(out, models.FixtureMarker{
			Type:       m.Type,
			X:          m.X,
			Y:          m.Y,
			Confidence: 0.8,
			Location:   "inside_bathroom",
		})
	}
	return out
}

func TestIsValidImportRoomID(t *testing.T) {
	cases := map[string]bool{
		"1017": true, "1018": true, "M": true, "N": true, "A128": true,
		"WC": false, "": false, "KPH": false, "123": false, "B12": false,
	}
	for id, want := range cases {
		if got := IsValidImportRoomID(id); got != want {
			t.Fatalf("IsValidImportRoomID(%q) = %v, want %v", id, got, want)
		}
	}
}

func TestExtractRoomIDFromLabel(t *testing.T) {
	cases := map[string]string{
		"WC 1017": "1017", "WC 1018": "1018", "WC/N": "N", "WC-M": "M",
		"WC A128": "A128", "WC": "", "KPH": "",
	}
	for label, want := range cases {
		if got := ExtractRoomIDFromLabel(label); got != want {
			t.Fatalf("ExtractRoomIDFromLabel(%q) = %q, want %q", label, got, want)
		}
	}
}

func TestShouldSkipGenericWC(t *testing.T) {
	h := models.LabelHighlight{
		RoomID: "", Label: "WC", BBox: [4]int{10, 10, 30, 20}, Source: "label_only",
	}
	skip, reason := ShouldSkipBathroomLabel(h, "", RoomGeometry{}, nil)
	if !skip {
		t.Fatal("expected generic WC without fixtures to be skipped")
	}
	if reason == "" {
		t.Fatal("expected skip reason")
	}
}

func TestShouldImportUnidentifiedWCWithNearbyFixtures(t *testing.T) {
	h := models.LabelHighlight{
		RoomID: "", Label: "WC", BBox: [4]int{10, 10, 30, 20}, Source: "label_only",
	}
	nearby := []models.FixtureMarker{
		{Type: models.FixtureToilet, X: 150, Y: 150, Confidence: 0.8, Location: "inside_bathroom"},
	}
	skip, _ := ShouldSkipBathroomLabel(h, "", RoomGeometry{}, nearby)
	if skip {
		t.Fatal("expected unidentified WC with nearby fixtures to be imported")
	}
}

func TestShouldImportUnidentifiedWCWithSegmentBoundary(t *testing.T) {
	h := models.LabelHighlight{
		RoomID: "", Label: "WC", BBox: [4]int{10, 10, 30, 20}, Source: "label_only",
	}
	geom := RoomGeometry{
		BBox:        [4]int{100, 100, 200, 180},
		Polygon:     [][2]int{{100, 100}, {300, 100}, {300, 280}, {100, 280}},
		FromSegment: true,
	}
	markers := []models.ReviewMarker{{ID: "det-X-toilet-0", Type: models.FixtureToilet, X: 150, Y: 150, RoomID: "X"}}
	skip, _ := ShouldSkipBathroomLabel(h, "", geom, markersAsFixtures(markers))
	if skip {
		t.Fatal("expected unidentified WC with fixtures+boundary to be imported")
	}
}

func TestShouldSkipUnidentifiedWCWithoutFixtures(t *testing.T) {
	h := models.LabelHighlight{
		RoomID: "WC-U1", Label: "WC ilman tunnusta", BBox: [4]int{10, 10, 80, 30}, Source: "label_only",
	}
	skip, reason := ShouldSkipBathroomLabel(h, "WC-U1", RoomGeometry{}, nil)
	if !skip {
		t.Fatal("expected WC-U without fixtures to be skipped")
	}
	if reason == "" {
		t.Fatal("expected skip reason")
	}
}

func TestFromAnnotationsSkipsWCULabelsWithoutFixtures(t *testing.T) {
	meta := models.AnnotationMetadata{
		BathroomLabels: []models.LabelHighlight{
			{RoomID: "A128", Label: "WC A128", RoomType: "WC", Confidence: 0.9, BBox: [4]int{100, 100, 80, 40}, Source: "paired"},
			{RoomID: "A129", Label: "WC A129", RoomType: "WC", Confidence: 0.9, BBox: [4]int{400, 100, 80, 40}, Source: "paired"},
			{RoomID: "WC-U1", Label: "WC ilman tunnusta", RoomType: "WC", Confidence: 0.8, BBox: [4]int{120, 110, 80, 30}, Source: "label_only"},
			{RoomID: "WC-U2", Label: "WC ilman tunnusta", RoomType: "WC", Confidence: 0.3, BBox: [4]int{900, 900, 80, 30}, Source: "label_only"},
		},
		ByRoom: map[string]map[string]int{
			"A128": {models.FixtureToilet: 1, models.FixtureSink: 1},
			"A129": {models.FixtureToilet: 1, models.FixtureSink: 1},
		},
		Fixtures: []models.FixtureMarker{
			{Type: models.FixtureToilet, X: 150, Y: 200, Confidence: 0.8, Location: "inside_bathroom", RoomID: "A128"},
			{Type: models.FixtureSink, X: 170, Y: 200, Confidence: 0.8, Location: "inside_bathroom", RoomID: "A128"},
			{Type: models.FixtureToilet, X: 450, Y: 200, Confidence: 0.8, Location: "inside_bathroom", RoomID: "A129"},
			{Type: models.FixtureSink, X: 490, Y: 200, Confidence: 0.8, Location: "inside_bathroom", RoomID: "A129"},
		},
	}

	proj := FromAnnotations(meta, "kuopio", "bp.png", nil)
	if len(proj.Rooms) != 2 {
		t.Fatalf("expected 2 rooms (A128, A129), got %d", len(proj.Rooms))
	}
	for _, room := range proj.Rooms {
		if strings.HasPrefix(room.RoomID, "WC-U") {
			t.Fatalf("should not import WC-U without fixtures: %s", room.RoomID)
		}
	}
}

func TestFromAnnotationsSkipsExtraGenericWC(t *testing.T) {
	meta := models.AnnotationMetadata{
		BathroomLabels: []models.LabelHighlight{
			{RoomID: "1017", Label: "WC 1017", RoomType: "WC", Confidence: 0.9, BBox: [4]int{100, 100, 80, 40}, Source: "paired"},
			{RoomID: "1018", Label: "WC 1018", RoomType: "WC", Confidence: 0.9, BBox: [4]int{400, 100, 80, 40}, Source: "paired"},
			{RoomID: "", Label: "WC", RoomType: "WC", Confidence: 0.8, BBox: [4]int{120, 110, 25, 18}, Source: "label_only"},
		},
		ByRoom: map[string]map[string]int{
			"1017": {models.FixtureToilet: 2, models.FixtureSink: 1},
			"1018": {models.FixtureToilet: 2, models.FixtureSink: 1},
		},
		Fixtures: []models.FixtureMarker{
			{Type: models.FixtureToilet, X: 150, Y: 200, Confidence: 0.8, Location: "inside_bathroom", RoomID: "1017"},
			{Type: models.FixtureToilet, X: 170, Y: 200, Confidence: 0.8, Location: "inside_bathroom", RoomID: "1017"},
			{Type: models.FixtureSink, X: 190, Y: 200, Confidence: 0.8, Location: "inside_bathroom", RoomID: "1017"},
			{Type: models.FixtureToilet, X: 450, Y: 200, Confidence: 0.8, Location: "inside_bathroom", RoomID: "1018"},
			{Type: models.FixtureToilet, X: 470, Y: 200, Confidence: 0.8, Location: "inside_bathroom", RoomID: "1018"},
			{Type: models.FixtureSink, X: 490, Y: 200, Confidence: 0.8, Location: "inside_bathroom", RoomID: "1018"},
		},
	}

	proj := FromAnnotations(meta, "test2", "bp.png", nil)
	if len(proj.Rooms) != 2 {
		t.Fatalf("expected 2 rooms, got %d", len(proj.Rooms))
	}
	for _, room := range proj.Rooms {
		if room.RoomID == "WC" {
			t.Fatal("should not create generic WC room")
		}
	}
	ids := map[string]bool{}
	for _, room := range proj.Rooms {
		ids[room.RoomID] = true
	}
	if !ids["1017"] || !ids["1018"] {
		t.Fatalf("expected 1017 and 1018, got %+v", ids)
	}
}

func TestFromAnnotationsKeepsLetterRooms(t *testing.T) {
	meta := models.AnnotationMetadata{
		BathroomLabels: []models.LabelHighlight{
			{RoomID: "M", Label: "WC M", RoomType: "WC/M", Confidence: 0.87, BBox: [4]int{100, 100, 80, 40}, Source: "label_only"},
			{RoomID: "N", Label: "WC N", RoomType: "WC/N", Confidence: 0.93, BBox: [4]int{300, 100, 80, 40}, Source: "label_only"},
			{RoomID: "", Label: "WC", RoomType: "WC", Confidence: 0.7, BBox: [4]int{105, 105, 20, 15}, Source: "label_only"},
		},
		ByRoom: map[string]map[string]int{
			"M": {models.FixtureToilet: 1, models.FixtureSink: 1},
			"N": {models.FixtureToilet: 2, models.FixtureSink: 1},
		},
		Fixtures: []models.FixtureMarker{
			{Type: models.FixtureToilet, X: 150, Y: 200, Confidence: 0, Location: "inside_bathroom", RoomID: "M"},
			{Type: models.FixtureSink, X: 170, Y: 200, Confidence: 0, Location: "inside_bathroom", RoomID: "M"},
			{Type: models.FixtureToilet, X: 350, Y: 200, Confidence: 0, Location: "inside_bathroom", RoomID: "N"},
			{Type: models.FixtureToilet, X: 370, Y: 200, Confidence: 0, Location: "inside_bathroom", RoomID: "N"},
			{Type: models.FixtureSink, X: 390, Y: 200, Confidence: 0, Location: "inside_bathroom", RoomID: "N"},
		},
	}

	proj := FromAnnotations(meta, "letters", "bp.png", nil)
	if len(proj.Rooms) != 2 {
		t.Fatalf("expected 2 letter rooms, got %d", len(proj.Rooms))
	}
}
