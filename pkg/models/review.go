package models

import "time"

// Review traffic-light status (confidence / detection quality).
const (
	ReviewGreen  = "green"
	ReviewYellow = "yellow"
	ReviewRed    = "red"
)

// Project review lifecycle.
const (
	ProjectReviewRequired = "review_required"
	ProjectApproved       = "approved"
)

// ReviewMarker is an editable fixture on the blueprint (user counts derive from these).
type ReviewMarker struct {
	ID         string  `json:"id"`
	Type       string  `json:"type"`
	X          int     `json:"x"`
	Y          int     `json:"y"`
	Confidence float64 `json:"confidence,omitempty"`
	Source     string  `json:"source"` // ai | user
	RoomID     string  `json:"room_id"`
}

// ReviewConfidence holds split confidence scores for a room.
type ReviewConfidence struct {
	Room      float64 `json:"room"`
	Boundary  float64 `json:"boundary"`
	Fixtures  float64 `json:"fixtures"`
	OCR       float64 `json:"ocr"`
	Overall   float64 `json:"overall"`
}

// RoomApproval records manual sign-off.
type RoomApproval struct {
	Approved     bool       `json:"approved"`
	ApprovedBy   string     `json:"approved_by,omitempty"`
	ApprovedAt   *time.Time `json:"approved_at,omitempty"`
	Notes        string     `json:"notes,omitempty"`
	Rejected     bool       `json:"rejected,omitempty"`
	RejectReason string     `json:"reject_reason,omitempty"`
}

// ReviewRoomCounts fixture totals for a room.
type ReviewRoomCounts struct {
	Toilet int `json:"toilet"`
	Sink   int `json:"sink"`
	Urinal int `json:"urinal"`
}

// SalesSuggestion is a detected upsell item not in the original request.
type SalesSuggestion struct {
	Type        string  `json:"type"`
	Count       int     `json:"count"`
	ValueEUR    float64 `json:"value_eur,omitempty"`
	InRequest   bool    `json:"in_request"`
	AddedToRequest bool `json:"added_to_request"`
}

// RoomHistoryEntry records approval and edit events for a room.
type RoomHistoryEntry struct {
	At     string `json:"at"`
	User   string `json:"user"`
	Action string `json:"action"` // approved | reopened | changed
	Detail string `json:"detail"`
}

// ReviewRoom is one bathroom in the review workflow.
type ReviewRoom struct {
	RoomID         string           `json:"room_id"`
	Label          string           `json:"label"`
	RoomType       string           `json:"room_type"`
	AreaSqM        string           `json:"area_sqm,omitempty"`
	DetectionSource string          `json:"detection_source"`
	ReviewStatus   string           `json:"review_status"` // green | yellow | red
	BBox           [4]int           `json:"bbox"`          // x, y, w, h
	Polygon        [][2]int         `json:"polygon,omitempty"`
	LabelX         int              `json:"label_x,omitempty"`
	LabelY         int              `json:"label_y,omitempty"`
	Approval       RoomApproval     `json:"approval"`
	ApprovalModified bool           `json:"approval_modified,omitempty"`
	Reopened       bool             `json:"reopened,omitempty"`
	History        []RoomHistoryEntry `json:"history,omitempty"`
	AICounts       ReviewRoomCounts `json:"ai_counts"`
	FinalCounts    ReviewRoomCounts `json:"final_counts"`
	Confidence     ReviewConfidence `json:"confidence"`
	AIExplanation  string           `json:"ai_explanation,omitempty"`
	Markers        []ReviewMarker   `json:"markers"`
	SalesSuggestions []SalesSuggestion `json:"sales_suggestions,omitempty"`
}

// ReviewProjectMeta project-level metadata.
type ReviewProjectMeta struct {
	Name           string             `json:"name"`
	UploadedAt     time.Time          `json:"uploaded_at"`
	Status         string             `json:"status"` // review_required | approved
	Blueprint      string             `json:"blueprint_path,omitempty"`
	SourceRun      string             `json:"source_annotations,omitempty"`
	TrainingExport *TrainingExportMeta `json:"training_export,omitempty"`
}

// TrainingExportMeta tracks dataset export and completion prompt state.
type TrainingExportMeta struct {
	Exported            bool       `json:"exported,omitempty"`
	ExportedAt          *time.Time `json:"exported_at,omitempty"`
	DatasetVersion      string     `json:"dataset_version,omitempty"`
	TrainingPromptShown bool       `json:"training_prompt_shown,omitempty"`
}

// ReviewProject is the user-editable review state (exports use this, not raw AI).
type ReviewProject struct {
	Meta       ReviewProjectMeta    `json:"meta"`
	AISnapshot AnnotationMetadata   `json:"ai_snapshot"`
	Rooms      []ReviewRoom         `json:"rooms"`
}

// ReviewProgress summary for the left navigation panel.
type ReviewProgress struct {
	Total     int `json:"total"`
	Approved  int `json:"approved"`
	Remaining int `json:"remaining"`
	Percent   int `json:"percent"`
}

// Progress computes approval progress from rooms.
func (p *ReviewProject) Progress() ReviewProgress {
	total := len(p.Rooms)
	approved := 0
	for _, r := range p.Rooms {
		if r.Approval.Approved {
			approved++
		}
	}
	remaining := total - approved
	pct := 0
	if total > 0 {
		pct = approved * 100 / total
	}
	return ReviewProgress{Total: total, Approved: approved, Remaining: remaining, Percent: pct}
}

// CountMarkers returns fixture counts from marker list.
func CountMarkers(markers []ReviewMarker) ReviewRoomCounts {
	var c ReviewRoomCounts
	for _, m := range markers {
		switch m.Type {
		case FixtureToilet:
			c.Toilet++
		case FixtureSink:
			c.Sink++
		case FixtureUrinal:
			c.Urinal++
		}
	}
	return c
}
