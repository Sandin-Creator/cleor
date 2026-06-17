package dataset

import (
	"time"

	"github.com/cleor/cleor/pkg/models"
)

// OriginalRoomAnnotation is the AI draft before human review.
type OriginalRoomAnnotation struct {
	ProjectID       string                  `json:"project_id"`
	SourceBlueprint string                  `json:"source_blueprint"`
	RoomID          string                  `json:"room_id"`
	RoomLabel       string                  `json:"room_label"`
	RoomType        string                  `json:"room_type"`
	DetectionSource string                  `json:"detection_source"`
	ReviewStatus    string                  `json:"review_status"`
	BBoxFull        [4]int                  `json:"bbox_full"`
	PolygonFull     [][2]int                `json:"polygon_full,omitempty"`
	Markers         []FixtureLabel          `json:"markers"`
	Counts          models.ReviewRoomCounts `json:"counts"`
	Confidence      models.ReviewConfidence `json:"confidence"`
	ExportedAt      string                  `json:"exported_at"`
}

// ApprovedRoomAnnotation is the human-approved ground truth.
type ApprovedRoomAnnotation struct {
	ProjectID       string                  `json:"project_id"`
	SourceBlueprint string                  `json:"source_blueprint"`
	RoomID          string                  `json:"room_id"`
	RoomLabel       string                  `json:"room_label"`
	RoomType        string                  `json:"room_type"`
	BBoxFull        [4]int                  `json:"bbox_full"`
	CropBBox        [4]int                  `json:"crop_bbox"`
	PolygonFull     [][2]int                `json:"polygon_full,omitempty"`
	Markers         []FixtureLabel          `json:"markers"`
	FinalCounts     models.ReviewRoomCounts `json:"final_counts"`
	ApprovedBy      string                  `json:"approved_by"`
	ApprovedAt      string                  `json:"approved_at"`
	Notes           string                  `json:"notes,omitempty"`
	ExportedAt      string                  `json:"exported_at"`
}

// RejectedRoomAnnotation is a negative sample (false bathroom).
type RejectedRoomAnnotation struct {
	ProjectID       string `json:"project_id"`
	SourceBlueprint string `json:"source_blueprint"`
	RoomID          string `json:"room_id"`
	RoomLabel       string `json:"room_label"`
	RoomType        string `json:"room_type"`
	BBoxFull        [4]int `json:"bbox_full"`
	CropBBox        [4]int `json:"crop_bbox"`
	Reason          string `json:"reason"`
	RejectedBy      string `json:"rejected_by,omitempty"`
	RejectedAt      string `json:"rejected_at,omitempty"`
	ExportedAt      string `json:"exported_at"`
}

func buildOriginalAnnotation(review models.ReviewProject, room models.ReviewRoom, projectID string, now string) OriginalRoomAnnotation {
	aiBBox := aiBBoxForRoom(review.AISnapshot, room.RoomID)
	if aiBBox[2] <= 0 {
		aiBBox = room.BBox
	}
	aiMarkers := aiMarkersForRoom(review.AISnapshot, room.RoomID)
	markers := make([]FixtureLabel, 0, len(aiMarkers))
	for _, m := range aiMarkers {
		markers = append(markers, FixtureLabel{
			Type:       m.Type,
			XFull:      m.X,
			YFull:      m.Y,
			Confidence: m.Confidence,
			Source:     "ai",
		})
	}
	return OriginalRoomAnnotation{
		ProjectID:       projectID,
		SourceBlueprint: review.Meta.Blueprint,
		RoomID:          room.RoomID,
		RoomLabel:       room.Label,
		RoomType:        room.RoomType,
		DetectionSource: room.DetectionSource,
		ReviewStatus:    room.ReviewStatus,
		BBoxFull:        aiBBox,
		Markers:         markers,
		Counts:          room.AICounts,
		Confidence:      room.Confidence,
		ExportedAt:      now,
	}
}

func buildApprovedAnnotation(review models.ReviewProject, room models.ReviewRoom, projectID string, cropBBox [4]int, cropX1, cropY1 int, now string) ApprovedRoomAnnotation {
	approvedAt := ""
	if room.Approval.ApprovedAt != nil {
		approvedAt = room.Approval.ApprovedAt.Format(time.RFC3339)
	}
	return ApprovedRoomAnnotation{
		ProjectID:       projectID,
		SourceBlueprint: review.Meta.Blueprint,
		RoomID:          room.RoomID,
		RoomLabel:       room.Label,
		RoomType:        room.RoomType,
		BBoxFull:        room.BBox,
		CropBBox:        cropBBox,
		PolygonFull:     room.Polygon,
		Markers:         fixtureLabels(room, cropX1, cropY1, "human_approved"),
		FinalCounts:     room.FinalCounts,
		ApprovedBy:      room.Approval.ApprovedBy,
		ApprovedAt:      approvedAt,
		Notes:           room.Approval.Notes,
		ExportedAt:      now,
	}
}

func buildRejectedAnnotation(review models.ReviewProject, room models.ReviewRoom, projectID string, cropBBox [4]int, now string) RejectedRoomAnnotation {
	reason := room.Approval.RejectReason
	if reason == "" {
		reason = "false_bathroom"
	}
	rejectedBy := ""
	rejectedAt := ""
	for i := len(room.History) - 1; i >= 0; i-- {
		if room.History[i].Action == "rejected" {
			rejectedBy = room.History[i].User
			rejectedAt = room.History[i].At
			break
		}
	}
	return RejectedRoomAnnotation{
		ProjectID:       projectID,
		SourceBlueprint: review.Meta.Blueprint,
		RoomID:          room.RoomID,
		RoomLabel:       room.Label,
		RoomType:        room.RoomType,
		BBoxFull:        room.BBox,
		CropBBox:        cropBBox,
		Reason:          reason,
		RejectedBy:      rejectedBy,
		RejectedAt:      rejectedAt,
		ExportedAt:      now,
	}
}
