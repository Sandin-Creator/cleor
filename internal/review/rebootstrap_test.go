package review

import (
	"encoding/json"
	"os"
	"strings"
	"testing"

	"github.com/cleor/cleor/pkg/models"
)

func TestProject001ImportUsesDetectedCoordinates(t *testing.T) {
	data, err := os.ReadFile("../../projects/project_001/output/annotations.json")
	if err != nil {
		t.Skip("project_001 annotations not available")
	}
	var meta models.AnnotationMetadata
	if err := json.Unmarshal(data, &meta); err != nil {
		t.Fatal(err)
	}

	proj := FromAnnotations(meta, "test", "bp.png", nil)
	fixtureByRoom := map[string]map[string][][2]int{}
	for _, f := range meta.Fixtures {
		rid := strings.ToUpper(f.RoomID)
		if fixtureByRoom[rid] == nil {
			fixtureByRoom[rid] = map[string][][2]int{}
		}
		fixtureByRoom[rid][f.Type] = append(fixtureByRoom[rid][f.Type], [2]int{f.X, f.Y})
	}

	for _, room := range proj.Rooms {
		for _, m := range room.Markers {
			if !strings.HasPrefix(m.ID, "det-") {
				t.Fatalf("room %s: marker %s should be from detected coordinates, not grid", room.RoomID, m.ID)
			}
			coords := fixtureByRoom[room.RoomID][m.Type]
			found := false
			for _, c := range coords {
				if c[0] == m.X && c[1] == m.Y {
					found = true
					break
				}
			}
			if !found {
				t.Fatalf("room %s: marker %s at (%d,%d) not in annotations fixtures", room.RoomID, m.ID, m.X, m.Y)
			}
		}
	}
}
