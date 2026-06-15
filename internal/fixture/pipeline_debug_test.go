package fixture

import (
	"testing"

	"github.com/cleor/cleor/internal/labels"
	"github.com/cleor/cleor/internal/ocr"
	"github.com/cleor/cleor/pkg/models"
	"gocv.io/x/gocv"
)

func TestPipelineDebugTest2(t *testing.T) {
	imagePath := "../../tmp/test2-1.png"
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
	imgW, imgH := gray.Cols(), gray.Rows()
	found := labels.FindBathroomLabels(words, imgW, imgH)
	filtered := labels.FilterBathroomLabels(found)
	hl := labels.CollectLabelHighlights(words, filtered)
	for _, h := range hl {
		t.Logf("label %s bbox=%v", h.RoomID, h.BBox)
	}

	det := FixtureDetectionHighlights(hl)
	refs, _ := LoadFixtureReferences("../../fixtures/reference", false)

	cluster := DetectFixturesTemplateInCluster(gray, det, refs, imgW, imgH)
	roi := DetectFixturesTemplateInROIs(gray, det, refs)
	opencv := DetectFixturesOpenCVNearLabels(gray, det)

	show := func(name string, markers []models.FixtureMarker) {
		var sinks int
		for _, m := range markers {
			if m.Type == models.FixtureSink {
				sinks++
				t.Logf("%s sink %d,%d conf=%.2f", name, m.X, m.Y, m.Confidence)
			}
		}
		t.Logf("%s: %d total %d sinks", name, len(markers), sinks)
	}

	show("cluster", cluster)
	show("roi", roi)
	show("opencv", opencv)

	merged := MergeFixtureDetections([][]models.FixtureMarker{cluster, roi, opencv}, imgW, imgH)
	show("merged", merged)

	refined := RefineFixtureMarkers(gray, merged, refs, det)
	show("refined", refined)

	merged2 := MergeFixtureDetections([][]models.FixtureMarker{refined}, imgW, imgH)
	audited, _ := AuditFixtureMarkers(gray, merged2, refs, det, imgW, imgH)
	show("audited", audited)

	merged3 := MergeFixtureDetections([][]models.FixtureMarker{audited}, imgW, imgH)
	final := SanitizeFixtures(merged3, det, imgW, imgH, IsLargePlan(imgW, imgH), SanitizeOptions{})
	show("final", final)

	sinks := 0
	for _, m := range final {
		if m.Type == models.FixtureSink {
			sinks++
		}
	}
	if sinks != 5 {
		t.Fatalf("expected 5 sinks, got %d", sinks)
	}
}
