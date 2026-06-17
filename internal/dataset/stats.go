package dataset

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/cleor/cleor/pkg/models"
)

const trainingTargetRooms = 500

// RoomTypeCount is a ranked room type statistic.
type RoomTypeCount struct {
	RoomType string `json:"room_type"`
	Count    int    `json:"count"`
}

// TrainingReadiness describes dataset maturity for model training.
type TrainingReadiness struct {
	Level           string `json:"level"`
	Label           string `json:"label"`
	Ready           bool   `json:"ready"`
	TargetRooms     int    `json:"target_rooms"`
	CurrentRooms    int    `json:"current_rooms"`
	ProgressPercent int    `json:"progress_percent"`
}

// TrainingStats is the training data overview for the dashboard.
type TrainingStats struct {
	DatasetVersion            string            `json:"dataset_version"`
	AvailableVersions         []string          `json:"available_versions"`
	ApprovedRooms             int               `json:"approved_rooms"`
	RejectedRooms             int               `json:"rejected_rooms"`
	ExportedApprovedRooms     int               `json:"exported_approved_rooms"`
	ExportedRejectedRooms     int               `json:"exported_rejected_rooms"`
	FixtureCounts             map[string]int    `json:"fixture_counts"`
	BlueprintCount            int               `json:"blueprint_count"`
	RoomsReviewedToday        int               `json:"rooms_reviewed_today"`
	RoomsReviewedThisWeek     int               `json:"rooms_reviewed_this_week"`
	AvgCorrectionsPerRoom     float64           `json:"avg_corrections_per_room"`
	TopRoomTypes              []RoomTypeCount   `json:"top_room_types"`
	DetectionAccuracyEstimate float64           `json:"detection_accuracy_estimate"`
	Readiness                 TrainingReadiness `json:"readiness"`
	UpdatedAt                 string            `json:"updated_at"`
}

// ComputeTrainingStats aggregates review + exported dataset metrics.
func ComputeTrainingStats(repoRoot, projectsRoot string) (TrainingStats, error) {
	stats := TrainingStats{
		FixtureCounts: map[string]int{
			models.FixtureToilet: 0,
			models.FixtureSink:   0,
			models.FixtureUrinal: 0,
		},
		UpdatedAt: time.Now().UTC().Format(time.RFC3339),
	}

	version, err := ActiveVersion(repoRoot)
	if err != nil {
		return stats, err
	}
	stats.DatasetVersion = version
	stats.AvailableVersions, _ = ListVersions(repoRoot)

	versionRoot := ResolveDatasetRoot(repoRoot, version)
	manifest, _ := LoadVersionManifest(versionRoot)
	stats.ExportedApprovedRooms = manifest.ApprovedRoomCount
	stats.ExportedRejectedRooms = manifest.RejectedRoomCount

	now := time.Now().UTC()
	dayStart := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	weekStart := dayStart.AddDate(0, 0, -((int(now.Weekday())+6)%7))

	roomTypes := map[string]int{}
	var correctionTotal float64
	var correctionRooms int
	var approvedWithoutEdits int

	entries, err := os.ReadDir(projectsRoot)
	if err != nil {
		if os.IsNotExist(err) {
			stats.Readiness = computeReadiness(0)
			return stats, nil
		}
		return stats, err
	}

	for _, e := range entries {
		if !e.IsDir() || !strings.HasPrefix(e.Name(), "project_") {
			continue
		}
		reviewPath := filepath.Join(projectsRoot, e.Name(), "output", "review.json")
		data, err := os.ReadFile(reviewPath)
		if err != nil {
			continue
		}
		var review models.ReviewProject
		if err := json.Unmarshal(data, &review); err != nil {
			continue
		}

		stats.BlueprintCount++
		for _, room := range review.Rooms {
			if room.Approval.Approved {
				stats.ApprovedRooms++
				stats.FixtureCounts[models.FixtureToilet] += room.FinalCounts.Toilet
				stats.FixtureCounts[models.FixtureSink] += room.FinalCounts.Sink
				stats.FixtureCounts[models.FixtureUrinal] += room.FinalCounts.Urinal
				rt := strings.TrimSpace(room.RoomType)
				if rt == "" {
					rt = "unknown"
				}
				roomTypes[rt]++

				corr := buildRoomCorrections(review, room)
				n := correctionCount(corr)
				if n > 0 {
					correctionTotal += float64(n)
					correctionRooms++
				} else if !room.ApprovalModified {
					approvedWithoutEdits++
				}
			}
			if room.Approval.Rejected {
				stats.RejectedRooms++
			}

			for _, h := range room.History {
				if h.Action != "approved" && h.Action != "rejected" && h.Action != "approved_again" {
					continue
				}
				at, ok := parseHistoryTime(h.At)
				if !ok {
					continue
				}
				if !at.Before(dayStart) && at.Before(dayStart.Add(24*time.Hour)) {
					stats.RoomsReviewedToday++
				}
				if !at.Before(weekStart) {
					stats.RoomsReviewedThisWeek++
				}
			}
		}
	}

	if stats.ApprovedRooms > 0 {
		stats.DetectionAccuracyEstimate = float64(approvedWithoutEdits) * 100 / float64(stats.ApprovedRooms)
	}
	if correctionRooms > 0 {
		stats.AvgCorrectionsPerRoom = correctionTotal / float64(correctionRooms)
	}

	stats.TopRoomTypes = topRoomTypes(roomTypes, 5)
	stats.Readiness = computeReadiness(stats.ApprovedRooms)
	return stats, nil
}

func computeReadiness(approvedRooms int) TrainingReadiness {
	pct := 0
	if trainingTargetRooms > 0 {
		pct = approvedRooms * 100 / trainingTargetRooms
		if pct > 100 {
			pct = 100
		}
	}
	r := TrainingReadiness{
		TargetRooms:     trainingTargetRooms,
		CurrentRooms:    approvedRooms,
		ProgressPercent: pct,
	}
	switch {
	case approvedRooms >= 500:
		r.Level = "production"
		r.Label = "Production training dataset"
		r.Ready = true
	case approvedRooms >= 300:
		r.Level = "good"
		r.Label = "Good training dataset"
		r.Ready = false
	case approvedRooms >= 100:
		r.Level = "early_prototype"
		r.Label = "Early prototype training possible"
		r.Ready = false
	default:
		r.Level = "too_early"
		r.Label = "Too early"
		r.Ready = false
	}
	return r
}

func correctionCount(c RoomCorrections) int {
	n := 0
	if c.BBoxChanged != nil {
		n++
	}
	n += len(c.MarkersAdded)
	n += len(c.MarkersRemoved)
	n += len(c.MarkersMoved)
	n += len(c.TypeChanges)
	return n
}

func topRoomTypes(counts map[string]int, limit int) []RoomTypeCount {
	out := make([]RoomTypeCount, 0, len(counts))
	for rt, n := range counts {
		out = append(out, RoomTypeCount{RoomType: rt, Count: n})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Count == out[j].Count {
			return out[i].RoomType < out[j].RoomType
		}
		return out[i].Count > out[j].Count
	})
	if len(out) > limit {
		out = out[:limit]
	}
	return out
}

func parseHistoryTime(s string) (time.Time, bool) {
	s = strings.TrimSpace(s)
	if s == "" {
		return time.Time{}, false
	}
	layouts := []string{
		time.RFC3339,
		time.RFC3339Nano,
		"2006-01-02T15:04:05.000Z",
		"2006-01-02T15:04:05Z",
	}
	for _, layout := range layouts {
		if t, err := time.Parse(layout, s); err == nil {
			return t.UTC(), true
		}
	}
	return time.Time{}, false
}
