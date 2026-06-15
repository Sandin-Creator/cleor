package fixture

import (
	"math"
	"sort"

	"github.com/cleor/cleor/pkg/models"
)

// PointScore is a detected point with confidence.
type PointScore struct {
	X, Y  int
	Score float64
}

// NMSPoints keeps highest-scoring points at least minDist apart.
func NMSPoints(points []PointScore, minDist float64) []PointScore {
	if len(points) == 0 {
		return nil
	}
	sorted := append([]PointScore(nil), points...)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i].Score > sorted[j].Score })

	minDist2 := minDist * minDist
	var kept []PointScore
	for _, p := range sorted {
		ok := true
		for _, k := range kept {
			dx := float64(p.X - k.X)
			dy := float64(p.Y - k.Y)
			if dx*dx+dy*dy < minDist2 {
				ok = false
				break
			}
		}
		if ok {
			kept = append(kept, p)
		}
	}
	return kept
}

// NMSMarkers applies NMS while preserving the highest-confidence marker object.
func NMSMarkers(markers []models.FixtureMarker, minDist float64) []models.FixtureMarker {
	if len(markers) == 0 {
		return nil
	}
	sorted := append([]models.FixtureMarker(nil), markers...)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i].Confidence > sorted[j].Confidence })

	minDist2 := minDist * minDist
	var kept []models.FixtureMarker
	for _, m := range sorted {
		tooClose := false
		for _, other := range kept {
			if m.RoomID != "" && other.RoomID != "" && m.RoomID != other.RoomID {
				continue
			}
			dx := float64(m.X - other.X)
			dy := float64(m.Y - other.Y)
			if dx*dx+dy*dy < minDist2 {
				tooClose = true
				break
			}
		}
		if !tooClose {
			kept = append(kept, m)
		}
	}
	return kept
}

func dist2(x1, y1, x2, y2 int) float64 {
	dx := float64(x1 - x2)
	dy := float64(y1 - y2)
	return dx*dx + dy*dy
}

func clampConfidence(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func hypot(dx, dy float64) float64 {
	return math.Hypot(dx, dy)
}
