package labels

import (
	"math"
	"regexp"
	"strings"

	"github.com/cleor/cleor/pkg/models"
)

var (
	areaSizePattern = regexp.MustCompile(`^\d+[,.]\d+$`)
	roomNamePattern = regexp.MustCompile(`^[A-ZÄÖÅ][A-ZÄÖÅ0-9]{1,}$`)
)

func isPlanRoomName(text string) bool {
	n := NormalizeText(text)
	if n == "" || len(n) < 2 {
		return false
	}
	if IsBathroomToken(n) {
		return false
	}
	if IsRoomCode(n) {
		return false
	}
	if areaSizePattern.MatchString(n) {
		return false
	}
	switch n {
	case "M", "N", "M²", "M2", "MM", "CM", "H", "H=":
		return false
	}
	return roomNamePattern.MatchString(n)
}

// FindPlanAreas locates named rooms from OCR (room label + m² value clusters).
func FindPlanAreas(words []models.OcrWord, imgW, imgH int) []models.PlanArea {
	scale := 1.0
	if imgW > 0 && imgH > 0 {
		scale = ocrScaleFactor(imgW, imgH)
	}
	searchDist := max(140, int(140*scale))

	expanded := ExpandMergedRoomTokens(words)
	var sizeWords []models.OcrWord
	for _, w := range expanded {
		t := strings.TrimSpace(NormalizeText(w.Text))
		t = strings.TrimSuffix(t, " M²")
		t = strings.TrimSuffix(t, " M2")
		t = strings.ReplaceAll(t, " ", "")
		if areaSizePattern.MatchString(t) {
			sizeWords = append(sizeWords, w)
		}
	}

	seen := map[string]bool{}
	var areas []models.PlanArea
	for _, size := range sizeWords {
		var bestName *models.OcrWord
		bestDist := float64(searchDist)
		for i := range expanded {
			name := &expanded[i]
			if !isPlanRoomName(name.Text) {
				continue
			}
			dx := float64(name.CX() - size.CX())
			dy := float64(name.CY() - size.CY())
			if dy > 40 || dy < -90 {
				continue
			}
			if math.Abs(dx) > float64(searchDist) {
				continue
			}
			dist := math.Hypot(dx, dy)
			if dist < bestDist {
				bestDist = dist
				bestName = name
			}
		}
		if bestName == nil {
			continue
		}

		id := NormalizeText(bestName.Text)
		if seen[id] {
			continue
		}
		seen[id] = true

		x1, y1, x2, y2 := wordBBox(*bestName, 8)
		sx1, sy1, sx2, sy2 := wordBBox(size, 4)
		if sx1 < x1 {
			x1 = sx1
		}
		if sy1 < y1 {
			y1 = sy1
		}
		if sx2 > x2 {
			x2 = sx2
		}
		if sy2 > y2 {
			y2 = sy2
		}

		sqm := strings.TrimSpace(NormalizeText(size.Text))
		areas = append(areas, models.PlanArea{
			ID:         id,
			Name:       id,
			Kind:       "room",
			BBox:       [4]int{x1, y1, x2 - x1, y2 - y1},
			AreaSqM:    sqm,
			Confidence: round3(minF(bestName.Conf, size.Conf) / 100.0),
		})
	}
	return areas
}

func minF(a, b float64) float64 {
	if a < b {
		return a
	}
	return b
}
