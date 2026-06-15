package models

import "time"

// Processing states for project pipeline UI.
const (
	ProcUploading             = "uploading"
	ProcConvertingPDF         = "converting_pdf"
	ProcRunningOCR            = "running_ocr"
	ProcFindingLabels         = "finding_labels"
	ProcDetectingFixtures     = "detecting_fixtures"
	ProcGeneratingAnnotations = "generating_annotations"
	ProcPreparingReview       = "preparing_review"
	ProcComplete              = "complete"
	ProcFailed                = "failed"

	// Legacy aliases (older project.json files).
	ProcProcessingBlueprint = "processing_blueprint"
	ProcDetectingBathrooms  = "detecting_bathrooms"
	ProcGeneratingReview    = "generating_review"
)

// ProcessingStatus tracks background Cleor run for the UI.
type ProcessingStatus struct {
	State       string `json:"state"`
	Step        string `json:"step"`
	Error       string `json:"error,omitempty"`
	Percent     int    `json:"percent"`
	FailedState string `json:"failed_state,omitempty"`
}

// ProjectRecord is persisted as projects/<id>/project.json.
type ProjectRecord struct {
	ProjectID       string           `json:"project_id"`
	ProjectName     string           `json:"project_name"`
	CreatedAt       time.Time        `json:"created_at"`
	UpdatedAt       time.Time        `json:"updated_at"`
	OriginalFile    string           `json:"original_file"`
	BlueprintImage  string           `json:"blueprint_image"`
	AnnotatedImage  string           `json:"annotated_image"`
	AnnotationsJSON string           `json:"annotations_json"`
	ReviewJSON      string           `json:"review_json"`
	Status          string           `json:"status"`
	ApprovedCount   int              `json:"approved_count"`
	TotalBathrooms  int              `json:"total_bathrooms"`
	Processing      ProcessingStatus `json:"processing"`
}

// ProjectSummary is the list view row.
type ProjectSummary struct {
	ProjectID      string           `json:"project_id"`
	ProjectName    string           `json:"project_name"`
	CreatedAt      time.Time        `json:"created_at"`
	UpdatedAt      time.Time        `json:"updated_at"`
	TotalBathrooms int              `json:"total_bathrooms"`
	ApprovedCount  int              `json:"approved_count"`
	Status         string           `json:"status"`
	Processing     ProcessingStatus `json:"processing"`
}

// NormalizeProcState maps legacy state ids to the current pipeline.
func NormalizeProcState(state string) string {
	switch state {
	case ProcProcessingBlueprint:
		return ProcConvertingPDF
	case ProcDetectingBathrooms:
		return ProcFindingLabels
	case ProcGeneratingReview:
		return ProcPreparingReview
	default:
		return state
	}
}

// StepPercent returns UI progress for a pipeline state.
func StepPercent(state string) int {
	switch NormalizeProcState(state) {
	case ProcUploading:
		return 10
	case ProcConvertingPDF:
		return 25
	case ProcRunningOCR:
		return 40
	case ProcFindingLabels:
		return 55
	case ProcDetectingFixtures:
		return 70
	case ProcGeneratingAnnotations:
		return 85
	case ProcPreparingReview:
		return 95
	case ProcComplete:
		return 100
	case ProcFailed:
		return 0
	default:
		return 5
	}
}

// StepLabel returns human-readable processing step text.
func StepLabel(state string) string {
	switch NormalizeProcState(state) {
	case ProcUploading:
		return "Uploading blueprint"
	case ProcConvertingPDF:
		return "Converting PDF to image"
	case ProcRunningOCR:
		return "Running OCR"
	case ProcFindingLabels:
		return "Finding bathroom labels"
	case ProcDetectingFixtures:
		return "Detecting fixtures"
	case ProcGeneratingAnnotations:
		return "Generating annotations"
	case ProcPreparingReview:
		return "Preparing review project"
	case ProcComplete:
		return "Complete"
	case ProcFailed:
		return "Failed"
	default:
		return state
	}
}
