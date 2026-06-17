package dataset

import (
	"time"

	"github.com/cleor/cleor/pkg/models"
)

// ProjectExportInfo reports whether a project has samples in the active dataset version.
func ProjectExportInfo(repoRoot, projectID string) (exported bool, version, latestExportedAt string) {
	version, err := ActiveVersion(repoRoot)
	if err != nil || projectID == "" {
		return false, version, ""
	}
	manifest, err := LoadVersionManifest(ResolveDatasetRoot(repoRoot, version))
	if err != nil {
		return false, version, ""
	}
	for _, s := range manifest.Samples {
		if s.ProjectID != projectID {
			continue
		}
		exported = true
		if s.ExportedAt > latestExportedAt {
			latestExportedAt = s.ExportedAt
		}
	}
	return exported, version, latestExportedAt
}

// SyncProjectExportMeta updates review meta from manifest if export exists but meta is stale.
func SyncProjectExportMeta(repoRoot string, review *models.ReviewProject, projectID string) {
	if review == nil || projectID == "" {
		return
	}
	exported, version, at := ProjectExportInfo(repoRoot, projectID)
	if !exported {
		return
	}
	if review.Meta.TrainingExport == nil {
		review.Meta.TrainingExport = &models.TrainingExportMeta{}
	}
	if review.Meta.TrainingExport.Exported {
		return
	}
	review.Meta.TrainingExport.Exported = true
	review.Meta.TrainingExport.DatasetVersion = version
	review.Meta.TrainingExport.TrainingPromptShown = true
	if at != "" {
		if t, err := time.Parse(time.RFC3339, at); err == nil {
			utc := t.UTC()
			review.Meta.TrainingExport.ExportedAt = &utc
		}
	}
}
