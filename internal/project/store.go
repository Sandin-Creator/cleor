package project

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/cleor/cleor/pkg/models"
)

const projectsDir = "projects"

// Manager handles project storage under projects/.
type Manager struct {
	root string
}

// NewManager creates a project manager rooted at repo projects/ or custom path.
func NewManager(root string) *Manager {
	if root == "" {
		root = projectsDir
	}
	return &Manager{root: root}
}

// Root returns the projects storage directory.
func (m *Manager) Root() string {
	return m.root
}

func (m *Manager) dir(id string) string {
	return filepath.Join(m.root, id)
}

// List returns all projects, optionally filtered by name query.
func (m *Manager) List(query string) ([]models.ProjectSummary, error) {
	if err := os.MkdirAll(m.root, 0o755); err != nil {
		return nil, err
	}
	entries, err := os.ReadDir(m.root)
	if err != nil {
		return nil, err
	}
	q := strings.ToLower(strings.TrimSpace(query))
	var out []models.ProjectSummary
	for _, e := range entries {
		if !e.IsDir() || !strings.HasPrefix(e.Name(), "project_") {
			continue
		}
		rec, err := m.Load(e.Name())
		if err != nil {
			continue
		}
		if q != "" && !strings.Contains(strings.ToLower(rec.ProjectName), q) {
			continue
		}
		out = append(out, models.ProjectSummary{
			ProjectID:      rec.ProjectID,
			ProjectName:    rec.ProjectName,
			CreatedAt:      rec.CreatedAt,
			UpdatedAt:      rec.UpdatedAt,
			TotalBathrooms: rec.TotalBathrooms,
			ApprovedCount:  rec.ApprovedCount,
			Status:         rec.Status,
			Processing:     rec.Processing,
		})
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].UpdatedAt.After(out[j].UpdatedAt)
	})
	return out, nil
}

// Load reads project.json for an id.
func (m *Manager) Load(id string) (*models.ProjectRecord, error) {
	path := filepath.Join(m.dir(id), "project.json")
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var rec models.ProjectRecord
	if err := json.Unmarshal(data, &rec); err != nil {
		return nil, err
	}
	return &rec, nil
}

// Save writes project.json.
func (m *Manager) Save(rec *models.ProjectRecord) error {
	rec.UpdatedAt = time.Now().UTC()
	path := filepath.Join(m.dir(rec.ProjectID), "project.json")
	data, err := json.MarshalIndent(rec, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o644)
}

// Create initializes a new project folder and record.
func (m *Manager) Create(name string) (*models.ProjectRecord, error) {
	if err := os.MkdirAll(m.root, 0o755); err != nil {
		return nil, err
	}
	id, err := m.nextID()
	if err != nil {
		return nil, err
	}
	base := m.dir(id)
	for _, sub := range []string{"original", "output", "rooms", "work"} {
		if err := os.MkdirAll(filepath.Join(base, sub), 0o755); err != nil {
			return nil, err
		}
	}
	now := time.Now().UTC()
	rec := &models.ProjectRecord{
		ProjectID:   id,
		ProjectName: name,
		CreatedAt:   now,
		UpdatedAt:   now,
		Status:      models.ProjectReviewRequired,
		Processing: models.ProcessingStatus{
			State:   models.ProcUploading,
			Step:    models.StepLabel(models.ProcUploading),
			Percent: models.StepPercent(models.ProcUploading),
		},
	}
	if err := m.Save(rec); err != nil {
		return nil, err
	}
	return rec, nil
}

func (m *Manager) nextID() (string, error) {
	entries, err := os.ReadDir(m.root)
	if err != nil {
		if os.IsNotExist(err) {
			return "project_001", nil
		}
		return "", err
	}
	max := 0
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		var n int
		if _, err := fmt.Sscanf(e.Name(), "project_%d", &n); err == nil && n > max {
			max = n
		}
	}
	return fmt.Sprintf("project_%03d", max+1), nil
}

// Delete removes a project directory.
func (m *Manager) Delete(id string) error {
	return os.RemoveAll(m.dir(id))
}

// Rename updates project name.
func (m *Manager) Rename(id, name string) (*models.ProjectRecord, error) {
	rec, err := m.Load(id)
	if err != nil {
		return nil, err
	}
	rec.ProjectName = name
	if err := m.Save(rec); err != nil {
		return nil, err
	}
	return rec, nil
}

// Path returns absolute path inside project for a relative stored path.
func (m *Manager) Path(id, rel string) string {
	return filepath.Join(m.dir(id), filepath.FromSlash(rel))
}

// Rel returns project-relative path for an absolute file.
func (m *Manager) Rel(id, abs string) string {
	base := m.dir(id)
	if rel, err := filepath.Rel(base, abs); err == nil {
		return filepath.ToSlash(rel)
	}
	return abs
}

// UpdateFromReview syncs approved counts and status from review project.
func (m *Manager) UpdateFromReview(id string, review *models.ReviewProject) error {
	rec, err := m.Load(id)
	if err != nil {
		return err
	}
	prog := review.Progress()
	rec.TotalBathrooms = prog.Total
	rec.ApprovedCount = prog.Approved
	rec.Status = review.Meta.Status
	return m.Save(rec)
}

// SetProcessing updates processing state on disk.
func (m *Manager) SetProcessing(id, state, errMsg string, percent int) error {
	rec, err := m.Load(id)
	if err != nil {
		return err
	}
	if percent <= 0 && state != models.ProcFailed {
		percent = models.StepPercent(state)
	}
	rec.Processing = models.ProcessingStatus{
		State:   state,
		Step:    models.StepLabel(state),
		Error:   errMsg,
		Percent: percent,
	}
	return m.Save(rec)
}

// SetProcessingFailed records a failed step with error details.
func (m *Manager) SetProcessingFailed(id, failedState, errMsg string) error {
	rec, err := m.Load(id)
	if err != nil {
		return err
	}
	rec.Processing = models.ProcessingStatus{
		State:       models.ProcFailed,
		Step:        models.StepLabel(failedState),
		Error:       errMsg,
		Percent:     models.StepPercent(failedState),
		FailedState: failedState,
	}
	return m.Save(rec)
}
