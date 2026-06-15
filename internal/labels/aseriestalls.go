package labels

import (
	"math"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/cleor/cleor/pkg/models"
)

var (
	alphaRoomCodePattern    = regexp.MustCompile(`^A\d{3}$`)
	alphaRoomCodeSubPattern = regexp.MustCompile(`A\d{3}`)
	partialAlphaRoomPattern = regexp.MustCompile(`^A\d{1,2}$`)
	wcAreaMarkerPattern     = regexp.MustCompile(`^1[,.]5`)
)

// IsAlphaRoomCode reports whether text is or contains an A### room code.
func IsAlphaRoomCode(text string) bool {
	n := NormalizeText(text)
	if alphaRoomCodePattern.MatchString(n) {
		return true
	}
	if m := alphaRoomCodeSubPattern.FindString(n); m != "" {
		return strings.HasPrefix(m, "A")
	}
	return false
}

// ExtractAlphaRoomCode returns A### from OCR text, repairing common M→A misreads.
func ExtractAlphaRoomCode(text string) string {
	n := NormalizeText(text)
	n = strings.ReplaceAll(n, "M12", "A12")
	if alphaRoomCodePattern.MatchString(n) {
		return n
	}
	if m := alphaRoomCodeSubPattern.FindString(n); m != "" {
		return m
	}
	if partialAlphaRoomPattern.MatchString(n) {
		return n
	}
	return ""
}

func isPairableRoomCode(code string) bool {
	return strings.HasPrefix(code, "10") || strings.HasPrefix(code, "A")
}

func isWcAreaMarker(text string) bool {
	n := strings.TrimSpace(text)
	return wcAreaMarkerPattern.MatchString(n)
}

func isBathroomMisread(text string) bool {
	n := NormalizeText(text)
	switch n {
	case "WO", "W0":
		return true
	default:
		return false
	}
}

// PrepareOCRWords expands composites, repairs split A-series codes, and normalizes WC misreads.
func PrepareOCRWords(words []models.OcrWord) []models.OcrWord {
	words = ExpandMergedRoomTokens(words)
	words = RepairAlphaRoomTokens(words)
	all := append(words, BuildCompositeLabels(words)...)
	all = append(all, NormalizeBathroomMisreads(all)...)
	return all
}

// RepairAlphaRoomTokens merges split OCR like "A12" + "8"/"On" into A128.
func RepairAlphaRoomTokens(words []models.OcrWord) []models.OcrWord {
	extra := make([]models.OcrWord, 0)
	for _, w := range words {
		prefix := ExtractAlphaRoomCode(w.Text)
		if !partialAlphaRoomPattern.MatchString(prefix) || len(prefix) >= 4 {
			continue
		}
		for _, other := range words {
			if other.Text == w.Text && other.Left == w.Left && other.Top == w.Top {
				continue
			}
			dist := math.Hypot(float64(other.CX()-w.CX()), float64(other.CY()-w.CY()))
			if dist > 70 {
				continue
			}
			suffix := suffixDigit(other.Text)
			if suffix == "" {
				continue
			}
			code := prefix + suffix
			if !alphaRoomCodePattern.MatchString(code) {
				continue
			}
			left := min(w.Left, other.Left)
			top := min(w.Top, other.Top)
			right := max(w.Left+w.Width, other.Left+other.Width)
			bottom := max(w.Top+w.Height, other.Top+other.Height)
			extra = append(extra, models.OcrWord{
				Text: code, Conf: min(w.Conf, other.Conf),
				Left: left, Top: top, Width: right - left, Height: bottom - top,
			})
		}
	}
	return append(words, extra...)
}

func suffixDigit(text string) string {
	n := NormalizeText(text)
	if len(n) == 1 && n[0] >= '0' && n[0] <= '9' {
		return n
	}
	switch n {
	case "ON", "O", "N":
		return "8"
	case "G", "9":
		return "9"
	case "S", "5":
		return "5"
	}
	return ""
}

// NormalizeBathroomMisreads promotes wo/we OCR tokens to WC bathroom labels.
func NormalizeBathroomMisreads(words []models.OcrWord) []models.OcrWord {
	out := make([]models.OcrWord, 0)
	for _, w := range words {
		if !isBathroomMisread(w.Text) {
			continue
		}
		out = append(out, models.OcrWord{
			Text: "WC", Conf: w.Conf,
			Left: w.Left, Top: w.Top, Width: w.Width, Height: w.Height,
		})
	}
	return out
}

type stallColumn struct {
	cx       int
	stalls   []stallEntry
	baseCode int
}

type stallEntry struct {
	cx, cy    int
	roomCode  string
	conf      float64
	hasWC     bool
	inferred  bool
}

// FindASeriesStallLabels finds vertically stacked A-series WC stalls seeded from verified A###+WC pairs.
func FindASeriesStallLabels(words []models.OcrWord, imgW, imgH int, pairedCodes map[string]bool) []models.BathroomLabel {
	const (
		colBand     = 200
		stallTokenY = 200
	)

	var roomWords, wcWords []models.OcrWord
	for _, w := range words {
		code := ExtractAlphaRoomCode(w.Text)
		if alphaRoomCodePattern.MatchString(code) {
			roomWords = append(roomWords, w)
		}
		if IsBathroomToken(w.Text) || isBathroomMisread(w.Text) {
			wcWords = append(wcWords, w)
		}
	}
	if len(roomWords) == 0 && len(wcWords) == 0 {
		return nil
	}

	type seed struct {
		code string
		cx   int
		cy   int
		conf float64
	}
	var seeds []seed
	for _, room := range roomWords {
		code := ExtractAlphaRoomCode(room.Text)
		if !alphaRoomCodePattern.MatchString(code) {
			continue
		}
		nearWC := false
		for _, wc := range wcWords {
			if math.Hypot(float64(wc.CX()-room.CX()), float64(wc.CY()-room.CY())) > stallTokenY {
				continue
			}
			nearWC = true
			break
		}
		if !nearWC {
			continue
		}
		seeds = append(seeds, seed{code: code, cx: room.CX(), cy: room.CY(), conf: room.Conf / 100.0})
	}

	var columns []stallColumn
	addToColumn := func(cx, cy int, code string, conf float64, hasWC, inferred bool) {
		for i := range columns {
			if absInt(columns[i].cx-cx) > colBand {
				continue
			}
			for _, s := range columns[i].stalls {
				if s.roomCode == code && code != "" {
					return
				}
				if absInt(s.cy-cy) < stallTokenY {
					return
				}
			}
			columns[i].cx = (columns[i].cx + cx) / 2
			columns[i].stalls = append(columns[i].stalls, stallEntry{cx: cx, cy: cy, roomCode: code, conf: conf, hasWC: hasWC, inferred: inferred})
			return
		}
		columns = append(columns, stallColumn{cx: cx, stalls: []stallEntry{{cx: cx, cy: cy, roomCode: code, conf: conf, hasWC: hasWC, inferred: inferred}}})
	}

	for _, s := range seeds {
		addToColumn(s.cx, s.cy, s.code, s.conf, true, false)
		if n, err := strconv.Atoi(strings.TrimPrefix(s.code, "A")); err == nil {
			for i := range columns {
				if absInt(columns[i].cx-s.cx) <= colBand {
					if columns[i].baseCode == 0 || n < columns[i].baseCode {
						columns[i].baseCode = n
					}
				}
			}
		}
	}

	// Attach orphan WC tokens in seeded columns.
	for _, wc := range wcWords {
		for i := range columns {
			if columns[i].baseCode == 0 {
				continue
			}
			if absInt(columns[i].cx-wc.CX()) > colBand {
				continue
			}
			claimed := false
			for _, s := range columns[i].stalls {
				if absInt(s.cy-wc.CY()) < stallTokenY {
					claimed = true
					break
				}
			}
			if claimed {
				continue
			}
			addToColumn(wc.CX(), wc.CY(), "", wc.Conf/100.0, true, false)
		}
	}

	for i := range columns {
		if columns[i].baseCode == 0 {
			continue
		}
		sort.Slice(columns[i].stalls, func(a, b int) bool { return columns[i].stalls[a].cy < columns[i].stalls[b].cy })
		pairedInCol := 0
		maxPairedNum := columns[i].baseCode - 1
		for code := range pairedCodes {
			if !alphaRoomCodePattern.MatchString(code) {
				continue
			}
			n, err := strconv.Atoi(strings.TrimPrefix(code, "A"))
			if err != nil {
				continue
			}
			if n < columns[i].baseCode || n > columns[i].baseCode+2 {
				continue
			}
			pairedInCol++
			if n > maxPairedNum {
				maxPairedNum = n
			}
		}
		skipSlots := pairedInCol
		if skipSlots > len(columns[i].stalls) {
			skipSlots = len(columns[i].stalls)
		}
		nextNum := maxPairedNum + 1
		for j := skipSlots; j < len(columns[i].stalls); j++ {
			if columns[i].stalls[j].roomCode != "" && !pairedCodes[columns[i].stalls[j].roomCode] {
				if n, err := strconv.Atoi(strings.TrimPrefix(columns[i].stalls[j].roomCode, "A")); err == nil && n >= nextNum {
					nextNum = n + 1
				}
				continue
			}
			columns[i].stalls[j].roomCode = ""
			code := "A" + strconv.Itoa(nextNum)
			if alphaRoomCodePattern.MatchString(code) {
				columns[i].stalls[j].roomCode = code
				columns[i].stalls[j].hasWC = true
				nextNum++
			}
		}
		emitCount := 0
		for j, s := range columns[i].stalls {
			if j < skipSlots {
				continue
			}
			if s.roomCode != "" && s.hasWC && !pairedCodes[s.roomCode] {
				emitCount++
			}
		}
		columns[i].stalls = inferMissingColumnStalls(columns[i].stalls, nextNum, columns[i].cx, 3-pairedInCol-emitCount)
	}

	labels := make([]models.BathroomLabel, 0)
	for _, col := range columns {
		if col.baseCode == 0 {
			continue
		}
		skip := 0
		for code := range pairedCodes {
			n, err := strconv.Atoi(strings.TrimPrefix(code, "A"))
			if err != nil {
				continue
			}
			if n >= col.baseCode && n <= col.baseCode+2 {
				skip++
			}
		}
		for j, s := range col.stalls {
			if j < skip {
				continue
			}
			if s.roomCode == "" || !s.hasWC || pairedCodes[s.roomCode] {
				continue
			}
			src := "paired"
			if s.inferred {
				src = "stall_inferred"
			}
			roomCode := s.roomCode
			if s.inferred && s.conf < 0.65 {
				roomCode = ""
			}
			labels = append(labels, models.BathroomLabel{
				LabelText:  "WC",
				RoomCode:   roomCode,
				CX:         s.cx,
				CY:         s.cy,
				Confidence: round3(s.conf),
				Source:     src,
			})
		}
	}
	return labels
}

func inferMissingColumnStalls(stalls []stallEntry, nextNum, cx, want int) []stallEntry {
	if want <= 0 {
		return stalls
	}
	gaps := make([]int, 0)
	for i := 1; i < len(stalls); i++ {
		gaps = append(gaps, stalls[i].cy-stalls[i-1].cy)
	}
	pitch := 440
	if len(gaps) > 0 {
		sort.Ints(gaps)
		pitch = gaps[len(gaps)/2]
		if pitch < 360 {
			pitch = 440
		}
	}

	for added := 0; added < want; added++ {
		last := stalls[len(stalls)-1]
		code := "A" + strconv.Itoa(nextNum)
		if !alphaRoomCodePattern.MatchString(code) {
			break
		}
		stalls = append(stalls, stallEntry{
			cx: cx, cy: last.cy + pitch,
			roomCode: code, conf: 0.55, hasWC: true, inferred: true,
		})
		nextNum++
	}
	return stalls
}

func absInt(x int) int {
	if x < 0 {
		return -x
	}
	return x
}

func maxF(a, b float64) float64 {
	if a > b {
		return a
	}
	return b
}

// UsesASeriesRooms reports whether highlights use A### room IDs.
func UsesASeriesRooms(highlights []models.LabelHighlight) bool {
	for _, h := range highlights {
		if strings.HasPrefix(h.RoomID, "A") && len(h.RoomID) == 4 {
			return true
		}
	}
	return false
}
