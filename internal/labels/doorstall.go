package labels

import (
	"fmt"
	"math"
	"regexp"
	"strings"

	"github.com/cleor/cleor/pkg/models"
)

var doorStallDimPattern = regexp.MustCompile(`(?i)^(7|10|27)x21$`)

// FindDoorStallHighlights creates compact bathroom zones anchored on stall door sizes (7x21, 10x21).
// OCR often misses vertically written "WC" beside these dimensions on large plans.
func FindDoorStallHighlights(words []models.OcrWord, imgW, imgH int) []models.LabelHighlight {
	if imgW <= 0 || imgH <= 0 {
		return nil
	}
	scale := math.Min(2.2, ocrScaleFactor(imgW, imgH))
	stallW := int(480 * scale)
	stallH := int(500 * scale)
	if stallW > 520 {
		stallW = 520
	}
	if stallH > 600 {
		stallH = 600
	}
	doorPad := int(24 * scale)

	seen := make(map[string]bool)
	out := make([]models.LabelHighlight, 0)

	for _, w := range words {
		txt := strings.TrimSpace(w.Text)
		if !doorStallDimPattern.MatchString(txt) {
			continue
		}
		if strings.EqualFold(txt, "10x21") && w.Width >= w.Height && !nearBathroomDoorHint(words, w) {
			continue
		}
		cx, cy := w.CX(), w.CY()
		key := doorStallKey(cx, cy)
		if seen[key] {
			continue
		}
		seen[key] = true

		var x1, x2, y1, y2 int
		if w.Width >= w.Height {
			// Horizontal door tag (e.g. 27x21 misread from 7x21): room is usually to the right.
			x1 = maxInt(0, cx-doorPad)
			x2 = minInt(imgW, cx+stallW)
			y1 = maxInt(0, cy-stallH/2)
			y2 = minInt(imgH, y1+stallH)
		} else {
			// Vertical door tag: room is usually to the left.
			x1 = maxInt(0, cx-stallW)
			x2 = minInt(imgW, cx+doorPad)
			y1 = maxInt(0, cy-stallH/2)
			y2 = minInt(imgH, y1+stallH)
		}
		if x2-x1 < 160 || y2-y1 < 160 {
			continue
		}

		out = append(out, models.LabelHighlight{
			RoomID:     "",
			Label:      "WC",
			RoomType:   "WC",
			Confidence: round3(w.Conf / 100.0),
			BBox:       [4]int{x1, y1, x2 - x1, y2 - y1},
			Source:     "stall_door",
		})
	}
	return mergeNearbyDoorStalls(out)
}

func mergeNearbyDoorStalls(in []models.LabelHighlight) []models.LabelHighlight {
	if len(in) <= 1 {
		return in
	}
	out := make([]models.LabelHighlight, 0, len(in))
	used := make([]bool, len(in))
	for i, a := range in {
		if used[i] {
			continue
		}
		x1, y1 := a.BBox[0], a.BBox[1]
		x2, y2 := x1+a.BBox[2], y1+a.BBox[3]
		bestConf := a.Confidence
		for j := i + 1; j < len(in); j++ {
			if used[j] {
				continue
			}
			b := in[j]
			bcx := b.BBox[0] + b.BBox[2]/2
			bcy := b.BBox[1] + b.BBox[3]/2
			acx := a.BBox[0] + a.BBox[2]/2
			acy := a.BBox[1] + a.BBox[3]/2
			if math.Hypot(float64(bcx-acx), float64(bcy-acy)) > 380 {
				continue
			}
			used[j] = true
			bx2 := b.BBox[0] + b.BBox[2]
			by2 := b.BBox[1] + b.BBox[3]
			if b.BBox[0] < x1 {
				x1 = b.BBox[0]
			}
			if b.BBox[1] < y1 {
				y1 = b.BBox[1]
			}
			if bx2 > x2 {
				x2 = bx2
			}
			if by2 > y2 {
				y2 = by2
			}
			if b.Confidence > bestConf {
				bestConf = b.Confidence
			}
		}
		out = append(out, models.LabelHighlight{
			RoomID:     "",
			Label:      "WC",
			RoomType:   "WC",
			Confidence: bestConf,
			BBox:       [4]int{x1, y1, x2 - x1, y2 - y1},
			Source:     "stall_door",
		})
	}
	return out
}

func nearBathroomDoorHint(words []models.OcrWord, door models.OcrWord) bool {
	for _, ow := range words {
		if ocrWordEqual(ow, door) {
			continue
		}
		t := strings.ToUpper(strings.TrimSpace(ow.Text))
		if t != "WC" && t != "W" && t != "C" && t != "WY" && t != "KPH" && !strings.HasPrefix(t, "WC") {
			continue
		}
		if math.Hypot(float64(ow.CX()-door.CX()), float64(ow.CY()-door.CY())) < 220 {
			return true
		}
	}
	return false
}

// MergeDoorStallHighlights appends door-anchored stall zones not already covered by OCR labels.
func MergeDoorStallHighlights(existing, door []models.LabelHighlight) []models.LabelHighlight {
	if len(door) == 0 {
		return existing
	}
	out := append([]models.LabelHighlight{}, existing...)
	u := nextWCUID(existing)
	for _, d := range door {
		if doorStallNearASeries(d, existing) {
			continue
		}
		dup := false
		dcx := d.BBox[0] + d.BBox[2]/2
		dcy := d.BBox[1] + d.BBox[3]/2
		for _, e := range existing {
			ecx := e.BBox[0] + e.BBox[2]/2
			ecy := e.BBox[1] + e.BBox[3]/2
			if math.Hypot(float64(dcx-ecx), float64(dcy-ecy)) < 280 {
				dup = true
				break
			}
		}
		if dup {
			continue
		}
		d.RoomID = fmt.Sprintf("WC-U%d", u)
		u++
		d.Label = fmt.Sprintf("WC %s", d.RoomID)
		out = append(out, d)
	}
	return out
}

func nextWCUID(highlights []models.LabelHighlight) int {
	max := 0
	for _, h := range highlights {
		if !strings.HasPrefix(h.RoomID, "WC-U") {
			continue
		}
		var n int
		if _, err := fmt.Sscanf(h.RoomID, "WC-U%d", &n); err == nil && n > max {
			max = n
		}
	}
	return max + 1
}

func doorStallKey(cx, cy int) string {
	return fmt.Sprintf("door-%d-%d", cx/60, cy/60)
}

func doorStallNearASeries(h models.LabelHighlight, aSeries []models.LabelHighlight) bool {
	hcx := h.BBox[0] + h.BBox[2]/2
	hcy := h.BBox[1] + h.BBox[3]/2
	for _, a := range aSeries {
		if !strings.HasPrefix(a.RoomID, "A") {
			continue
		}
		acx := a.BBox[0] + a.BBox[2]/2
		acy := a.BBox[1] + a.BBox[3]/2
		if math.Hypot(float64(hcx-acx), float64(hcy-acy)) < 320 {
			return true
		}
	}
	return false
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}
