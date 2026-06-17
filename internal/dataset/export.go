package dataset

import (
	"encoding/json"
	"fmt"
	"image"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/cleor/cleor/pkg/models"
	"gocv.io/x/gocv"
)

var sampleIDSanitizer = regexp.MustCompile(`[^a-zA-Z0-9_-]+`)

const (
	KindApproved = "approved"
	KindRejected = "rejected"
)

// BoxSize configures default YOLO box dimensions per fixture type.
type BoxSize struct {
	Width  int `json:"width"`
	Height int `json:"height"`
}

// Options configures training dataset export.
type Options struct {
	RepoRoot     string
	DatasetRoot  string
	Version      string
	ProjectID    string
	BlueprintAbs string
	BoxSizes     map[string]BoxSize
}

// FixtureLabel is one fixture in training JSON/YOLO export.
type FixtureLabel struct {
	Type       string  `json:"type"`
	X          int     `json:"x,omitempty"`
	Y          int     `json:"y,omitempty"`
	XFull      int     `json:"x_full"`
	YFull      int     `json:"y_full"`
	Confidence float64 `json:"confidence,omitempty"`
	Source     string  `json:"source"`
}

// ManifestEntry links exported artifacts for one room sample.
type ManifestEntry struct {
	ID              string         `json:"id"`
	ProjectID       string         `json:"project_id"`
	RoomID          string         `json:"room_id"`
	Kind            string         `json:"kind"`
	Image           string         `json:"image"`
	LabelsOriginal  string         `json:"labels_original"`
	LabelsApproved  string         `json:"labels_approved,omitempty"`
	LabelsRejected  string         `json:"labels_rejected,omitempty"`
	LabelsYOLO      string         `json:"labels_yolo,omitempty"`
	FixtureCounts   map[string]int `json:"fixture_counts,omitempty"`
	ExportedAt      string         `json:"exported_at"`
}

// VersionManifest is the dataset index for one version.
type VersionManifest struct {
	DatasetVersion    string            `json:"dataset_version"`
	CreatedAt         string            `json:"created_at"`
	UpdatedAt         string            `json:"updated_at"`
	ProjectCount      int               `json:"project_count"`
	RoomCount         int               `json:"room_count"`
	ApprovedRoomCount int               `json:"approved_room_count"`
	RejectedRoomCount int               `json:"rejected_room_count"`
	FixtureCounts     map[string]int    `json:"fixture_counts"`
	Samples           []ManifestEntry   `json:"samples"`
}

// ExportResult summarizes an export run.
type ExportResult struct {
	Version       string         `json:"version"`
	Approved      int            `json:"approved"`
	Rejected      int            `json:"rejected"`
	Skipped       int            `json:"skipped"`
	SampleIDs     []string       `json:"sample_ids"`
	TrainingStats *TrainingStats `json:"training_stats,omitempty"`
}

// DefaultBoxSizes returns marker-centered default YOLO boxes.
func DefaultBoxSizes() map[string]BoxSize {
	return map[string]BoxSize{
		models.FixtureToilet: {Width: 32, Height: 32},
		models.FixtureSink:   {Width: 28, Height: 28},
		models.FixtureUrinal: {Width: 24, Height: 32},
	}
}

// ExportProject writes training samples for approved/rejected rooms in a review project.
func ExportProject(review models.ReviewProject, opts Options) (ExportResult, error) {
	if opts.RepoRoot == "" {
		opts.RepoRoot = "."
	}
	version := opts.Version
	if version == "" {
		var err error
		version, err = ActiveVersion(opts.RepoRoot)
		if err != nil {
			return ExportResult{}, err
		}
	}
	if opts.DatasetRoot == "" {
		opts.DatasetRoot = ResolveDatasetRoot(opts.RepoRoot, version)
	}
	if opts.ProjectID == "" {
		opts.ProjectID = sanitizeID(review.Meta.Name)
	}
	if opts.BoxSizes == nil {
		opts.BoxSizes = DefaultBoxSizes()
	}

	if err := EnsureVersionDirs(opts.DatasetRoot); err != nil {
		return ExportResult{}, err
	}
	if err := SetActiveVersion(opts.RepoRoot, version); err != nil {
		return ExportResult{}, err
	}

	img := gocv.IMRead(opts.BlueprintAbs, gocv.IMReadColor)
	if img.Empty() {
		return ExportResult{}, fmt.Errorf("could not read blueprint: %s", opts.BlueprintAbs)
	}
	defer img.Close()

	var result ExportResult
	result.Version = version
	now := time.Now().UTC().Format(time.RFC3339)
	corrections := ProjectCorrections{ProjectID: opts.ProjectID, ExportedAt: now}

	for _, room := range review.Rooms {
		kind, ok := exportKind(room)
		if !ok {
			result.Skipped++
			continue
		}

		sampleID := sampleIDFor(opts.ProjectID, room.RoomID)
		cropX1, cropY1, cropX2, cropY2, cropBBox := cropRect(room, img.Cols(), img.Rows())
		if cropX2 <= cropX1 || cropY2 <= cropY1 {
			result.Skipped++
			continue
		}

		roi := img.Region(image.Rect(cropX1, cropY1, cropX2, cropY2))
		imageRel := filepath.ToSlash(filepath.Join("images", "rooms", sampleID+".png"))
		imageAbs := filepath.Join(opts.DatasetRoot, imageRel)
		if !gocv.IMWrite(imageAbs, roi) {
			roi.Close()
			result.Skipped++
			continue
		}
		roi.Close()

		original := buildOriginalAnnotation(review, room, opts.ProjectID, now)
		originalRel := filepath.ToSlash(filepath.Join("json", sampleID+"_original.json"))
		if err := writeJSON(filepath.Join(opts.DatasetRoot, originalRel), original); err != nil {
			return result, err
		}

		entry := ManifestEntry{
			ID:             sampleID,
			ProjectID:      opts.ProjectID,
			RoomID:         room.RoomID,
			Kind:           kind,
			Image:          imageRel,
			LabelsOriginal: originalRel,
			ExportedAt:     now,
		}

		if kind == KindApproved {
			approved := buildApprovedAnnotation(review, room, opts.ProjectID, cropBBox, cropX1, cropY1, now)
			approvedRel := filepath.ToSlash(filepath.Join("json", sampleID+"_approved.json"))
			if err := writeJSON(filepath.Join(opts.DatasetRoot, approvedRel), approved); err != nil {
				return result, err
			}
			entry.LabelsApproved = approvedRel

			yoloRel := filepath.ToSlash(filepath.Join("labels", "yolo", sampleID+".txt"))
			if err := writeYOLO(filepath.Join(opts.DatasetRoot, yoloRel), approved.Markers, cropBBox[2], cropBBox[3], opts.BoxSizes); err != nil {
				return result, err
			}
			entry.LabelsYOLO = yoloRel
			entry.FixtureCounts = map[string]int{
				models.FixtureToilet: room.FinalCounts.Toilet,
				models.FixtureSink:   room.FinalCounts.Sink,
				models.FixtureUrinal: room.FinalCounts.Urinal,
			}
			corrections.Rooms = append(corrections.Rooms, buildRoomCorrections(review, room))
			result.Approved++
		} else {
			rejected := buildRejectedAnnotation(review, room, opts.ProjectID, cropBBox, now)
			rejectedRel := filepath.ToSlash(filepath.Join("json", sampleID+"_rejected.json"))
			if err := writeJSON(filepath.Join(opts.DatasetRoot, rejectedRel), rejected); err != nil {
				return result, err
			}
			entry.LabelsRejected = rejectedRel
			result.Rejected++
		}

		if err := upsertManifestSample(opts.DatasetRoot, version, entry); err != nil {
			return result, err
		}
		result.SampleIDs = append(result.SampleIDs, sampleID)
	}

	corrPath := filepath.Join(opts.DatasetRoot, "corrections", opts.ProjectID+"_corrections.json")
	if len(corrections.Rooms) > 0 {
		if err := writeJSON(corrPath, corrections); err != nil {
			return result, err
		}
	}
	return result, nil
}

func exportKind(room models.ReviewRoom) (string, bool) {
	if room.Approval.Rejected {
		return KindRejected, true
	}
	if room.Approval.Approved {
		return KindApproved, true
	}
	return "", false
}

func cropRect(room models.ReviewRoom, imgW, imgH int) (x1, y1, x2, y2 int, bbox [4]int) {
	pad := 40
	x, y, w, h := room.BBox[0], room.BBox[1], room.BBox[2], room.BBox[3]
	x1 = max(0, x-pad)
	y1 = max(0, y-pad)
	x2 = min(imgW, x+w+pad)
	y2 = min(imgH, y+h+pad)
	return x1, y1, x2, y2, [4]int{x1, y1, x2 - x1, y2 - y1}
}

func fixtureLabels(room models.ReviewRoom, cropX1, cropY1 int, source string) []FixtureLabel {
	out := make([]FixtureLabel, 0, len(room.Markers))
	for _, m := range room.Markers {
		out = append(out, FixtureLabel{
			Type:       m.Type,
			X:          m.X - cropX1,
			Y:          m.Y - cropY1,
			XFull:      m.X,
			YFull:      m.Y,
			Confidence: m.Confidence,
			Source:     source,
		})
	}
	return out
}

func sampleIDFor(projectID, roomID string) string {
	return sanitizeID(projectID) + "_" + sanitizeID(roomID)
}

func sanitizeID(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return "unknown"
	}
	return sampleIDSanitizer.ReplaceAllString(s, "_")
}

func upsertManifestSample(versionRoot, version string, entry ManifestEntry) error {
	manifestPath := filepath.Join(versionRoot, "manifests", "dataset_manifest.json")
	var manifest VersionManifest
	if data, err := os.ReadFile(manifestPath); err == nil {
		_ = json.Unmarshal(data, &manifest)
	}
	if manifest.DatasetVersion == "" {
		manifest.DatasetVersion = version
		manifest.CreatedAt = entry.ExportedAt
	}
	if manifest.FixtureCounts == nil {
		manifest.FixtureCounts = map[string]int{
			models.FixtureToilet: 0,
			models.FixtureSink:   0,
			models.FixtureUrinal: 0,
		}
	}

	replaced := false
	for i := range manifest.Samples {
		if manifest.Samples[i].ID == entry.ID {
			manifest.Samples[i] = entry
			replaced = true
			break
		}
	}
	if !replaced {
		manifest.Samples = append(manifest.Samples, entry)
	}

	recomputeManifestStats(&manifest)
	manifest.UpdatedAt = entry.ExportedAt
	return writeJSON(manifestPath, manifest)
}

func recomputeManifestStats(m *VersionManifest) {
	projects := map[string]bool{}
	approved := 0
	rejected := 0
	fixtures := map[string]int{
		models.FixtureToilet: 0,
		models.FixtureSink:   0,
		models.FixtureUrinal: 0,
	}
	for _, s := range m.Samples {
		projects[s.ProjectID] = true
		switch s.Kind {
		case KindApproved:
			approved++
			for k, v := range s.FixtureCounts {
				fixtures[k] += v
			}
		case KindRejected:
			rejected++
		}
	}
	m.ProjectCount = len(projects)
	m.RoomCount = len(m.Samples)
	m.ApprovedRoomCount = approved
	m.RejectedRoomCount = rejected
	m.FixtureCounts = fixtures
}

// LoadVersionManifest reads a version manifest if present.
func LoadVersionManifest(versionRoot string) (VersionManifest, error) {
	path := filepath.Join(versionRoot, "manifests", "dataset_manifest.json")
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return VersionManifest{}, nil
		}
		return VersionManifest{}, err
	}
	var manifest VersionManifest
	if err := json.Unmarshal(data, &manifest); err != nil {
		return VersionManifest{}, err
	}
	return manifest, nil
}

func writeJSON(path string, v any) error {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o644)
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
