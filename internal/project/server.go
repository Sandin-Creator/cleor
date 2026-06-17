package project

import (
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/cleor/cleor/internal/dataset"
	reviewpkg "github.com/cleor/cleor/internal/review"
	"github.com/cleor/cleor/pkg/models"
)

// Server is the Review Center HTTP API + static file server.
type Server struct {
	mgr       *Manager
	processor *Processor
	reviewDir string
	mux       *http.ServeMux
}

// NewServer creates the review center server.
func NewServer(repoRoot, reviewDir, projectsRoot string) *Server {
	mgr := NewManager(filepath.Join(repoRoot, projectsRoot))
	proc := NewProcessor(mgr, filepath.Join(repoRoot, "bin", "cleor-annotate"), repoRoot)
	s := &Server{mgr: mgr, processor: proc, reviewDir: reviewDir, mux: http.NewServeMux()}
	s.routes()
	return s
}

func (s *Server) routes() {
	s.mux.HandleFunc("/api/projects", s.handleProjects)
	s.mux.HandleFunc("/api/projects/", s.handleProjectByID)
	s.mux.HandleFunc("/api/training/stats", s.handleTrainingStats)
	reviewFS := noCacheJS(http.FileServer(http.Dir(s.reviewDir)))
	s.mux.Handle("/review/", http.StripPrefix("/review/", reviewFS))
	s.mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/" {
			http.Redirect(w, r, "/review/", http.StatusFound)
			return
		}
		http.NotFound(w, r)
	})
}

// Handler returns the root http.Handler.
func (s *Server) Handler() http.Handler {
	return s.mux
}

func (s *Server) handleProjects(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		q := r.URL.Query().Get("q")
		list, err := s.mgr.List(q)
		if err != nil {
			writeError(w, http.StatusInternalServerError, err)
			return
		}
		writeJSON(w, list)
	case http.MethodPost:
		s.createProject(w, r)
	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

func (s *Server) handleProjectByID(w http.ResponseWriter, r *http.Request) {
	path := strings.TrimPrefix(r.URL.Path, "/api/projects/")
	parts := strings.Split(strings.Trim(path, "/"), "/")
	if len(parts) == 0 || parts[0] == "" {
		http.NotFound(w, r)
		return
	}
	id := parts[0]
	sub := ""
	if len(parts) > 1 {
		sub = parts[1]
	}

	switch sub {
	case "":
		s.handleProjectCRUD(w, r, id)
	case "status":
		s.handleStatus(w, r, id)
	case "review":
		s.handleReview(w, r, id)
	case "retry":
		s.handleRetry(w, r, id)
	case "export-dataset":
		s.handleExportDataset(w, r, id)
	case "files":
		s.serveFile(w, r, id, parts[2:])
	default:
		http.NotFound(w, r)
	}
}

func (s *Server) handleProjectCRUD(w http.ResponseWriter, r *http.Request, id string) {
	switch r.Method {
	case http.MethodGet:
		rec, err := s.mgr.Load(id)
		if err != nil {
			writeError(w, http.StatusNotFound, err)
			return
		}
		writeJSON(w, rec)
	case http.MethodPatch:
		var body struct {
			Name string `json:"project_name"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.Name == "" {
			writeError(w, http.StatusBadRequest, err)
			return
		}
		rec, err := s.mgr.Rename(id, body.Name)
		if err != nil {
			writeError(w, http.StatusInternalServerError, err)
			return
		}
		writeJSON(w, rec)
	case http.MethodDelete:
		if err := s.mgr.Delete(id); err != nil {
			writeError(w, http.StatusInternalServerError, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

func (s *Server) handleStatus(w http.ResponseWriter, r *http.Request, id string) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	rec, err := s.mgr.Load(id)
	if err != nil {
		writeError(w, http.StatusNotFound, err)
		return
	}
	writeJSON(w, rec.Processing)
}

func (s *Server) handleReview(w http.ResponseWriter, r *http.Request, id string) {
	path := s.mgr.Path(id, "output/review.json")
	switch r.Method {
	case http.MethodGet:
		data, err := os.ReadFile(path)
		if err != nil {
			writeError(w, http.StatusNotFound, err)
			return
		}
		var review models.ReviewProject
		if err := json.Unmarshal(data, &review); err != nil {
			writeError(w, http.StatusBadRequest, err)
			return
		}
		dataset.SyncProjectExportMeta(s.processor.repoRoot, &review, id)
		writeJSON(w, review)
	case http.MethodPut:
		body, err := io.ReadAll(r.Body)
		if err != nil {
			writeError(w, http.StatusBadRequest, err)
			return
		}
		var review models.ReviewProject
		if err := json.Unmarshal(body, &review); err != nil {
			writeError(w, http.StatusBadRequest, err)
			return
		}
		if err := os.WriteFile(path, body, 0o644); err != nil {
			writeError(w, http.StatusInternalServerError, err)
			return
		}
		_ = s.mgr.UpdateFromReview(id, &review)
		if rec, err := s.mgr.Load(id); err == nil && rec.AnnotationsJSON != "" {
			annPath := s.mgr.Path(id, rec.AnnotationsJSON)
			_ = reviewpkg.SyncAnnotations(&review, annPath)
		}
		w.WriteHeader(http.StatusNoContent)
	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

func (s *Server) serveFile(w http.ResponseWriter, r *http.Request, id string, parts []string) {
	if r.Method != http.MethodGet || len(parts) == 0 {
		http.NotFound(w, r)
		return
	}
	rel := filepath.Clean(strings.Join(parts, "/"))
	if rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	base := filepath.Clean(s.mgr.dir(id)) + string(filepath.Separator)
	abs := filepath.Clean(filepath.Join(s.mgr.dir(id), rel))
	if !strings.HasPrefix(abs, base) {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	http.ServeFile(w, r, abs)
}

func (s *Server) createProject(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseMultipartForm(256 << 20); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	name := strings.TrimSpace(r.FormValue("project_name"))
	if name == "" {
		writeError(w, http.StatusBadRequest, errMissing("project_name"))
		return
	}

	rec, err := s.mgr.Create(name)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}

	hadAnnotations := false
	origDir := s.mgr.Path(rec.ProjectID, "original")

	if fh, header, err := r.FormFile("blueprint"); err == nil {
		defer fh.Close()
		ext := strings.ToLower(filepath.Ext(header.Filename))
		if ext == "" {
			ext = ".pdf"
		}
		dst := filepath.Join(origDir, "blueprint"+ext)
		if err := SaveUploaded(dst, fh); err != nil {
			writeError(w, http.StatusInternalServerError, err)
			return
		}
		rec.OriginalFile = s.mgr.Rel(rec.ProjectID, dst)
		if ext == ".png" || ext == ".jpg" || ext == ".jpeg" || ext == ".webp" {
			rec.BlueprintImage = rec.OriginalFile
		}
	} else {
		writeError(w, http.StatusBadRequest, errMissing("blueprint file"))
		return
	}

	if fh, header, err := r.FormFile("annotations"); err == nil {
		defer fh.Close()
		dst := filepath.Join(s.mgr.Path(rec.ProjectID, "output"), "annotations.json")
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err == nil {
			_ = SaveUploaded(dst, fh)
			rec.AnnotationsJSON = "output/annotations.json"
			hadAnnotations = true
			_ = header // filename ignored
		}
	}

	if err := s.mgr.Save(rec); err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}

	go s.processor.Run(rec.ProjectID, hadAnnotations)

	writeJSON(w, rec)
}

func (s *Server) handleExportDataset(w http.ResponseWriter, r *http.Request, id string) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	rec, err := s.mgr.Load(id)
	if err != nil {
		writeError(w, http.StatusNotFound, err)
		return
	}
	reviewPath := s.mgr.Path(id, "output/review.json")
	data, err := os.ReadFile(reviewPath)
	if err != nil {
		writeError(w, http.StatusNotFound, err)
		return
	}
	var review models.ReviewProject
	if err := json.Unmarshal(data, &review); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	var body struct {
		Version string `json:"version"`
	}
	_ = json.NewDecoder(r.Body).Decode(&body)

	blueprint := s.mgr.Path(id, rec.BlueprintImage)
	if blueprint == "" {
		blueprint = s.mgr.Path(id, rec.OriginalFile)
	}
	result, err := dataset.ExportProject(review, dataset.Options{
		RepoRoot:     s.processor.repoRoot,
		ProjectID:    id,
		BlueprintAbs: blueprint,
		Version:      strings.TrimSpace(body.Version),
	})
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}

	stats, _ := dataset.ComputeTrainingStats(s.processor.repoRoot, s.mgr.Root())
	result.TrainingStats = &stats

	now := time.Now().UTC()
	if review.Meta.TrainingExport == nil {
		review.Meta.TrainingExport = &models.TrainingExportMeta{}
	}
	review.Meta.TrainingExport.Exported = true
	review.Meta.TrainingExport.ExportedAt = &now
	review.Meta.TrainingExport.DatasetVersion = result.Version
	review.Meta.TrainingExport.TrainingPromptShown = true
	if updated, err := json.MarshalIndent(review, "", "  "); err == nil {
		_ = os.WriteFile(reviewPath, updated, 0o644)
	}

	writeJSON(w, result)
}

func (s *Server) handleTrainingStats(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	stats, err := dataset.ComputeTrainingStats(s.processor.repoRoot, s.mgr.Root())
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, stats)
}

func (s *Server) handleRetry(w http.ResponseWriter, r *http.Request, id string) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	rec, err := s.mgr.Load(id)
	if err != nil {
		writeError(w, http.StatusNotFound, err)
		return
	}
	if rec.Processing.State != models.ProcFailed {
		writeError(w, http.StatusBadRequest, simpleErr("only failed projects can be retried"))
		return
	}
	hadAnnotations := rec.AnnotationsJSON != ""
	_ = s.mgr.SetProcessing(id, models.ProcUploading, "", models.StepPercent(models.ProcUploading))
	rec, _ = s.mgr.Load(id)
	go s.processor.Run(id, hadAnnotations)
	writeJSON(w, rec)
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	_ = enc.Encode(v)
}

func writeError(w http.ResponseWriter, code int, err error) {
	if err == nil {
		err = errUnknown()
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
}

type simpleErr string

func (e simpleErr) Error() string { return string(e) }

func errMissing(field string) error { return simpleErr(field + " is required") }
func errUnknown() error             { return simpleErr("unknown error") }

func noCacheJS(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, ".js") || strings.HasSuffix(r.URL.Path, ".html") {
			w.Header().Set("Cache-Control", "no-cache, no-store, must-revalidate")
		}
		next.ServeHTTP(w, r)
	})
}
