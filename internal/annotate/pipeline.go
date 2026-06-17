package annotate

import (
	"fmt"
	"image"
	"image/color"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/cleor/cleor/internal/config"
	"github.com/cleor/cleor/internal/fixture"
	"github.com/cleor/cleor/internal/labels"
	"github.com/cleor/cleor/internal/ocr"
	"github.com/cleor/cleor/internal/vision"
	"github.com/cleor/cleor/pkg/models"
	"gocv.io/x/gocv"
)

// Run executes the full blueprint annotation pipeline.
func Run(imagePath, outputDir string, opts models.AnnotateOptions) error {
	config.LoadEnvFile(config.DefaultEnvFile)

	img := gocv.IMRead(imagePath, gocv.IMReadColor)
	if img.Empty() {
		return fmt.Errorf("could not read image: %s", imagePath)
	}
	defer img.Close()

	imgH, imgW := img.Rows(), img.Cols()
	if err := os.MkdirAll(outputDir, 0o755); err != nil {
		return err
	}

	pipelineStart := time.Now()

	ocrStart := time.Now()
	words, err := ocr.RunTSVCached(imagePath, opts.CacheDir)
	if err != nil {
		return fmt.Errorf("OCR failed: %w", err)
	}
	fmt.Fprintf(os.Stderr, "[annotate] OCR: %v (%d words)\n", time.Since(ocrStart), len(words))

	labelStart := time.Now()
	found := labels.FindBathroomLabels(words, imgW, imgH)
	filtered := labels.FilterBathroomLabelsWithWords(found, words)
	
	fmt.Fprintf(os.Stderr, "[DEBUG] Detected WC/KPH OCR labels:\n")
	for i, l := range found {
		fmt.Fprintf(os.Stderr, "  Label #%d: Text=%q RoomCode=%q Source=%s Pos=(%d,%d) Conf=%.3f\n",
			i+1, l.LabelText, l.RoomCode, l.Source, l.CX, l.CY, l.Confidence)
	}

	highlights := labels.CollectLabelHighlights(words, filtered)
	highlights = labels.MergeDoorStallHighlights(highlights, labels.FindDoorStallHighlights(words, imgW, imgH))
	
	fmt.Fprintf(os.Stderr, "[DEBUG] Candidate Room Highlights & paired room IDs:\n")
	for i, h := range highlights {
		fmt.Fprintf(os.Stderr, "  Highlight #%d: RoomID=%q Label=%q Type=%s BBox=%v Source=%s\n",
			i+1, h.RoomID, h.Label, h.RoomType, h.BBox, h.Source)
	}

	fmt.Fprintf(os.Stderr, "[annotate] label detection: %v (%d highlights)\n", time.Since(labelStart), len(highlights))

	fmt.Printf("Found %d bathroom label highlight(s)\n", len(highlights))

	provider := strings.ToLower(strings.TrimSpace(opts.VisionProvider))
	if provider == "" {
		provider = config.VisionProvider()
	}
	visionActive := config.VisionAPIEnabled() && provider != "" && provider != "none"
	if opts.GeminiOnly && !config.GeminiOnlyEnabled() {
		opts.GeminiOnly = false
	}
	if opts.VisionRefine && !config.VisionRefineEnabled() {
		opts.VisionRefine = false
	}
	if !visionActive {
		opts.GeminiOnly = false
		opts.VisionRefine = false
		provider = "none"
	}

	modelName := opts.ModelName
	if modelName == "" && provider != "none" {
		modelName = config.DefaultVisionModel(provider)
	}
	apiKey := config.ResolveAPIKey(provider, opts.APIKey)

	var fixtures []models.FixtureMarker
	var auditNotes []models.AuditNote
	var visionRefineNotes []models.AuditNote
	fixtureSource := "none"
	fixtureNotes := ""

	refs, err := fixture.LoadFixtureReferences(opts.ReferenceDir, false)
	if err != nil {
		return err
	}
	defer fixture.ReleaseRefs(refs)
	if len(refs) > 0 {
		fmt.Printf("Loaded %d fixture reference image(s) from %s\n", len(refs), opts.ReferenceDir)
	}

	gray := gocv.NewMat()
	defer gray.Close()
	gocv.CvtColor(img, &gray, gocv.ColorBGRToGray)

	if !opts.SkipFixtures && opts.GeminiOnly {
		fmt.Printf("Detecting fixtures with %s only (model: %s)...\n", provider, modelName)
		fixtures, fixtureNotes, err = vision.DetectVisionOnly(img, highlights, imgW, imgH, vision.Options{
			Provider:      provider,
			Model:         modelName,
			APIKey:        apiKey,
			TwoPass:       opts.GeminiTwoPass,
			BlueprintOnly: opts.GeminiBlueprintOnly,
			OllamaHost:    opts.OllamaHost,
		})
		if err != nil {
			return fmt.Errorf("%s fixture detection failed: %w", provider, err)
		}
		large := fixture.IsLargePlan(imgW, imgH)
		fixtures = fixture.SanitizeFixtures(fixtures, highlights, imgW, imgH, large, fixture.SanitizeOptions{GeminiOnly: true})
		fixtureSource = provider + "_only"
		printFixtureSummary(fixtures, provider)
	} else if !opts.SkipFixtures {
		fixtureStart := time.Now()
		fmt.Println("Detecting fixtures with template matching (symbol-accurate)...")
		fixtures, auditNotes = fixture.TemplatePipeline(gray, highlights, refs, imgW, imgH)
		fmt.Fprintf(os.Stderr, "[annotate] fixture detection: %v (%d fixtures)\n", time.Since(fixtureStart), len(fixtures))
		fixtureSource = "template"

		if opts.VisionRefine && !fixture.UsesLetterRooms(highlights) && !fixture.UsesASeriesRooms(highlights) {
			if provider != "ollama" && apiKey == "" {
				env := "OPENROUTER_API_KEY"
				if provider == "gemini" {
					env = "GEMINI_API_KEY"
				}
				fmt.Printf("  Warning: vision refine skipped — set %s in .env\n", env)
			} else {
				fmt.Printf("  Refining marker positions with %s...\n", provider)
				refined, notes, rerr := vision.RefinePositions(img, fixtures, highlights, imgW, imgH, vision.Options{
					Provider:   provider,
					Model:      modelName,
					APIKey:     apiKey,
					OllamaHost: opts.OllamaHost,
				})
				if rerr != nil {
					fmt.Printf("  Warning: vision refine failed: %v\n", rerr)
				} else {
					fixtures = refined
					visionRefineNotes = notes
					fixtureSource = "template+" + provider
					shifted := 0
					for _, n := range notes {
						if n["action"] == "vision_refined" {
							shifted++
						}
					}
					if shifted > 0 {
						fmt.Printf("  Vision refine: %d marker(s) adjusted\n", shifted)
					}
				}
			}
		}

		snapped, dropped := 0, 0
		for _, n := range auditNotes {
			switch n["action"] {
			case "snapped":
				snapped++
			case "dropped":
				dropped++
			}
		}
		if len(auditNotes) > 0 {
			fmt.Printf("  Symbol audit: %d snapped, %d dropped\n", snapped, dropped)
		}
		printFixtureSummary(fixtures, "Template")
	}

	areas := buildAreaCatalog(highlights, nil)
	fixtures = fixture.AssignFixtureAreas(fixtures, highlights, nil, imgW, imgH)

	fmt.Fprintf(os.Stderr, "[DEBUG] Fixture assignments per room:\n")
	byRoom := FixturesByRoom(fixtures)
	for rid, counts := range byRoom {
		fmt.Fprintf(os.Stderr, "  Room %s: toilets=%d sinks=%d urinals=%d\n",
			rid, counts[models.FixtureToilet], counts[models.FixtureSink], counts[models.FixtureUrinal])
	}

	printAreaCounts(fixtures, areas)

	annotated := Draw(img, highlights, fixtures)
	annotatedPath := filepath.Join(outputDir, "annotated_blueprint.png")
	if !gocv.IMWrite(annotatedPath, annotated) {
		return fmt.Errorf("failed to write %s", annotatedPath)
	}
	annotated.Close()

	meta := BuildMetadata(imagePath, highlights, fixtures, areas, auditNotes, visionRefineNotes, fixtureSource, fixtureNotes, provider, modelName, opts, refs)
	saveStart := time.Now()
	metaPath := filepath.Join(outputDir, "annotations.json")
	if err := WriteMetadata(metaPath, meta); err != nil {
		return err
	}

	fmt.Fprintf(os.Stderr, "[annotate] save annotations: %v (total pipeline: %v)\n",
		time.Since(saveStart), time.Since(pipelineStart))
	fmt.Printf("\nAnnotated blueprint: %s\n", annotatedPath)
	fmt.Printf("Metadata:            %s\n", metaPath)
	return nil
}

func printFixtureSummary(fixtures []models.FixtureMarker, source string) {
	totals := CountFixtures(fixtures, "")
	inside := CountFixtures(fixtures, "inside_bathroom")
	outside := CountFixtures(fixtures, "outside_bathroom")
	fmt.Printf("  %s blueprint: toilets=%d sinks=%d urinals=%d\n",
		source,
		totals[models.FixtureToilet], totals[models.FixtureSink], totals[models.FixtureUrinal],
	)
	fmt.Printf("  %s bathrooms:  toilets=%d sinks=%d urinals=%d\n",
		source,
		inside[models.FixtureToilet], inside[models.FixtureSink], inside[models.FixtureUrinal],
	)
	fmt.Printf("  %s outside WC:  toilets=%d sinks=%d urinals=%d\n",
		source,
		outside[models.FixtureToilet], outside[models.FixtureSink], outside[models.FixtureUrinal],
	)
}

func buildAreaCatalog(bathroomHighlights []models.LabelHighlight, planAreas []models.PlanArea) []models.PlanArea {
	seen := map[string]bool{}
	var areas []models.PlanArea
	for _, h := range bathroomHighlights {
		id := strings.ToUpper(h.RoomID)
		if id == "" || seen[id] {
			continue
		}
		seen[id] = true
		name := h.Label
		if name == "" {
			name = "WC " + id
		}
		areas = append(areas, models.PlanArea{
			ID:         id,
			Name:       name,
			Kind:       "bathroom",
			BBox:       h.BBox,
			Confidence: h.Confidence,
		})
	}
	for _, a := range planAreas {
		if seen[a.ID] {
			continue
		}
		seen[a.ID] = true
		areas = append(areas, a)
	}
	return areas
}

func printAreaCounts(fixtures []models.FixtureMarker, areas []models.PlanArea) {
	byArea := FixturesByArea(fixtures)
	if len(byArea) == 0 {
		return
	}
	nameByID := map[string]string{}
	kindByID := map[string]string{}
	for _, a := range areas {
		nameByID[a.ID] = a.Name
		kindByID[a.ID] = a.Kind
	}
	fmt.Println("  Counts by area:")
	for _, a := range areas {
		counts := byArea[a.ID]
		if counts == nil {
			continue
		}
		if counts[models.FixtureToilet] == 0 && counts[models.FixtureSink] == 0 && counts[models.FixtureUrinal] == 0 {
			continue
		}
		fmt.Printf("    %s (%s): toilets=%d sinks=%d urinals=%d\n",
			a.Name, a.Kind,
			counts[models.FixtureToilet], counts[models.FixtureSink], counts[models.FixtureUrinal],
		)
	}
	if counts, ok := byArea["other"]; ok && (counts[models.FixtureToilet] > 0 || counts[models.FixtureSink] > 0 || counts[models.FixtureUrinal] > 0) {
		fmt.Printf("    Other / unlabeled (other): toilets=%d sinks=%d urinals=%d\n",
			counts[models.FixtureToilet], counts[models.FixtureSink], counts[models.FixtureUrinal],
		)
	}
}

// CountFixtures returns per-type counts, optionally filtered by location.
func CountFixtures(fixtures []models.FixtureMarker, location string) map[string]int {
	counts := map[string]int{
		models.FixtureToilet: 0,
		models.FixtureSink:   0,
		models.FixtureUrinal: 0,
	}
	for _, f := range fixtures {
		if location != "" && f.Location != location {
			continue
		}
		counts[f.Type]++
	}
	return counts
}

// FixturesByArea groups fixtures by area_id (toilets/sinks/urinals).
func FixturesByArea(fixtures []models.FixtureMarker) map[string]map[string]int {
	byArea := map[string]map[string]int{}
	for _, f := range fixtures {
		areaID := f.AreaID
		if areaID == "" {
			areaID = "other"
		}
		room := byArea[areaID]
		if room == nil {
			room = map[string]int{
				models.FixtureToilet: 0,
				models.FixtureSink:   0,
				models.FixtureUrinal: 0,
			}
			byArea[areaID] = room
		}
		room[f.Type]++
	}
	return byArea
}

// FixturesByRoom groups inside-bathroom fixtures by room_id.
func FixturesByRoom(fixtures []models.FixtureMarker) map[string]map[string]int {
	byRoom := map[string]map[string]int{}
	for _, f := range fixtures {
		if f.Location != "inside_bathroom" || f.RoomID == "" {
			continue
		}
		room := byRoom[f.RoomID]
		if room == nil {
			room = map[string]int{
				models.FixtureToilet: 0,
				models.FixtureSink:   0,
				models.FixtureUrinal: 0,
			}
			byRoom[f.RoomID] = room
		}
		room[f.Type]++
	}
	return byRoom
}

// MarkerScale returns relative marker size for drawing.
func MarkerScale(imgW, imgH int) float64 {
	raw := float64(min(imgW, imgH)) / 1800.0
	if raw < 0.65 {
		return 0.65
	}
	if raw > 1.4 {
		return 1.4
	}
	return raw
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}

// Draw renders label highlights and fixture markers onto a copy of img.
func Draw(img gocv.Mat, highlights []models.LabelHighlight, fixtures []models.FixtureMarker) gocv.Mat {
	out := img.Clone()
	imgH, imgW := out.Rows(), out.Cols()
	scale := MarkerScale(imgW, imgH)
	radius := max(10, int(16*scale))
	outerHalf := max(8, int(14*scale))
	thick := max(1, int(1.5*scale))

	labelOverlay := out.Clone()
	for _, h := range highlights {
		x, y, w, ht := h.BBox[0], h.BBox[1], h.BBox[2], h.BBox[3]
		gocv.Rectangle(&labelOverlay, image.Rect(x, y, x+w, y+ht), bgrColor(fixture.LabelColor), -1)
		gocv.Rectangle(&out, image.Rect(x, y, x+w, y+ht), bgrColor(fixture.LabelBorder), thick)
		gocv.PutText(&out, h.Label, image.Pt(x, max(y-8, int(18*scale))),
			gocv.FontHersheySimplex, 0.5*scale, bgrColor(fixture.LabelBorder), thick)
	}
	gocv.AddWeighted(labelOverlay, 0.35, out, 0.65, 0, &out)
	labelOverlay.Close()

	fixtureOverlay := out.Clone()
	for _, fix := range fixtures {
		c := fixture.ColorFor(fix)
		col := color.RGBA{R: c.R, G: c.G, B: c.B, A: 255}
		if fix.Location == "outside_bathroom" {
			gocv.Rectangle(&fixtureOverlay,
				image.Rect(fix.X-outerHalf, fix.Y-outerHalf, fix.X+outerHalf, fix.Y+outerHalf),
				col, -1)
		} else {
			gocv.Circle(&fixtureOverlay, image.Pt(fix.X, fix.Y), radius, col, -1)
		}
	}
	gocv.AddWeighted(fixtureOverlay, fixture.MarkerFillAlpha, out, 1.0-fixture.MarkerFillAlpha, 0, &out)
	fixtureOverlay.Close()

	drawLegend(&out, scale)
	return out
}

func drawLegend(out *gocv.Mat, scale float64) {
	gocv.Rectangle(out, image.Rect(10, 10, 310, 156), color.RGBA{255, 255, 255, 255}, -1)
	gocv.Rectangle(out, image.Rect(10, 10, 310, 156), color.RGBA{180, 180, 180, 255}, 1)
	y := 28
	gocv.Rectangle(out, image.Rect(18, y-12, 34, y+2), bgrColor(fixture.LabelColor), -1)
	gocv.PutText(out, "Bathroom label", image.Pt(40, y), gocv.FontHersheySimplex, 0.4, color.RGBA{0, 0, 0, 255}, 1)
	y += 18
	gocv.Circle(out, image.Pt(26, y-4), 8, bgrColor(fixture.ToiletColor), -1)
	gocv.PutText(out, "Toilet (in bathroom)", image.Pt(40, y), gocv.FontHersheySimplex, 0.38, color.RGBA{0, 0, 0, 255}, 1)
	y += 18
	gocv.Circle(out, image.Pt(26, y-4), 8, bgrColor(fixture.SinkColor), -1)
	gocv.PutText(out, "Sink (in bathroom)", image.Pt(40, y), gocv.FontHersheySimplex, 0.38, color.RGBA{0, 0, 0, 255}, 1)
	y += 18
	gocv.Circle(out, image.Pt(26, y-4), 8, bgrColor(fixture.UrinalColor), -1)
	gocv.PutText(out, "Urinal (in bathroom)", image.Pt(40, y), gocv.FontHersheySimplex, 0.38, color.RGBA{0, 0, 0, 255}, 1)
	y += 18
	gocv.Rectangle(out, image.Rect(18, y-12, 34, y+2), bgrColor(fixture.SinkColor), -1)
	gocv.PutText(out, "Sink (outside bathroom)", image.Pt(40, y), gocv.FontHersheySimplex, 0.38, color.RGBA{0, 0, 0, 255}, 1)
}

func max(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func bgrColor(c fixture.ColorBGR) color.RGBA {
	return color.RGBA{R: c.R, G: c.G, B: c.B, A: 255}
}
