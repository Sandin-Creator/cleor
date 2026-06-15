package room

import (
	"encoding/json"
	"fmt"
	"image"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/cleor/cleor/internal/labels"
	"github.com/cleor/cleor/pkg/models"
	"gocv.io/x/gocv"
)

var (
	wcNMPattern    = regexp.MustCompile(`(?i)^WC/[NM]$`)
	roiTypePattern = regexp.MustCompile(`W[CCEE]\s*/\s*([NM])`)
	roiWCPattern   = regexp.MustCompile(`W[CCEE]`)
)

// InferRoomType infers bathroom type (WC/N, WC/M, etc.) from OCR tokens near the room label.
func InferRoomType(words []models.OcrWord, imagePath string, roomCX, roomCY int, roomID string) (string, float64) {
	_ = roomID
	allWords := append(words, labels.BuildCompositeLabels(words)...)
	bestLabel := ""
	bestConf := 0.0

	for _, word := range allWords {
		dist := math.Hypot(float64(word.CX()-roomCX), float64(word.CY()-roomCY))
		if dist > 110 {
			continue
		}
		normalized := labels.NormalizeText(word.Text)
		if wcNMPattern.MatchString(normalized) {
			if word.Conf > bestConf {
				bestLabel = normalized
				bestConf = word.Conf
			}
		} else if (normalized == "WC" || normalized == "WC/") && word.Conf > bestConf {
			bestLabel = normalized
			bestConf = word.Conf
		} else if labels.IsBathroomToken(word.Text) && strings.Contains(normalized, "/") && word.Conf > bestConf {
			bestLabel = normalized
			bestConf = word.Conf
		}
	}

	var wcToken, slashToken *models.OcrWord
	suffixLetter := ""
	for i := range allWords {
		word := &allWords[i]
		dist := math.Hypot(float64(word.CX()-roomCX), float64(word.CY()-roomCY))
		if dist > 100 {
			continue
		}
		norm := labels.NormalizeText(word.Text)
		switch {
		case norm == "WC" || norm == "WE":
			wcToken = word
		case word.Text == "/":
			slashToken = word
		case len(word.Text) == 1 && strings.Contains("NMnm", word.Text):
			suffixLetter = strings.ToUpper(word.Text)
		}
	}

	if wcToken != nil && slashToken != nil && suffixLetter != "" {
		assembled := "WC/" + suffixLetter
		conf := (wcToken.Conf + slashToken.Conf) / 2
		if conf >= bestConf {
			bestLabel = assembled
			bestConf = conf
		}
	} else if wcToken != nil && slashToken != nil {
		if slashToken.CX() > wcToken.CX() && abs(slashToken.CY()-wcToken.CY()) < 25 {
			conf := (wcToken.Conf + slashToken.Conf) / 2
			if conf >= bestConf {
				bestLabel = "WC/M"
				bestConf = conf
			}
		}
	}

	roiLabel, roiConf := ocrRoomTypeROI(imagePath, roomCX, roomCY)
	if roiLabel != "" && roiConf*100 >= bestConf {
		bestLabel = roiLabel
		bestConf = roiConf * 100
	}

	if bestLabel == "WC/" && wcToken != nil && slashToken != nil {
		if slashToken.CX() > wcToken.CX() {
			bestLabel = "WC/M"
		} else {
			bestLabel = "WC"
		}
	} else if bestLabel == "WC/" {
		bestLabel = "WC"
	}

	if bestLabel == "" {
		return "Unknown", 0
	}
	return bestLabel, bestConf / 100.0
}

func ocrRoomTypeROI(imagePath string, cx, cy int) (string, float64) {
	img := gocv.IMRead(imagePath, gocv.IMReadColor)
	if img.Empty() {
		return "", 0
	}
	defer img.Close()

	h, w := img.Rows(), img.Cols()
	x1 := max(0, cx-110)
	y1 := max(0, cy-40)
	x2 := min(w, cx+20)
	y2 := min(h, cy+15)
	if x2 <= x1 || y2 <= y1 {
		return "", 0
	}

	roi := img.Region(image.Rect(x1, y1, x2, y2))
	defer roi.Close()

	up := gocv.NewMat()
	defer up.Close()
	gocv.Resize(roi, &up, image.Point{}, 3, 3, gocv.InterpolationCubic)

	if err := os.MkdirAll("tmp", 0o755); err != nil {
		return "", 0
	}
	roiPath := filepath.Join("tmp", fmt.Sprintf("type_roi_%d_%d.png", cx, cy))
	if !gocv.IMWrite(roiPath, up) {
		return "", 0
	}

	base := filepath.Join("tmp", fmt.Sprintf("type_ocr_%d_%d", cx, cy))
	for _, psm := range []string{"11", "6"} {
		cmd := exec.Command("tesseract", roiPath, base, "-l", "fin+eng", "--psm", psm)
		if err := cmd.Run(); err != nil {
			continue
		}
		data, err := os.ReadFile(base + ".txt")
		if err != nil {
			continue
		}
		text := strings.ToUpper(strings.ReplaceAll(string(data), "\n", " "))
		if m := roiTypePattern.FindStringSubmatch(text); m != nil {
			return "WC/" + m[1], 0.75
		}
		if roiWCPattern.MatchString(text) {
			return "WC", 0.5
		}
	}
	return "", 0
}

// RefinePairedRoomTypes infers WC/N for an unknown room when a paired WC/M exists nearby.
func RefinePairedRoomTypes(segments []models.RoomSegment) {
	hasM := false
	for _, s := range segments {
		if s.RoomType == "WC/M" {
			hasM = true
			break
		}
	}
	if !hasM {
		return
	}
	for i := range segments {
		if segments[i].RoomType == "Unknown" || segments[i].RoomType == "WC" {
			segments[i].RoomType = "WC/N"
			segments[i].Confidence = math.Round(min(segments[i].Confidence+0.15, 0.95)*1000) / 1000
		}
	}
}

// ExtractPolygon extracts a simplified polygon and tight bounding box from the room mask.
func ExtractPolygon(roomMask gocv.Mat) (polygon [][2]int, bbox [4]int) {
	contours := gocv.FindContours(roomMask, gocv.RetrievalExternal, gocv.ChainApproxSimple)
	if len(contours) == 0 {
		return nil, [4]int{0, 0, 0, 0}
	}

	largestIdx := 0
	largestArea := 0.0
	for i := 0; i < len(contours); i++ {
		area := gocv.ContourArea(contours[i])
		if area > largestArea {
			largestArea = area
			largestIdx = i
		}
	}
	largest := contours[largestIdx]
	perimeter := gocv.ArcLength(largest, true)

	var pts [][2]int
	for _, factor := range []float64{0.03, 0.025, 0.02, 0.015, 0.01} {
		approx := gocv.ApproxPolyDP(largest, factor*perimeter, true)
		for _, p := range approx {
			pts = append(pts, [2]int{p.X, p.Y})
		}
		if len(pts) >= 4 && len(pts) <= 12 {
			polygon = pts
			break
		}
		pts = pts[:0]
	}
	if len(polygon) == 0 {
		approx := gocv.ApproxPolyDP(largest, 0.03*perimeter, true)
		for _, p := range approx {
			polygon = append(polygon, [2]int{p.X, p.Y})
		}
	}

	bounds, ok := maskBounds(roomMask)
	if !ok {
		return polygon, [4]int{0, 0, 0, 0}
	}
	bbox = [4]int{
		bounds.Min.X,
		bounds.Min.Y,
		bounds.Dx(),
		bounds.Dy(),
	}
	return polygon, bbox
}

// ComputeConfidence scores confidence from label, room number, type, and crop.
func ComputeConfidence(
	label models.BathroomLabel,
	roomType string,
	hasCrop, boundaryUncertain bool,
	typeConfidence float64,
) float64 {
	score := 0.0
	if label.RoomCode != "" {
		score += 0.30
	}
	if roomType != "" && roomType != "Unknown" {
		score += 0.25
		if strings.Contains(roomType, "/") {
			score += 0.10
		}
	}
	switch label.Source {
	case "paired":
		score += 0.10
	case "area_validated":
		score += 0.05
	}
	score += min(label.Confidence, 1.0) * 0.10
	score += min(typeConfidence, 1.0) * 0.10
	if hasCrop {
		score += 0.10
	}
	if boundaryUncertain {
		score = min(score, 0.82)
	}
	return math.Round(min(score, 0.99)*1000) / 1000
}

// ComputeReviewStatus returns green, yellow, or red review status for a room segment.
func ComputeReviewStatus(
	areaPx, minArea, maxArea int,
	boundaryUncertain bool,
	roomType string,
	label models.BathroomLabel,
) string {
	if areaPx < minArea || areaPx > maxArea {
		return "red"
	}

	hasWCLabel := label.RoomCode != "" && strings.HasPrefix(strings.ToUpper(roomType), "WC")
	if hasWCLabel && !boundaryUncertain {
		return "green"
	}
	if hasWCLabel {
		return "yellow"
	}
	if label.RoomCode != "" && roomType != "Unknown" {
		return "yellow"
	}
	return "yellow"
}

// ExportRoomCrop exports a tight isolated room crop with white background outside the mask.
func ExportRoomCrop(img, roomMask gocv.Mat, bbox [4]int, outputPath string, padding int) error {
	x, y, bw, bh := bbox[0], bbox[1], bbox[2], bbox[3]
	imgH, imgW := img.Rows(), img.Cols()

	x1 := max(0, x-padding)
	y1 := max(0, y-padding)
	x2 := min(imgW, x+bw+padding)
	y2 := min(imgH, y+bh+padding)

	crop := img.Region(image.Rect(x1, y1, x2, y2))
	defer crop.Close()
	maskCrop := roomMask.Region(image.Rect(x1, y1, x2, y2))
	defer maskCrop.Close()

	out := crop.Clone()
	defer out.Close()

	invMask := gocv.NewMat()
	defer invMask.Close()
	gocv.BitwiseNot(maskCrop, &invMask)
	white := gocv.NewMatWithSizeFromScalar(gocv.NewScalar(255, 255, 255, 0), out.Rows(), out.Cols(), gocv.MatTypeCV8UC3)
	defer white.Close()
	white.CopyToWithMask(&out, invMask)

	if err := os.MkdirAll(filepath.Dir(outputPath), 0o755); err != nil {
		return err
	}
	if !gocv.IMWrite(outputPath, out) {
		return fmt.Errorf("failed to write crop: %s", outputPath)
	}
	return nil
}

// WriteRoomsJSON writes room metadata for fixture counting (Phase 3).
func WriteRoomsJSON(path string, rooms []models.RoomSegment) error {
	type roomJSON struct {
		RoomID       string     `json:"room_id"`
		RoomType     string     `json:"room_type"`
		Confidence   float64    `json:"confidence"`
		ReviewStatus string     `json:"review_status"`
		BBox         [4]int     `json:"bbox"`
		Polygon      [][2]int   `json:"polygon"`
		CropPath     string     `json:"crop_path"`
		MaskPath     string     `json:"mask_path"`
	}
	out := make([]roomJSON, len(rooms))
	for i, r := range rooms {
		out[i] = roomJSON{
			RoomID:       r.RoomID,
			RoomType:     r.RoomType,
			Confidence:   r.Confidence,
			ReviewStatus: r.ReviewStatus,
			BBox:         r.BBox,
			Polygon:      r.Polygon,
			CropPath:     r.CropPath,
			MaskPath:     r.MaskPath,
		}
	}
	data, err := json.MarshalIndent(out, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o644)
}
