package fixture

import (
	"image"
	"testing"

	"github.com/cleor/cleor/internal/labels"
	"github.com/cleor/cleor/internal/ocr"
	"github.com/cleor/cleor/pkg/models"
	"gocv.io/x/gocv"
)

func TestTemplatePeaksTest1Rooms(t *testing.T) {
	imagePath := "../../tmp/test1-1.png"
	img := gocv.IMRead(imagePath, gocv.IMReadColor)
	if img.Empty() {
		t.Skip("test image missing")
	}
	defer img.Close()
	gray := gocv.NewMat()
	defer gray.Close()
	gocv.CvtColor(img, &gray, gocv.ColorBGRToGray)

	words, _ := ocr.RunTSV(imagePath)
	found := labels.FindBathroomLabels(words, gray.Cols(), gray.Rows())
	hl := labels.CollectLabelHighlights(words, labels.FilterBathroomLabels(found))
	refs, _ := LoadFixtureReferences("../../fixtures/reference", false)
	defer ReleaseRefs(refs)

	for _, h := range hl {
		roi, ox, oy := ExtractLabelROI(gray, h, 400, 300, 100)
		MaskLabelBoxesInROI(&roi, []models.LabelHighlight{h}, ox, oy, 14)
		t.Logf("room %s label cy=%d roi rows=%d oy=%d", h.RoomID, h.BBox[1]+h.BBox[3]/2, roi.Rows(), oy)
		for _, m := range MatchReferencesInROI(roi, ox, oy, refs) {
			t.Logf("  template %s %d,%d conf=%.2f", m.Type, m.X, m.Y, m.Confidence)
		}
		// mid band only (skip TEKN / label row)
		ly := h.BBox[1]
		yStart := max(0, ly+20-oy)
		yEnd := min(roi.Rows(), ly+220-oy)
		if yEnd > yStart {
			band := roi.Region(image.Rect(0, yStart, roi.Cols(), yEnd))
			t.Logf("  mid band y=%d..%d (global %d..%d)", yStart, yEnd, oy+yStart, oy+yEnd)
			for _, m := range MatchReferencesInROI(band, ox, oy+yStart, refs, WithMatchThresholds(map[string]float64{
				models.FixtureSink:   0.50,
				models.FixtureToilet: 0.38,
			})) {
				t.Logf("    mid %s %d,%d conf=%.2f", m.Type, m.X, m.Y, m.Confidence)
			}
			band.Close()
		}
		roi.Close()
	}
}

func TestPipelineDebugTest1(t *testing.T) {
	imagePath := "../../tmp/test1-1.png"
	img := gocv.IMRead(imagePath, gocv.IMReadColor)
	if img.Empty() {
		t.Skip("test image missing")
	}
	defer img.Close()
	gray := gocv.NewMat()
	defer gray.Close()
	gocv.CvtColor(img, &gray, gocv.ColorBGRToGray)

	words, err := ocr.RunTSV(imagePath)
	if err != nil {
		t.Fatalf("ocr: %v", err)
	}
	found := labels.FindBathroomLabels(words, gray.Cols(), gray.Rows())
	hl := labels.CollectLabelHighlights(words, labels.FilterBathroomLabels(found))
	refs, _ := LoadFixtureReferences("../../fixtures/reference", false)
	defer ReleaseRefs(refs)

	perRoom := DetectFixturesPerRoom(gray, FixtureDetectionHighlights(hl), refs, gray.Cols(), gray.Rows())
	for _, m := range perRoom {
		t.Logf("perRoom %s %d,%d conf=%.2f room=%s", m.Type, m.X, m.Y, m.Confidence, m.RoomID)
	}

	fixtures, _ := TemplatePipeline(gray, hl, refs, gray.Cols(), gray.Rows())
	for _, m := range fixtures {
		t.Logf("%s %d,%d conf=%.2f room=%s loc=%s", m.Type, m.X, m.Y, m.Confidence, m.RoomID, m.Location)
	}
}
