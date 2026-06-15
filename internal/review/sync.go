package review

import (
	"encoding/json"
	"os"
	"strings"

	"github.com/cleor/cleor/pkg/models"
)

// SyncAnnotations writes review marker edits back to annotations.json.
func SyncAnnotations(review *models.ReviewProject, annotationsPath string) error {
	data, err := os.ReadFile(annotationsPath)
	if err != nil {
		return err
	}
	var meta models.AnnotationMetadata
	if err := json.Unmarshal(data, &meta); err != nil {
		return err
	}

	fixtures := make([]models.FixtureMarker, 0)
	byRoom := map[string]map[string]int{}
	totals := map[string]int{}
	totalsInside := map[string]int{}

	for _, room := range review.Rooms {
		rid := strings.ToUpper(room.RoomID)
		if byRoom[rid] == nil {
			byRoom[rid] = map[string]int{}
		}
		for _, m := range room.Markers {
			fixtures = append(fixtures, models.FixtureMarker{
				Type:       m.Type,
				X:          m.X,
				Y:          m.Y,
				Confidence: m.Confidence,
				Location:   "inside_bathroom",
				RoomID:     rid,
				AreaID:     rid,
			})
			byRoom[rid][m.Type]++
			totals[m.Type]++
			totalsInside[m.Type]++
		}
	}

	meta.Fixtures = fixtures
	meta.ByRoom = byRoom
	meta.Totals = totals
	meta.TotalsInsideBathrooms = totalsInside
	meta.TotalsOutsideBathrooms = map[string]int{}

	out, err := json.MarshalIndent(meta, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(annotationsPath, out, 0o644)
}
