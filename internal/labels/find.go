package labels

import (
	"math"
	"regexp"
	"strings"

	"github.com/cleor/cleor/pkg/models"
)

var wcSuffixPattern = regexp.MustCompile(`(?i)^WC/([NM])$`)

func ocrScaleFactor(imgW, imgH int) float64 {
	return math.Sqrt(float64(imgW*imgH) / 700_000)
}

func isDimensionContext(words []models.OcrWord, roomWord models.OcrWord, maxDist float64) bool {
	for _, other := range words {
		if ocrWordEqual(other, roomWord) {
			continue
		}
		dist := math.Hypot(float64(other.CX()-roomWord.CX()), float64(other.CY()-roomWord.CY()))
		if dist > maxDist {
			continue
		}
		if other.Text == "<" || other.Text == "=" || other.Text == ">" ||
			other.Text == "H" || other.Text == "h" {
			return true
		}
		if matched, _ := regexp.MatchString(`(?i)^[hH]\s*=`, other.Text); matched {
			return true
		}
		if matched, _ := regexp.MatchString(`(?i)^[hH]$`, other.Text); matched {
			return true
		}
	}
	return false
}

func ocrWordEqual(a, b models.OcrWord) bool {
	return a.Text == b.Text && a.Conf == b.Conf &&
		a.Left == b.Left && a.Top == b.Top &&
		a.Width == b.Width && a.Height == b.Height
}

// FindBathroomLabels locates bathroom labels by pairing OCR tokens with room codes.
func FindBathroomLabels(words []models.OcrWord, imgW, imgH int) []models.BathroomLabel {
	scale := 1.0
	if imgW > 0 && imgH > 0 {
		scale = ocrScaleFactor(imgW, imgH)
	}
	pairDist := max(150, int(150*scale))
	alphaPairDist := 140
	dimDist := max(60, int(60*scale))

	allWords := PrepareOCRWords(words)
	labels := make([]models.BathroomLabel, 0)
	usedRoomCodes := make(map[string]bool)

	var bathroomTokens, roomTokens []models.OcrWord
	for _, w := range allWords {
		if IsBathroomToken(w.Text) || isBathroomMisread(w.Text) {
			bathroomTokens = append(bathroomTokens, w)
		}
		if IsRoomCode(w.Text) {
			roomTokens = append(roomTokens, w)
		}
	}

	for _, bath := range bathroomTokens {
		labelText := NormalizeText(bath.Text)
		if m := wcSuffixPattern.FindStringSubmatch(labelText); m != nil {
			labels = append(labels, models.BathroomLabel{
				LabelText:  labelText,
				RoomCode:   strings.ToUpper(m[1]),
				CX:         bath.CX(),
				CY:         bath.CY(),
				Confidence: bath.Conf / 100.0,
				Source:     "label_only",
			})
			continue
		}

		var bestRoom *models.OcrWord
		bestDist := float64(pairDist)

		for i := range roomTokens {
			room := &roomTokens[i]
			code := ExtractRoomCode(room.Text)
			if usedRoomCodes[code] || !isPairableRoomCode(code) {
				continue
			}
			if strings.HasPrefix(code, "A") && !alphaRoomCodePattern.MatchString(code) {
				continue
			}
			pairLimit := float64(pairDist)
			if strings.HasPrefix(code, "A") {
				pairLimit = float64(alphaPairDist)
			}
			dist := math.Hypot(float64(room.CX()-bath.CX()), float64(room.CY()-bath.CY()))
			if dist < pairLimit && dist < bestDist {
				bestDist = dist
				bestRoom = room
			}
		}

		if bestRoom != nil {
			code := ExtractRoomCode(bestRoom.Text)
			usedRoomCodes[code] = true
			labels = append(labels, models.BathroomLabel{
				LabelText:  NormalizeText(bath.Text),
				RoomCode:   code,
				CX:         bestRoom.CX(),
				CY:         bestRoom.CY(),
				Confidence: min(bath.Conf, bestRoom.Conf) / 100.0,
				Source:     "paired",
			})
		} else {
			labelText := NormalizeText(bath.Text)
			roomCode := ""
			if m := wcSuffixPattern.FindStringSubmatch(labelText); m != nil {
				roomCode = strings.ToUpper(m[1])
			}
			labels = append(labels, models.BathroomLabel{
				LabelText:  labelText,
				RoomCode:   roomCode,
				CX:         bath.CX(),
				CY:         bath.CY(),
				Confidence: bath.Conf / 100.0,
				Source:     "label_only",
			})
		}
	}

	for _, room := range roomTokens {
		code := ExtractRoomCode(room.Text)
		if usedRoomCodes[code] || !strings.HasPrefix(code, "10") {
			continue
		}
		if isDimensionContext(words, room, float64(dimDist)) {
			continue
		}

		labels = append(labels, models.BathroomLabel{
			LabelText:  "",
			RoomCode:   code,
			CX:         room.CX(),
			CY:         room.CY(),
			Confidence: room.Conf / 100.0,
			Source:     "area_validated",
		})
	}

	for _, stall := range FindASeriesStallLabels(allWords, imgW, imgH, usedRoomCodes) {
		if usedRoomCodes[stall.RoomCode] {
			continue
		}
		dup := false
		for _, existing := range labels {
			if !strings.HasPrefix(existing.RoomCode, "A") {
				continue
			}
			if absInt(existing.CX-stall.CX) > 220 {
				continue
			}
			if absInt(existing.CY-stall.CY) < 320 {
				dup = true
				break
			}
		}
		if dup {
			continue
		}
		usedRoomCodes[stall.RoomCode] = true
		labels = append(labels, stall)
	}

	return labels
}
