package fixture

import (
	"github.com/cleor/cleor/pkg/models"
)

// MergeFixtureDetections merges multiple detection passes with per-type NMS.
func MergeFixtureDetections(groups [][]models.FixtureMarker, imgW, imgH int) []models.FixtureMarker {
	large := imgW > 0 && imgH > 0 && IsLargePlan(imgW, imgH)
	minSep := map[string]float64{
		models.FixtureToilet: 38,
		models.FixtureSink:   22,
		models.FixtureUrinal: 30,
	}
	if large {
		minSep[models.FixtureToilet] = 40
		minSep[models.FixtureSink] = 26
	}

	params := FixtureDetectionParams(imgW, imgH)
	maxHits := params.MaxHits

	combined := map[string][]models.FixtureMarker{
		models.FixtureToilet: {},
		models.FixtureSink:   {},
		models.FixtureUrinal: {},
	}

	for _, group := range groups {
		for _, marker := range group {
			combined[marker.Type] = append(combined[marker.Type], marker)
		}
	}

	letterRooms := false
	for _, markers := range combined {
		for _, m := range markers {
			if m.RoomID == "N" || m.RoomID == "M" {
				letterRooms = true
				break
			}
		}
		if letterRooms {
			break
		}
	}
	if letterRooms {
		minSep[models.FixtureToilet] = 26
	}

	var merged []models.FixtureMarker
	for _, ftype := range models.FixtureTypes {
		nmsed := NMSMarkers(combined[ftype], minSep[ftype])
		cap := maxHits[ftype]
		if cap > len(nmsed) {
			cap = len(nmsed)
		}
		merged = append(merged, nmsed[:cap]...)
	}
	return merged
}
