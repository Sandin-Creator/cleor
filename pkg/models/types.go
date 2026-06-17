package models

// Fixture types supported by the annotator.
const (
	FixtureToilet = "toilet"
	FixtureSink   = "sink"
	FixtureUrinal = "urinal"
)

// FixtureTypes is the canonical fixture type ordering.
var FixtureTypes = []string{FixtureToilet, FixtureSink, FixtureUrinal}

// OcrWord is one Tesseract text detection.
type OcrWord struct {
	Text   string  `json:"text"`
	Conf   float64 `json:"conf"`
	Left   int     `json:"left"`
	Top    int     `json:"top"`
	Width  int     `json:"width"`
	Height int     `json:"height"`
}

func (w OcrWord) CX() int { return w.Left + w.Width/2 }
func (w OcrWord) CY() int { return w.Top + w.Height/2 }

// BathroomLabel is a paired or standalone bathroom room label from OCR.
type BathroomLabel struct {
	LabelText  string  `json:"label_text"`
	RoomCode   string  `json:"room_code"`
	CX         int     `json:"cx"`
	CY         int     `json:"cy"`
	Confidence float64 `json:"confidence"`
	Source     string  `json:"source"` // paired, label_only, area_validated
}

// LabelHighlight is a bathroom label region for drawing and fixture zones.
type LabelHighlight struct {
	RoomID     string    `json:"room_id"`
	Label      string    `json:"label"`
	RoomType   string    `json:"room_type"`
	Confidence float64   `json:"confidence"`
	BBox       [4]int    `json:"bbox"` // x, y, w, h
	Polygon    [][2]int  `json:"polygon,omitempty"`
	Source     string    `json:"source"`
}

// FixtureMarker is a detected toilet/sink/urinal on the plan.
type FixtureMarker struct {
	Type       string  `json:"type"`
	X          int     `json:"x"`
	Y          int     `json:"y"`
	Confidence float64 `json:"confidence"`
	Location   string  `json:"location"` // inside_bathroom | outside_bathroom
	RoomID     string  `json:"room_id,omitempty"`
	AreaID     string  `json:"area_id,omitempty"`
	AreaName   string  `json:"area_name,omitempty"`
	AreaKind   string  `json:"area_kind,omitempty"` // bathroom | room | other
}

// PlanArea is a labeled zone on the blueprint (from OCR room name + area m²).
type PlanArea struct {
	ID         string   `json:"id"`
	Name       string   `json:"name"`
	Kind       string   `json:"kind"` // bathroom | room
	BBox       [4]int   `json:"bbox"`
	AreaSqM    string   `json:"area_sqm,omitempty"`
	Confidence float64  `json:"confidence"`
}

// FixtureReference is a template symbol image loaded from fixtures/reference/.
type FixtureReference struct {
	Type     string
	Path     string
	GrayData []byte // raw grayscale mat bytes for gocv restore, or use Mat in fixture pkg
	Width    int
	Height   int
}

// AuditNote records symbol audit or vision refine actions.
type AuditNote map[string]any

// AnnotationMetadata is the annotations.json export format.
type AnnotationMetadata struct {
	SourceImage            string                    `json:"source_image"`
	ReferenceImages        []string                  `json:"reference_images"`
	BathroomLabels         []LabelHighlight          `json:"bathroom_labels"`
	Fixtures               []FixtureMarker           `json:"fixtures"`
	Totals                 map[string]int            `json:"totals"`
	TotalsInsideBathrooms  map[string]int            `json:"totals_inside_bathrooms"`
	TotalsOutsideBathrooms map[string]int            `json:"totals_outside_bathrooms"`
	ByRoom                 map[string]map[string]int `json:"by_room"`
	ByArea                 map[string]map[string]int `json:"by_area"`
	Areas                  []PlanArea                `json:"areas"`
	FixtureNotes           string                    `json:"fixture_notes,omitempty"`
	FixtureAudit           []AuditNote               `json:"fixture_audit,omitempty"`
	VisionRefine           []AuditNote               `json:"vision_refine,omitempty"`
	FixtureSource          string                    `json:"fixture_source"`
	VisionProvider         *string                   `json:"vision_provider"`
	VisionModel            *string                   `json:"vision_model"`
}

// RoomSegment is one flood-fill bathroom room (segment pipeline).
type RoomSegment struct {
	RoomID             string       `json:"room_id"`
	RoomType           string       `json:"room_type"`
	Confidence         float64      `json:"confidence"`
	ReviewStatus       string       `json:"review_status"`
	BBox               [4]int       `json:"bbox"`
	Polygon            [][2]int     `json:"polygon"`
	CropPath           string       `json:"crop_path"`
	MaskPath           string       `json:"mask_path"`
	BoundaryUncertain  bool         `json:"boundary_uncertain"`
	Fixtures           []FixtureCount `json:"fixtures,omitempty"`
	Notes              string       `json:"notes,omitempty"`
	NeedsReview        bool         `json:"needs_review,omitempty"`
}

// FixtureCount is a per-type count from vision (count pipeline).
type FixtureCount struct {
	Type       string  `json:"type"`
	Count      int     `json:"count"`
	Confidence float64 `json:"confidence"`
}

// AnnotateOptions configures the annotation pipeline.
type AnnotateOptions struct {
	OutputDir           string
	ModelName           string
	APIKey              string
	SkipFixtures        bool
	ReferenceDir        string
	GeminiOnly          bool
	GroundTruthPath     string
	GeminiTwoPass       bool
	GeminiBlueprintOnly bool
	VisionProvider      string
	VisionRefine        bool
	OllamaHost          string
	CacheDir            string
}
