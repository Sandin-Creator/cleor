package fixture

import (
	"github.com/cleor/cleor/pkg/models"
	"gocv.io/x/gocv"
)

// FixtureRef holds a loaded reference symbol template.
type FixtureRef struct {
	Type  string
	Path  string
	Image gocv.Mat // grayscale; caller closes via ReleaseRefs
}

// ReleaseRefs closes all reference image mats.
func ReleaseRefs(refs []FixtureRef) {
	for i := range refs {
		refs[i].Image.Close()
	}
}

// Default thresholds for per-reference template filenames.
var RefMatchThresholds = map[string]float64{
	"sink1.png":   0.62,
	"sink2.png":   0.54,
	"sink3.png":   0.54,
	"sink4.png":   0.54,
	"sink5.png":   0.54,
	"toilet1.png": 0.40,
	"toilet2.png": 0.42,
	"urinal1.png": 0.64,
	"urinal2.png": 0.64,
}

// MinVerifyScore is the minimum template score to keep a marker during refine.
var MinVerifyScore = map[string]float64{
	models.FixtureToilet: 0.40,
	models.FixtureSink:   0.52,
	models.FixtureUrinal: 0.62,
}

// AuditMinScore is the minimum score during final symbol audit.
var AuditMinScore = map[string]float64{
	models.FixtureToilet: 0.44,
	models.FixtureSink:   0.42,
	models.FixtureUrinal: 0.60,
}

// ASeriesRoomCaps limits fixtures per small A### WC stalls.
var ASeriesRoomCaps = map[string]int{
	models.FixtureToilet: 1,
	models.FixtureSink:   1,
	models.FixtureUrinal: 0,
}

// LetterRoomCaps limits fixtures per WC/N and WC/M letter rooms.
var LetterRoomCaps = map[string]map[string]int{
	"N": {models.FixtureToilet: 2, models.FixtureSink: 1, models.FixtureUrinal: 0},
	"M": {models.FixtureToilet: 1, models.FixtureSink: 1, models.FixtureUrinal: 2},
}

// Default match thresholds when matching references inside ROIs.
var defaultROIMatchThresholds = map[string]float64{
	models.FixtureToilet: 0.44,
	models.FixtureSink:   0.56,
	models.FixtureUrinal: 0.64,
}

// Default min separation for ROI template matching.
var defaultROIMinSep = map[string]float64{
	models.FixtureToilet: 32,
	models.FixtureSink:   20,
	models.FixtureUrinal: 26,
}

// Default ROI match scales.
var defaultROIScales = []float64{0.55, 0.7, 0.85, 1.0, 1.15, 1.3, 1.5}

const (
	defaultReferenceDir = "fixtures/reference"
	planRefPixels       = 700_000
	MarkerFillAlpha     = 0.55
)

// ColorBGR is a BGR triple for OpenCV drawing.
type ColorBGR struct{ B, G, R uint8 }

// Drawing colors (BGR).
var (
	LabelColor  = ColorBGR{60, 220, 60}
	LabelBorder = ColorBGR{40, 180, 40}
	ToiletColor = ColorBGR{60, 60, 255}
	SinkColor   = ColorBGR{255, 140, 40}
	UrinalColor = ColorBGR{200, 220, 60}
)

// ColorFor returns the marker color for drawing.
func ColorFor(m models.FixtureMarker) ColorBGR {
	inside := map[string]ColorBGR{
		models.FixtureToilet: ToiletColor,
		models.FixtureSink:   SinkColor,
		models.FixtureUrinal: UrinalColor,
	}
	outside := map[string]ColorBGR{
		models.FixtureToilet: {255, 140, 0},
		models.FixtureSink:   {200, 80, 255},
		models.FixtureUrinal: {255, 255, 0},
	}
	if m.Location == "inside_bathroom" {
		if c, ok := inside[m.Type]; ok {
			return c
		}
		return ToiletColor
	}
	if c, ok := outside[m.Type]; ok {
		return c
	}
	return outside[models.FixtureToilet]
}
