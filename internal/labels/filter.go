package labels

import (
	"math"
	"regexp"
	"strings"

	"github.com/cleor/cleor/pkg/models"
)

var (
	wcNMPattern = regexp.MustCompile(`(?i)^WC/[NM]$`)
	kphPrefix   = regexp.MustCompile(`^KPH/`)
)

// IsBathroomLabelType reports whether text looks like a real bathroom indicator.
func IsBathroomLabelType(text string) bool {
	n := NormalizeText(text)
	switch n {
	case "WC", "KPH", "KYLPYHUONE", "PESUHUONE":
		return true
	}
	if wcNMPattern.MatchString(n) {
		return true
	}
	if kphPrefix.MatchString(n) {
		return true
	}
	return false
}

// FilterBathroomLabels keeps only labels that look like real bathroom indicators.
func FilterBathroomLabels(labels []models.BathroomLabel) []models.BathroomLabel {
	return FilterBathroomLabelsWithWords(labels, nil)
}

// FilterBathroomLabelsWithWords keeps bathroom labels and validates A-series stalls with OCR context.
func FilterBathroomLabelsWithWords(labels []models.BathroomLabel, words []models.OcrWord) []models.BathroomLabel {
	filtered := make([]models.BathroomLabel, 0, len(labels))
	for _, label := range labels {
		if label.Source != "paired" && label.Source != "label_only" && label.Source != "stall_inferred" {
			continue
		}
		labelType := label.LabelText
		if labelType == "" {
			labelType = "WC"
		}
		if !IsBathroomLabelType(labelType) {
			continue
		}
		if label.Source == "stall_inferred" && strings.TrimSpace(label.RoomCode) == "" {
			continue
		}
		if label.Source == "label_only" && label.RoomCode == "" && label.Confidence < 0.4 {
			continue
		}
		if label.RoomCode != "" &&
			!strings.HasPrefix(label.RoomCode, "10") &&
			!strings.HasPrefix(label.RoomCode, "A") &&
			label.RoomCode != "N" && label.RoomCode != "M" {
			continue
		}
		if strings.HasPrefix(label.RoomCode, "A") && label.Source != "stall_inferred" && words != nil &&
			!hasWcStallContext(words, label) && !hasASeriesColumnMate(labels, label, words) {
			continue
		}
		filtered = append(filtered, label)
	}

	var numbered []models.BathroomLabel
	for _, label := range filtered {
		if strings.HasPrefix(label.RoomCode, "10") || strings.HasPrefix(label.RoomCode, "A") {
			n := NormalizeText(label.LabelText)
			switch n {
			case "WC", "KPH", "KYLPYHUONE", "PESUHUONE", "":
				numbered = append(numbered, label)
			}
		}
	}

	if len(numbered) > 0 {
		next := make([]models.BathroomLabel, 0, len(filtered))
		for _, label := range filtered {
			n := NormalizeText(label.LabelText)
			if wcNMPattern.MatchString(n) {
				nearNumbered := false
				for _, other := range numbered {
					dist := math.Hypot(float64(label.CX-other.CX), float64(label.CY-other.CY))
					if dist < 200 {
						nearNumbered = true
						break
					}
				}
				if nearNumbered {
					continue
				}
			}
			next = append(next, label)
		}
		filtered = next
	}

	var specific []models.BathroomLabel
	for _, label := range filtered {
		if wcNMPattern.MatchString(NormalizeText(label.LabelText)) {
			specific = append(specific, label)
		}
	}
	if len(specific) == 0 {
		return filtered
	}

	deduped := make([]models.BathroomLabel, 0, len(filtered))
	for _, label := range filtered {
		if NormalizeText(label.LabelText) == "WC" {
			nearSpecific := false
			for _, other := range specific {
				dist := math.Hypot(float64(label.CX-other.CX), float64(label.CY-other.CY))
				if dist < 120 {
					nearSpecific = true
					break
				}
			}
			if nearSpecific {
				continue
			}
		}
		deduped = append(deduped, label)
	}
	filtered = deduped

	var aSeries []models.BathroomLabel
	for _, label := range filtered {
		if strings.HasPrefix(label.RoomCode, "A") {
			aSeries = append(aSeries, label)
		}
	}
	if len(aSeries) > 0 {
		next := make([]models.BathroomLabel, 0, len(filtered))
		for _, label := range filtered {
			if label.RoomCode == "" && NormalizeText(label.LabelText) == "WC" {
				near := false
				for _, other := range aSeries {
					dist := math.Hypot(float64(label.CX-other.CX), float64(label.CY-other.CY))
					if dist < 280 {
						near = true
						break
					}
				}
				if near {
					continue
				}
			}
			next = append(next, label)
		}
		filtered = next
	}

	var paired []models.BathroomLabel
	for _, label := range filtered {
		if label.Source == "paired" && label.RoomCode != "" {
			paired = append(paired, label)
		}
	}
	if len(paired) > 0 {
		next := make([]models.BathroomLabel, 0, len(filtered))
		for _, label := range filtered {
			if label.RoomCode != "" || label.Source != "label_only" {
				next = append(next, label)
				continue
			}
			if !IsBathroomLabelType(NormalizeText(label.LabelText)) {
				next = append(next, label)
				continue
			}
			nearPaired := false
			for _, other := range paired {
				dist := math.Hypot(float64(label.CX-other.CX), float64(label.CY-other.CY))
				if dist < 280 {
					nearPaired = true
					break
				}
			}
			if nearPaired {
				continue
			}
			next = append(next, label)
		}
		filtered = next
	}

	return filtered
}

func hasWcStallContext(words []models.OcrWord, label models.BathroomLabel) bool {
	for _, w := range words {
		if !isWcAreaMarker(w.Text) && !IsBathroomToken(w.Text) && !isBathroomMisread(w.Text) {
			continue
		}
		if math.Hypot(float64(w.CX()-label.CX), float64(w.CY()-label.CY)) < 220 {
			return true
		}
	}
	return false
}

func hasASeriesColumnMate(labels []models.BathroomLabel, label models.BathroomLabel, words []models.OcrWord) bool {
	for _, other := range labels {
		if other.RoomCode == label.RoomCode || !strings.HasPrefix(other.RoomCode, "A") {
			continue
		}
		if absInt(other.CX-label.CX) > 220 || absInt(other.CY-label.CY) > 950 {
			continue
		}
		if hasWcStallContext(words, other) {
			return true
		}
	}
	return false
}
