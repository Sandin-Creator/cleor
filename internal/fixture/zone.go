package fixture

import (
	"image"
	"image/color"
	"strings"

	"github.com/cleor/cleor/pkg/models"
	"gocv.io/x/gocv"
)

// letterRoomFixtureBandRows returns ROI-local row bounds for fixture search in WC/N and WC/M rooms.
// The band starts below the room label and stops before adjacent rooms (e.g. TEKN below WC M).
func letterRoomFixtureBandRows(h models.LabelHighlight, oy, roiRows int) (yStart, yEnd int) {
	ly, lh := h.BBox[1], h.BBox[3]
	labelBottom := ly + lh
	switch strings.ToUpper(h.RoomID) {
	case "M":
		yStart = max(0, labelBottom+10-oy)
		yEnd = min(roiRows, ly+230-oy)
	case "N":
		yStart = max(0, ly-15-oy)
		yEnd = min(roiRows, ly+200-oy)
	default:
		return 0, roiRows
	}
	if yEnd <= yStart {
		return 0, roiRows
	}
	return yStart, yEnd
}

// letterRoomMaxFixtureY is the global Y limit for fixtures below a letter-room label.
func letterRoomMaxFixtureY(h models.LabelHighlight) int {
	ly := h.BBox[1]
	switch strings.ToUpper(h.RoomID) {
	case "M":
		return ly + 230
	case "N":
		return ly + 200
	default:
		return ly + 220
	}
}

// markerInLetterRoomZone checks tight bathroom bounds with a small sink margin.
func markerInLetterRoomZone(m models.FixtureMarker, h models.LabelHighlight, imgW, imgH int) bool {
	x1, y1, x2, y2 := BathroomZoneBounds(h, imgW, imgH, 320, 220, 60, false)
	margin := 0
	if m.Type == models.FixtureSink {
		margin = 25
	}
	return m.X >= x1-margin && m.X <= x2+margin && m.Y >= y1-margin && m.Y <= y2+margin
}

// LabelCenter returns the center of a highlight bbox.
func LabelCenter(h models.LabelHighlight) (int, int) {
	x, y, w, ht := h.BBox[0], h.BBox[1], h.BBox[2], h.BBox[3]
	return x + w/2, y + ht/2
}

// LabelExclusionRect is label text + room area — exclude from fixture markers.
func LabelExclusionRect(h models.LabelHighlight, pad, downExtra int) (x1, y1, x2, y2 int) {
	lx, ly, lw, lh := h.BBox[0], h.BBox[1], h.BBox[2], h.BBox[3]
	if h.Source == "stall_door" {
		doorW := min(48, lw/5)
		return lx + lw - doorW - pad, ly - pad, lx + lw + pad, ly + lh + pad + downExtra
	}
	return lx - pad, ly - pad, lx + lw + pad, ly + lh + pad + downExtra
}

// ExtractLabelROI crops a search region around a bathroom label and masks the label box white.
func ExtractLabelROI(gray gocv.Mat, highlight models.LabelHighlight, up, side, down int) (gocv.Mat, int, int) {
	lx, ly, lw, lh := highlight.BBox[0], highlight.BBox[1], highlight.BBox[2], highlight.BBox[3]
	cx, cy := lx+lw/2, ly+lh/2
	h, w := gray.Rows(), gray.Cols()
	roomID := highlight.RoomID

	letterRoom := len(roomID) == 1 && isLetterRoom(roomID)
	pad := 0
	if letterRoom {
		pad = 40
	}

	var x1, x2 int
	upper := strings.ToUpper(roomID)
	switch {
	case highlight.Source == "stall_door":
		x1 = max(0, lx-16)
		x2 = min(w, lx+lw+16)
	case letterRoom && upper == "N":
		x1 = max(0, cx-int(float64(side)*0.65)-pad)
		x2 = min(w, cx+int(float64(side)*1.25)+pad)
	case letterRoom && upper == "M":
		x1 = max(0, cx-int(float64(side)*0.65)-pad)
		x2 = min(w, cx+int(float64(side)*1.75)+pad)
	case strings.HasSuffix(roomID, "17"):
		x1 = max(0, cx-int(float64(side)*1.15))
		x2 = min(w, cx+int(float64(side)*0.55))
	case strings.HasSuffix(roomID, "18"):
		x1 = max(0, cx-int(float64(side)*0.55))
		x2 = min(w, cx+int(float64(side)*1.15))
	case strings.HasPrefix(roomID, "A"):
		x1 = max(0, cx-int(float64(side)*1.25))
		x2 = min(w, cx+int(float64(side)*0.55))
	default:
		x1 = max(0, cx-side)
		x2 = min(w, cx+side)
	}

	var y1, y2 int
	switch {
	case highlight.Source == "stall_door":
		y1 = max(0, ly-16)
		y2 = min(h, ly+lh+16)
	case letterRoom && upper == "N":
		y1 = max(0, cy-up)
		y2 = min(h, cy+max(120, int(float64(down)*0.85)))
	case letterRoom && upper == "M":
		y1 = max(0, cy-int(float64(up)*0.35))
		y2 = min(h, cy+int(float64(down)*1.85))
	case strings.HasPrefix(roomID, "A"):
		y1 = max(0, cy-int(float64(up)*0.65))
		y2 = min(h, cy+int(float64(down)*1.6))
	default:
		y1 = max(0, cy-up)
		y2 = min(h, cy+down)
	}

	roiRegion := gray.Region(image.Rect(x1, y1, x2, y2))
	roi := gocv.NewMat()
	roiRegion.CopyTo(&roi)
	roiRegion.Close()

	gocv.Rectangle(&roi, image.Rect(
		max(0, lx-x1-14), max(0, ly-y1-14),
		min(roi.Cols(), lx+lw-x1+14), min(roi.Rows(), ly+lh-y1+14),
	), color.RGBA{255, 255, 255, 255}, -1)

	return roi, x1, y1
}

// MaskLabelBoxesInROI whitens room label areas inside a ROI.
func MaskLabelBoxesInROI(roi *gocv.Mat, highlights []models.LabelHighlight, ox, oy, pad int) {
	for _, h := range highlights {
		ex1, ey1, ex2, ey2 := LabelExclusionRect(h, pad, 55)
		rx1 := max(0, ex1-ox)
		ry1 := max(0, ey1-oy)
		rx2 := min(roi.Cols(), ex2-ox)
		ry2 := min(roi.Rows(), ey2-oy)
		if rx2 > rx1 && ry2 > ry1 {
			gocv.Rectangle(roi, image.Rect(rx1, ry1, rx2, ry2), color.RGBA{255, 255, 255, 255}, -1)
		}
	}
}

// BathroomZoneBounds returns (x1, y1, x2, y2) search zone around a bathroom label.
func BathroomZoneBounds(highlight models.LabelHighlight, imgW, imgH, up, side, down int, expanded bool) (x1, y1, x2, y2 int) {
	if highlight.Source == "stall_door" {
		lx, ly, lw, lh := highlight.BBox[0], highlight.BBox[1], highlight.BBox[2], highlight.BBox[3]
		pad := 24
		return max(0, lx-pad), max(0, ly-pad), min(imgW, lx+lw+pad), min(imgH, ly+lh+pad)
	}
	if expanded {
		up = int(float64(up) * 1.35)
		side = int(float64(side) * 1.4)
		down = int(float64(down) * 2.0)
	}
	lx, ly, lw, lh := highlight.BBox[0], highlight.BBox[1], highlight.BBox[2], highlight.BBox[3]
	cx, cy := lx+lw/2, ly+lh/2
	roomID := highlight.RoomID

	letterRoom := len(roomID) == 1 && isLetterRoom(roomID)
	pad := 0
	if letterRoom {
		pad = 40
	}

	upper := strings.ToUpper(roomID)
	switch {
	case letterRoom && upper == "N":
		x1 = max(0, cx-int(float64(side)*0.65)-pad)
		x2 = min(imgW, cx+int(float64(side)*1.25)+pad)
		y1 = max(0, cy-up)
		y2 = min(imgH, cy+max(120, int(float64(down)*0.85)))
	case letterRoom && upper == "M":
		x1 = max(0, cx-int(float64(side)*0.65)-pad)
		x2 = min(imgW, cx+int(float64(side)*1.75)+pad)
		y1 = max(0, cy-int(float64(up)*0.35))
		y2 = min(imgH, cy+int(float64(down)*1.85))
	case strings.HasSuffix(roomID, "17"):
		x1 = max(0, cx-int(float64(side)*1.15))
		x2 = min(imgW, cx+int(float64(side)*0.55))
		y1 = max(0, cy-up)
		y2 = min(imgH, cy+down)
	case strings.HasSuffix(roomID, "18"):
		x1 = max(0, cx-int(float64(side)*0.55))
		x2 = min(imgW, cx+int(float64(side)*1.15))
		y1 = max(0, cy-up)
		y2 = min(imgH, cy+down)
	case strings.HasPrefix(roomID, "A"):
		x1 = max(0, cx-int(float64(side)*1.25))
		x2 = min(imgW, cx+int(float64(side)*0.55))
		y1 = max(0, cy-int(float64(up)*0.65))
		y2 = min(imgH, cy+int(float64(down)*1.6))
	default:
		x1 = max(0, cx-side)
		x2 = min(imgW, cx+side)
		y1 = max(0, cy-up)
		y2 = min(imgH, cy+down)
	}
	return x1, y1, x2, y2
}

// CombinedBathroomBounds returns union bounding box covering all bathroom zones.
func CombinedBathroomBounds(highlights []models.LabelHighlight, imgW, imgH int, expanded bool, pad int) (x1, y1, x2, y2 int) {
	if len(highlights) == 0 {
		return 0, 0, imgW, imgH
	}
	x1, y1 = imgW, imgH
	x2, y2 = 0, 0
	for _, h := range highlights {
		bx1, by1, bx2, by2 := BathroomZoneBounds(h, imgW, imgH, 320, 220, 60, expanded)
		if bx1 < x1 {
			x1 = bx1
		}
		if by1 < y1 {
			y1 = by1
		}
		if bx2 > x2 {
			x2 = bx2
		}
		if by2 > y2 {
			y2 = by2
		}
	}
	x1 = max(0, x1-pad)
	y1 = max(0, y1-pad)
	x2 = min(imgW, x2+pad)
	y2 = min(imgH, y2+pad)
	return x1, y1, x2, y2
}

// MarkerOnLabel reports whether a marker sits on a label exclusion rect.
func MarkerOnLabel(marker models.FixtureMarker, highlights []models.LabelHighlight, pad int) bool {
	for _, h := range highlights {
		x1, y1, x2, y2 := LabelExclusionRect(h, pad, 55)
		if marker.X >= x1 && marker.X <= x2 && marker.Y >= y1 && marker.Y <= y2 {
			return true
		}
	}
	return false
}

// MarkerOnLabelRow rejects fixtures on the same text row as WC N / area labels.
func MarkerOnLabelRow(marker models.FixtureMarker, highlights []models.LabelHighlight) bool {
	if !UsesLetterRooms(highlights) {
		return false
	}
	for _, h := range highlights {
		lx, ly, lw, lh := h.BBox[0], h.BBox[1], h.BBox[2], h.BBox[3]
		if marker.X >= lx-6 && marker.X <= lx+lw+6 &&
			marker.Y >= ly-6 && marker.Y <= ly+lh+8 {
			return true
		}
		if marker.Y >= ly-12 && marker.Y <= ly+lh+8 {
			cx := lx + lw/2
			if abs(marker.X-cx) < lw/2+15 {
				return true
			}
		}
	}
	return false
}

// ZoneBoundsForHighlight returns bathroom search bounds using room-type-specific margins.
func ZoneBoundsForHighlight(h models.LabelHighlight, imgW, imgH int, expanded bool) (x1, y1, x2, y2 int) {
	if h.Source == "stall_door" {
		lx, ly, lw, lh := h.BBox[0], h.BBox[1], h.BBox[2], h.BBox[3]
		pad := 24
		return max(0, lx-pad), max(0, ly-pad), min(imgW, lx+lw+pad), min(imgH, ly+lh+pad)
	}
	up, side, down := 320, 220, 60
	if strings.HasPrefix(h.RoomID, "A") {
		up, side, down = 220, 200, 420
	}
	return BathroomZoneBounds(h, imgW, imgH, up, side, down, expanded)
}

// MarkerInRoomZone reports whether marker lies inside the search zone for a bathroom label.
func MarkerInRoomZone(marker models.FixtureMarker, highlight models.LabelHighlight, imgW, imgH int) bool {
	x1, y1, x2, y2 := ZoneBoundsForHighlight(highlight, imgW, imgH, UsesLetterRooms([]models.LabelHighlight{highlight}))
	return marker.X >= x1 && marker.X <= x2 && marker.Y >= y1 && marker.Y <= y2
}

// UsesASeriesRooms reports whether any highlight uses A### room IDs.
func UsesASeriesRooms(highlights []models.LabelHighlight) bool {
	for _, h := range highlights {
		if strings.HasPrefix(h.RoomID, "A") && len(h.RoomID) == 4 {
			return true
		}
	}
	return false
}

// UsesLetterRooms reports whether any highlight uses single-letter room IDs N or M.
func UsesLetterRooms(highlights []models.LabelHighlight) bool {
	for _, h := range highlights {
		rid := h.RoomID
		if len(rid) == 1 && isLetterRoom(rid) {
			return true
		}
	}
	return false
}

// FixtureDetectionHighlights prefers numbered or A-series room labels when present.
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

func isLetterRoom(roomID string) bool {
	u := strings.ToUpper(roomID)
	return u == "N" || u == "M"
}

func max(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func abs(x int) int {
	if x < 0 {
		return -x
	}
	return x
}
