package project

import (
	"context"
	"encoding/json"
	"fmt"
	"image"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/cleor/cleor/internal/cache"
	"github.com/cleor/cleor/internal/config"
	"github.com/cleor/cleor/internal/pdf"
	"github.com/cleor/cleor/internal/review"
	"github.com/cleor/cleor/pkg/models"
	"gocv.io/x/gocv"
)

// Processor runs Cleor detection for a stored project.
type Processor struct {
	mgr         *Manager
	annotateBin string
	repoRoot    string
}

// NewProcessor creates a pipeline runner.
func NewProcessor(mgr *Manager, annotateBin, repoRoot string) *Processor {
	if annotateBin == "" {
		annotateBin = filepath.Join(repoRoot, "bin", "cleor-annotate")
	}
	return &Processor{mgr: mgr, annotateBin: annotateBin, repoRoot: repoRoot}
}

func (p *Processor) setStep(id, state string, percent int) string {
	if percent <= 0 {
		percent = models.StepPercent(state)
	}
	_ = p.mgr.SetProcessing(id, state, "", percent)
	return state
}

func (p *Processor) fail(id string, err error, failedState string) {
	if failedState == "" {
		failedState = models.ProcRunningOCR
	}
	_ = p.mgr.SetProcessingFailed(id, failedState, err.Error())
}

// Run executes full detection and review bootstrap for a project.
func (p *Processor) Run(id string, hadAnnotations bool) {
	defer func() {
		if r := recover(); r != nil {
			p.fail(id, fmt.Errorf("panic: %v", r), models.ProcDetectingFixtures)
		}
	}()

	config.LoadEnvFile(config.DefaultEnvFile)
	totalStart := time.Now()

	rec, err := p.mgr.Load(id)
	if err != nil {
		return
	}

	step := models.ProcUploading
	workDir := p.mgr.Path(id, "work")
	outputDir := p.mgr.Path(id, "output")
	roomsDir := p.mgr.Path(id, "rooms")
	cacheDir := filepath.Join(workDir, "cache")
	_ = os.MkdirAll(cacheDir, 0o755)

	blueprintPath := p.mgr.Path(id, rec.BlueprintImage)
	if blueprintPath == "" || rec.BlueprintImage == "" {
		orig := p.mgr.Path(id, rec.OriginalFile)
		ext := strings.ToLower(filepath.Ext(orig))
		if ext == ".pdf" {
			step = p.setStep(id, models.ProcConvertingPDF, 0)
			pdfStart := time.Now()
			dpi := config.EnvInt("PDF_DPI", config.DefaultPDFDPI)
			converted, cached, err := pdf.ConvertCached(orig, workDir, dpi)
			if err != nil {
				p.fail(id, err, step)
				return
			}
			fmt.Fprintf(os.Stderr, "[project] PDF conversion: %v (cached=%v)\n", time.Since(pdfStart), cached)
			blueprintPath = converted
			cleanPath := filepath.Join(p.mgr.Path(id, "original"), "blueprint.png")
			if err := copyFile(blueprintPath, cleanPath); err == nil {
				rec.BlueprintImage = "original/blueprint.png"
				blueprintPath = cleanPath
			} else {
				rec.BlueprintImage = p.mgr.Rel(id, converted)
			}
		} else {
			blueprintPath = orig
			rec.BlueprintImage = rec.OriginalFile
		}
		_ = p.mgr.Save(rec)
	}

	var annotationsPath string

	if hadAnnotations && rec.AnnotationsJSON != "" {
		step = p.setStep(id, models.ProcGeneratingAnnotations, 0)
		annotationsPath = p.mgr.Path(id, rec.AnnotationsJSON)
	} else {
		annotationsPath = filepath.Join(outputDir, "annotations.json")
		pipelineMeta := filepath.Join(workDir, "pipeline.meta")

		if cache.IsValid(readPipelineMeta(pipelineMeta), blueprintPath) {
			if _, err := os.Stat(annotationsPath); err == nil {
				fmt.Fprintf(os.Stderr, "[project] annotation cache hit: %s\n", annotationsPath)
			} else {
				step = p.runAnnotateSteps(id, blueprintPath, outputDir, cacheDir)
				if step == "" {
					return
				}
				writePipelineMeta(pipelineMeta, blueprintPath)
			}
		} else {
			step = p.runAnnotateSteps(id, blueprintPath, outputDir, cacheDir)
			if step == "" {
				return
			}
			writePipelineMeta(pipelineMeta, blueprintPath)
		}

		annotatedPath := filepath.Join(outputDir, "annotated_blueprint.png")
		rec.AnnotationsJSON = "output/annotations.json"
		rec.AnnotatedImage = "output/annotated_blueprint.png"
		if _, err := os.Stat(annotatedPath); err != nil {
			rec.AnnotatedImage = rec.BlueprintImage
		}
		_ = p.mgr.Save(rec)
		step = p.setStep(id, models.ProcGeneratingAnnotations, 0)

		if os.Getenv("CLEOR_ROOM_SEGMENT") == "1" {
			segStart := time.Now()
			if err := p.runSegment(blueprintPath, outputDir); err != nil {
				fmt.Fprintf(os.Stderr, "[project] room segmentation warning: %v\n", err)
			} else {
				fmt.Fprintf(os.Stderr, "[project] room segmentation: %v\n", time.Since(segStart))
			}
		} else {
			fmt.Fprintf(os.Stderr, "[project] room segmentation: skipped (set CLEOR_ROOM_SEGMENT=1 to enable)\n")
		}
	}

	step = p.setStep(id, models.ProcPreparingReview, 0)

	reviewStart := time.Now()
	meta, err := loadAnnotations(annotationsPath)
	if err != nil {
		p.fail(id, err, step)
		return
	}

	roomGeo, _ := review.LoadRoomGeometry(filepath.Join(outputDir, "rooms.json"))
	reviewProj := review.FromAnnotations(meta, rec.ProjectName, rec.BlueprintImage, roomGeo)
	fmt.Fprintf(os.Stderr, "[project] review import: %v\n", time.Since(reviewStart))

	saveStart := time.Now()
	reviewPath := filepath.Join(outputDir, "review.json")
	if err := writeFileJSON(reviewPath, reviewProj); err != nil {
		p.fail(id, err, step)
		return
	}
	fmt.Fprintf(os.Stderr, "[project] save review.json: %v\n", time.Since(saveStart))
	rec.ReviewJSON = "output/review.json"
	rec.TotalBathrooms = len(reviewProj.Rooms)
	rec.ApprovedCount = 0
	rec.Status = models.ProjectReviewRequired

	cropStart := time.Now()
	_ = generateRoomCrops(blueprintPath, meta, roomGeo, roomsDir)
	fmt.Fprintf(os.Stderr, "[project] room crops: %v\n", time.Since(cropStart))

	_ = p.mgr.Save(rec)
	_ = p.mgr.SetProcessing(id, models.ProcComplete, "", 100)
	fmt.Fprintf(os.Stderr, "[project] total processing: %v\n", time.Since(totalStart))
}

func (p *Processor) runAnnotateSteps(id, blueprintPath, outputDir, cacheDir string) string {
	step := p.setStep(id, models.ProcRunningOCR, 0)
	step = p.setStep(id, models.ProcFindingLabels, 0)
	step = p.setStep(id, models.ProcDetectingFixtures, 0)
	if err := p.runAnnotate(blueprintPath, outputDir, cacheDir); err != nil {
		p.fail(id, err, step)
		return ""
	}
	return step
}

func readPipelineMeta(path string) cache.Meta {
	m, err := cache.ReadMeta(path)
	if err != nil {
		return cache.Meta{}
	}
	return m
}

func writePipelineMeta(path, blueprintPath string) {
	m, err := cache.RefreshMeta(blueprintPath)
	if err != nil {
		return
	}
	_ = cache.WriteMeta(path, m)
}

func (p *Processor) runSegment(imagePath, outputDir string) error {
	segmentBin := filepath.Join(p.repoRoot, "bin", "cleor-segment")
	if _, err := os.Stat(segmentBin); err != nil {
		return fmt.Errorf("cleor-segment not found at %s — run: make build", segmentBin)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, segmentBin,
		"-o", outputDir,
		"-threshold", "180",
		"-min-wall-area", "60",
		"-interior-close", "19",
		"-bridge-close", "35",
		"-partition-max-area", "800",
		imagePath,
	)
	cmd.Dir = p.repoRoot
	cmd.Env = os.Environ()
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("segmentation failed: %w: %s", err, string(out))
	}
	return nil
}

func (p *Processor) runAnnotate(imagePath, outputDir, cacheDir string) error {
	if _, err := os.Stat(p.annotateBin); err != nil {
		return fmt.Errorf("cleor-annotate not found at %s — run: make build", p.annotateBin)
	}
	start := time.Now()
	args := []string{"-o", outputDir, "-cache-dir", cacheDir}
	if config.GeminiOnlyEnabled() {
		args = append(args, "-provider", config.VisionProvider(), "-gemini-only")
	} else if config.VisionRefineEnabled() {
		args = append(args, "-provider", config.VisionProvider(), "-vision-refine")
	} else {
		args = append(args, "-provider", "none")
	}
	args = append(args, imagePath)
	cmd := exec.Command(p.annotateBin, args...)
	cmd.Dir = p.repoRoot
	cmd.Env = os.Environ()
	out, err := cmd.CombinedOutput()
	for _, line := range strings.Split(string(out), "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "[annotate]") || strings.HasPrefix(line, "[ocr]") {
			fmt.Fprintln(os.Stderr, line)
		}
	}
	if err != nil {
		return fmt.Errorf("annotation failed: %w: %s", err, string(out))
	}
	fmt.Fprintf(os.Stderr, "[project] annotate subprocess: %v\n", time.Since(start))
	return nil
}

func loadAnnotations(path string) (models.AnnotationMetadata, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return models.AnnotationMetadata{}, err
	}
	var meta models.AnnotationMetadata
	if err := json.Unmarshal(data, &meta); err != nil {
		return models.AnnotationMetadata{}, err
	}
	return meta, nil
}

func writeFileJSON(path string, v any) error {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o644)
}

func generateRoomCrops(blueprintPath string, meta models.AnnotationMetadata, roomGeo map[string]review.RoomGeometry, roomsDir string) error {
	img := gocv.IMRead(blueprintPath, gocv.IMReadColor)
	if img.Empty() {
		return fmt.Errorf("could not read blueprint for crops")
	}
	defer img.Close()

	if err := os.MkdirAll(roomsDir, 0o755); err != nil {
		return err
	}

	seen := map[string]bool{}
	for _, h := range meta.BathroomLabels {
		rid := strings.ToUpper(strings.TrimSpace(h.RoomID))
		if rid == "" {
			rid = review.ResolveImportRoomID(h)
		}
		if rid == "" || seen[rid] {
			continue
		}
		seen[rid] = true

		x, y, w, ht := h.BBox[0], h.BBox[1], h.BBox[2], h.BBox[3]
		if g, ok := roomGeo[rid]; ok && g.BBox[2] > 0 && g.BBox[3] > 0 {
			x, y, w, ht = g.BBox[0], g.BBox[1], g.BBox[2], g.BBox[3]
		} else {
			roomFixtures := make([]models.FixtureMarker, 0)
			for _, f := range meta.Fixtures {
				fRid := strings.ToUpper(strings.TrimSpace(f.RoomID))
				if fRid == rid {
					roomFixtures = append(roomFixtures, f)
				}
			}
			if len(roomFixtures) > 0 {
				b := review.RoomBBoxFromFixturesAndLabel(review.RoomGeometry{}, roomFixtures, h.BBox)
				x, y, w, ht = b[0], b[1], b[2], b[3]
			}
		}
		pad := 40
		x1 := max(0, x-pad)
		y1 := max(0, y-pad)
		x2 := min(img.Cols(), x+w+pad)
		y2 := min(img.Rows(), y+ht+pad)
		if x2 <= x1 || y2 <= y1 {
			continue
		}
		roi := img.Region(image.Rect(x1, y1, x2, y2))
		outPath := filepath.Join(roomsDir, fmt.Sprintf("room_%s.png", strings.ToLower(rid)))
		if !gocv.IMWrite(outPath, roi) {
			roi.Close()
			continue
		}
		roi.Close()
	}
	return nil
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	out, err := os.Create(dst)
	if err != nil {
		return err
	}
	defer out.Close()
	_, err = io.Copy(out, in)
	return err
}

// SaveUploaded writes an uploaded file into the project folder.
func SaveUploaded(dstPath string, r io.Reader) error {
	if err := os.MkdirAll(filepath.Dir(dstPath), 0o755); err != nil {
		return err
	}
	f, err := os.Create(dstPath)
	if err != nil {
		return err
	}
	defer f.Close()
	_, err = io.Copy(f, r)
	return err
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
