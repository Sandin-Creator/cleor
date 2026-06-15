package labels

import (
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"

	"github.com/cleor/cleor/pkg/models"
)

var roomIDFromLabelPattern = regexp.MustCompile(`(?i)^WC[/\-]?([NM])$`)

// RoomIDFromLabel returns the room identifier for a bathroom label.
func RoomIDFromLabel(label models.BathroomLabel) string {
	if label.RoomCode != "" {
		return label.RoomCode
	}
	if m := roomIDFromLabelPattern.FindStringSubmatch(NormalizeText(label.LabelText)); m != nil {
		return strings.ToUpper(m[1])
	}
	return ""
}

// FixtureDetectionHighlights uses numbered or A-series room labels for fixture search when present.
func FixtureDetectionHighlights(highlights []models.LabelHighlight) []models.LabelHighlight {
	var specific []models.LabelHighlight
	for _, h := range highlights {
		if strings.HasPrefix(h.RoomID, "10") || strings.HasPrefix(h.RoomID, "A") {
			specific = append(specific, h)
		}
	}
	if len(specific) > 0 {
		return specific
	}
	return highlights
}

// UsesLetterRooms reports whether highlights use single-letter N/M room IDs.
func UsesLetterRooms(highlights []models.LabelHighlight) bool {
	for _, h := range highlights {
		id := h.RoomID
		if len(id) == 1 {
			u := strings.ToUpper(id)
			if u == "N" || u == "M" {
				return true
			}
		}
	}
	return false
}

func wordBBox(word models.OcrWord, pad int) (x1, y1, x2, y2 int) {
	x1 = word.Left - pad
	if x1 < 0 {
		x1 = 0
	}
	y1 = word.Top - pad
	if y1 < 0 {
		y1 = 0
	}
	x2 = word.Left + word.Width + pad
	y2 = word.Top + word.Height + pad
	return x1, y1, x2, y2
}

func mergeBoxes(boxes [][4]int) (x1, y1, x2, y2 int) {
	if len(boxes) == 0 {
		return 0, 0, 0, 0
	}
	x1, y1 = boxes[0][0], boxes[0][1]
	x2, y2 = boxes[0][2], boxes[0][3]
	for _, b := range boxes[1:] {
		if b[0] < x1 {
			x1 = b[0]
		}
		if b[1] < y1 {
			y1 = b[1]
		}
		if b[2] > x2 {
			x2 = b[2]
		}
		if b[3] > y2 {
			y2 = b[3]
		}
	}
	return x1, y1, x2, y2
}

func highlightCenter(h models.LabelHighlight) (cx, cy int) {
	return h.BBox[0] + h.BBox[2]/2, h.BBox[1] + h.BBox[3]/2
}

// CollectLabelHighlights builds highlight regions for bathroom label text clusters.
func CollectLabelHighlights(words []models.OcrWord, labels []models.BathroomLabel) []models.LabelHighlight {
	expanded := ExpandMergedRoomTokens(words)
	allWords := append(expanded, BuildCompositeLabels(expanded)...)
	highlights := make([]models.LabelHighlight, 0)
	usedCodes := make(map[string]bool)

	var bathWords []models.OcrWord
	for _, w := range allWords {
		if IsBathroomToken(w.Text) {
			bathWords = append(bathWords, w)
		}
	}

	uCount := 1
	for _, label := range labels {
		if label.Source != "paired" && label.Source != "label_only" && label.Source != "stall_inferred" {
			continue
		}
		roomID := RoomIDFromLabel(label)
		if roomID == "" {
			roomID = fmt.Sprintf("WC-U%d", uCount)
			uCount++
		}
		labelKey := label.RoomCode
		if labelKey == "" {
			labelKey = roomID
		}
		if labelKey == "" {
			labelKey = label.LabelText + "@" + strconv.Itoa(label.CX) + ":" + strconv.Itoa(label.CY)
		}
		if usedCodes[labelKey] {
			continue
		}
		usedCodes[labelKey] = true

		var boxes [][4]int
		n := NormalizeText(label.LabelText)
		if n == "" {
			n = "WC"
		}
		tightLabel := wcNMPattern.MatchString(n)

		if tightLabel {
			matched := false
			for _, word := range allWords {
				if NormalizeText(word.Text) != n {
					continue
				}
				if math.Hypot(float64(word.CX()-label.CX), float64(word.CY()-label.CY)) > 120 {
					continue
				}
				// Skip composites built from bloated suffix OCR (e.g. test1 WC/N).
				if word.Width > 120 || word.Height > 60 {
					continue
				}
				x1, y1, x2, y2 := wordBBox(word, 4)
				boxes = append(boxes, [4]int{x1, y1, x2, y2})
				matched = true
				break
			}
			if !matched {
				// OCR often splits WC/N into "W" + area text; anchor on the W/WC token row.
				for _, word := range allWords {
					nw := NormalizeText(word.Text)
					if nw != "W" && nw != "WC" {
						continue
					}
					if math.Hypot(float64(word.CX()-label.CX), float64(word.CY()-label.CY)) > 120 {
						continue
					}
					x1, y1, x2, y2 := wordBBox(word, 4)
					x2 = min(x2+40, word.Left+word.Width+40) // room letter suffix
					boxes = append(boxes, [4]int{x1, y1, x2, y2})
					matched = true
					break
				}
			}
			if !matched {
				boxes = append(boxes, [4]int{
					label.CX - 45,
					label.CY - 18,
					label.CX + 45,
					label.CY + 18,
				})
			}
		} else {
			for _, word := range bathWords {
				dist := math.Hypot(float64(word.CX()-label.CX), float64(word.CY()-label.CY))
				if dist < 120 {
					x1, y1, x2, y2 := wordBBox(word, 8)
					boxes = append(boxes, [4]int{x1, y1, x2, y2})
				}
			}
		}

		for _, word := range expanded {
			if !IsRoomCode(word.Text) {
				continue
			}
			code := ExtractRoomCode(word.Text)
			if label.RoomCode != "" && code != label.RoomCode {
				continue
			}
			dist := math.Hypot(float64(word.CX()-label.CX), float64(word.CY()-label.CY))
			if dist < 80 {
				x1, y1, x2, y2 := wordBBox(word, 6)
				boxes = append(boxes, [4]int{x1, y1, x2, y2})
			}
		}

		if len(boxes) == 0 {
			cx, cy := label.CX, label.CY
			boxes = append(boxes, [4]int{cx - 40, cy - 15, cx + 40, cy + 15})
		}

		x1, y1, x2, y2 := mergeBoxes(boxes)
		n = NormalizeText(label.LabelText)
		if n == "" {
			n = "WC"
		}

		var display string
		if wcNMPattern.MatchString(n) {
			display = strings.Replace(n, "WC/", "WC ", 1)
		} else if label.RoomCode != "" && strings.HasPrefix(label.RoomCode, "10") {
			display = strings.TrimSpace(n + " " + label.RoomCode)
		} else if label.RoomCode != "" && strings.HasPrefix(label.RoomCode, "A") {
			display = "WC " + label.RoomCode
		} else if roomID != "" && !strings.HasPrefix(roomID, "WC-U") {
			display = "WC " + roomID
		} else if roomID != "" && strings.HasPrefix(roomID, "WC-U") {
			display = "WC ilman tunnusta"
		} else {
			display = n
		}

		roomType := label.LabelText
		if roomType == "" {
			roomType = "WC"
		}

		highlights = append(highlights, models.LabelHighlight{
			RoomID:     roomID,
			Label:      display,
			RoomType:   roomType,
			Confidence: round3(label.Confidence),
			BBox:       [4]int{x1, y1, x2 - x1, y2 - y1},
			Source:     label.Source,
		})
	}

	for _, word := range bathWords {
		covered := false
		for _, h := range highlights {
			hcx, hcy := highlightCenter(h)
			dist := math.Hypot(float64(word.CX()-hcx), float64(word.CY()-hcy))
			if dist < 60 {
				covered = true
				break
			}
			if h.RoomID != "" && strings.HasPrefix(h.RoomID, "A") && dist < 250 {
				covered = true
				break
			}
		}
		if covered {
			continue
		}
		roomID := fmt.Sprintf("WC-U%d", uCount)
		uCount++
		x1, y1, x2, y2 := wordBBox(word, 10)
		highlights = append(highlights, models.LabelHighlight{
			RoomID:     roomID,
			Label:      "WC ilman tunnusta",
			RoomType:   "WC",
			Confidence: round3(word.Conf / 100.0),
			BBox:       [4]int{x1, y1, x2 - x1, y2 - y1},
			Source:     "label_only",
		})
	}

	return highlights
}

func round3(v float64) float64 {
	return math.Round(v*1000) / 1000
}
