package fixture

import (
	"image"
	"math"
	"path/filepath"
	"sort"
	"strings"

	"github.com/cleor/cleor/pkg/models"
	"gocv.io/x/gocv"
)

// RefMatchThreshold returns the match threshold for a reference image.
func RefMatchThreshold(ref FixtureRef, defaults map[string]float64) float64 {
	name := filepath.Base(ref.Path)
	if v, ok := RefMatchThresholds[name]; ok {
		return v
	}
	if v, ok := defaults[ref.Type]; ok {
		return v
	}
	return 0.55
}

// LoadFixtureReferences loads toilet/sink/urinal symbol crops from refDir.
func LoadFixtureReferences(refDir string, color bool) ([]FixtureRef, error) {
	if refDir == "" {
		refDir = defaultReferenceDir
	}
	entries, err := filepath.Glob(filepath.Join(refDir, "*.png"))
	if err != nil {
		return nil, err
	}
	sort.Strings(entries)

	var refs []FixtureRef
	for _, path := range entries {
		name := strings.ToLower(strings.TrimSuffix(filepath.Base(path), filepath.Ext(path)))
		var ftype string
		switch {
		case strings.HasPrefix(name, "toilet"):
			ftype = models.FixtureToilet
		case strings.HasPrefix(name, "sink"):
			ftype = models.FixtureSink
		case strings.HasPrefix(name, "urinal"):
			ftype = models.FixtureUrinal
		default:
			continue
		}
		flag := gocv.IMReadGrayScale
		if color {
			flag = gocv.IMReadColor
		}
		img := gocv.IMRead(path, flag)
		if img.Empty() {
			continue
		}
		refs = append(refs, FixtureRef{Type: ftype, Path: path, Image: img})
	}
	return refs, nil
}

// ReferenceOrientations returns reference image variants (0°/90°/180°/270°) for toilets and sinks.
func ReferenceOrientations(img gocv.Mat, ftype string) []gocv.Mat {
	if ftype != models.FixtureToilet && ftype != models.FixtureSink {
		clone := gocv.NewMat()
		img.CopyTo(&clone)
		return []gocv.Mat{clone}
	}
	w, h := img.Cols(), img.Rows()
	center := image.Pt(w/2, h/2)
	variants := make([]gocv.Mat, 0, 4)
	orig := gocv.NewMat()
	img.CopyTo(&orig)
	variants = append(variants, orig)
	for _, angle := range []float64{90, 180, 270} {
		m := gocv.GetRotationMatrix2D(center, angle, 1.0)
		rotated := gocv.NewMat()
		gocv.WarpAffine(img, &rotated, m, image.Pt(w, h))
		m.Close()
		variants = append(variants, rotated)
	}
	return variants
}

// ReleaseOrientations closes orientation mats.
func ReleaseOrientations(mats []gocv.Mat) {
	for _, m := range mats {
		m.Close()
	}
}

// TemplateMatchPeaks returns local correlation peaks in ROI coordinates.
func TemplateMatchPeaks(roi, tmpl gocv.Mat, threshold float64, minDist int) []PointScore {
	th, tw := tmpl.Rows(), tmpl.Cols()
	if th >= roi.Rows() || tw >= roi.Cols() {
		return nil
	}

	result := gocv.NewMat()
	defer result.Close()
	gocv.MatchTemplate(roi, tmpl, &result, gocv.TmCcoeffNormed, gocv.NewMat())

	work := gocv.NewMat()
	result.CopyTo(&work)
	defer work.Close()

	suppress := minDist
	if tw > suppress {
		suppress = tw
	}
	if th > suppress {
		suppress = th
	}
	suppress /= 2
	if suppress < minDist {
		suppress = minDist
	}

	var peaks []PointScore
	for {
		_, maxVal, _, maxLoc := gocv.MinMaxLoc(work)
		if float64(maxVal) < threshold {
			break
		}
		px, py := maxLoc.X, maxLoc.Y
		peaks = append(peaks, PointScore{
			X: px + tw/2, Y: py + th/2, Score: float64(maxVal),
		})
		x1 := max(0, px-suppress)
		y1 := max(0, py-suppress)
		x2 := min(work.Cols(), px+suppress)
		y2 := min(work.Rows(), py+suppress)
		region := work.Region(image.Rect(x1, y1, x2, y2))
		region.SetTo(gocv.NewScalar(0, 0, 0, 0))
		region.Close()
	}
	return peaks
}

// MatchReferencesInROI template-matches reference symbols inside one ROI.
func MatchReferencesInROI(roi gocv.Mat, ox, oy int, references []FixtureRef, opts ...MatchROIOption) []models.FixtureMarker {
	if len(references) == 0 || roi.Empty() {
		return nil
	}
	cfg := defaultMatchROIConfig()
	for _, o := range opts {
		o(&cfg)
	}

	raw := map[string][]PointScore{
		models.FixtureToilet: {},
		models.FixtureSink:   {},
		models.FixtureUrinal: {},
	}

	for _, ref := range references {
		th, tw := ref.Image.Rows(), ref.Image.Cols()
		thr := RefMatchThreshold(ref, cfg.thresholds)
		sep := int(cfg.minSep[ref.Type])
		if sep == 0 {
			sep = 24
		}
		for _, scale := range cfg.scales {
			tmplW := int(float64(tw) * scale)
			tmplH := int(float64(th) * scale)
			if tmplW < 8 || tmplH < 8 {
				continue
			}
			if tmplW >= roi.Cols() || tmplH >= roi.Rows() {
				continue
			}
			tmpl := gocv.NewMat()
			gocv.Resize(ref.Image, &tmpl, image.Pt(tmplW, tmplH), 0, 0, gocv.InterpolationLinear)
			for _, p := range TemplateMatchPeaks(roi, tmpl, thr, sep) {
				raw[ref.Type] = append(raw[ref.Type], PointScore{
					X: ox + p.X, Y: oy + p.Y, Score: p.Score,
				})
			}
			tmpl.Close()
		}
	}

	var markers []models.FixtureMarker
	for _, ftype := range models.FixtureTypes {
		sep := cfg.minSep[ftype]
		if sep == 0 {
			sep = 24
		}
		for _, p := range NMSPoints(raw[ftype], sep) {
			markers = append(markers, models.FixtureMarker{
				Type:       ftype,
				X:          p.X,
				Y:          p.Y,
				Confidence: clampConfidence(p.Score),
			})
		}
	}
	return markers
}

type matchROIConfig struct {
	scales     []float64
	thresholds map[string]float64
	minSep     map[string]float64
}

func defaultMatchROIConfig() matchROIConfig {
	return matchROIConfig{
		scales:     append([]float64(nil), defaultROIScales...),
		thresholds: copyFloatMap(defaultROIMatchThresholds),
		minSep:     copyFloatMap(defaultROIMinSep),
	}
}

// MatchROIOption configures MatchReferencesInROI.
type MatchROIOption func(*matchROIConfig)

// WithMatchThresholds overrides default per-type correlation thresholds.
func WithMatchThresholds(thresholds map[string]float64) MatchROIOption {
	return func(cfg *matchROIConfig) {
		for k, v := range thresholds {
			cfg.thresholds[k] = v
		}
	}
}

func copyFloatMap(m map[string]float64) map[string]float64 {
	out := make(map[string]float64, len(m))
	for k, v := range m {
		out[k] = v
	}
	return out
}

// DetectionParams holds thresholds, NMS distance, max hits, and template scales.
type DetectionParams struct {
	Thresholds map[string]float64
	MinSep     map[string]float64
	MaxHits    map[string]int
	Scales     []float64
}

// FixtureDetectionParams returns detection parameters for this plan size.
func FixtureDetectionParams(imgW, imgH int) DetectionParams {
	sf := PlanScaleFactor(imgW, imgH)
	large := IsLargePlan(imgW, imgH)
	areaMPX := float64(imgW*imgH) / 1_000_000

	if large {
		return DetectionParams{
			Thresholds: map[string]float64{models.FixtureToilet: 0.60, models.FixtureSink: 0.68, models.FixtureUrinal: 0.58},
			MinSep:     map[string]float64{models.FixtureToilet: 40, models.FixtureSink: 28, models.FixtureUrinal: 32},
			MaxHits: map[string]int{
				models.FixtureToilet: max(20, int(areaMPX*2)),
				models.FixtureSink:   max(20, int(areaMPX*1.2)),
				models.FixtureUrinal: max(8, int(areaMPX*1)),
			},
			Scales: []float64{0.2, 0.28, 0.36, 0.44, 0.52, 0.6, 0.7, 0.85},
		}
	}
	scales := []float64{0.6, 0.75, 0.9, 1.05, 1.2, 1.4}
	if sf > 3.5 {
		return DetectionParams{
			Thresholds: map[string]float64{models.FixtureToilet: 0.62, models.FixtureSink: 0.68, models.FixtureUrinal: 0.65},
			MinSep:     map[string]float64{models.FixtureToilet: 36, models.FixtureSink: 28, models.FixtureUrinal: 30},
			MaxHits:    map[string]int{models.FixtureToilet: 12, models.FixtureSink: 20, models.FixtureUrinal: 6},
			Scales:     scales,
		}
	}
	return DetectionParams{
		Thresholds: map[string]float64{models.FixtureToilet: 0.62, models.FixtureSink: 0.68, models.FixtureUrinal: 0.65},
		MinSep:     map[string]float64{models.FixtureToilet: 36, models.FixtureSink: 28, models.FixtureUrinal: 30},
		MaxHits:    map[string]int{models.FixtureToilet: 12, models.FixtureSink: 20, models.FixtureUrinal: 6},
		Scales:     scales,
	}
}

// PlanScaleFactor scales relative to wc-crop reference (~700k pixels).
func PlanScaleFactor(imgW, imgH int) float64 {
	return math.Sqrt(float64(imgW*imgH) / planRefPixels)
}

// IsLargePlan reports whether the plan exceeds large-plan thresholds.
func IsLargePlan(imgW, imgH int) bool {
	return max(imgW, imgH) > 5000 || imgW*imgH > 25_000_000
}

type scoredRefPoint struct {
	x, y    int
	score   float64
	refName string
}

// DetectFixturesTemplate matches reference symbol crops across the full plan.
func DetectFixturesTemplate(gray gocv.Mat, references []FixtureRef, imgW, imgH int) []models.FixtureMarker {
	if len(references) == 0 {
		return nil
	}
	if imgW == 0 {
		imgW = gray.Cols()
	}
	if imgH == 0 {
		imgH = gray.Rows()
	}

	params := FixtureDetectionParams(imgW, imgH)
	large := IsLargePlan(imgW, imgH)

	workGray, coordScale := templateSearchImage(gray, 4000)
	defer workGray.Close()

	raw := map[string][]scoredRefPoint{
		models.FixtureToilet: {},
		models.FixtureSink:   {},
		models.FixtureUrinal: {},
	}

	for _, ref := range references {
		th, tw := ref.Image.Rows(), ref.Image.Cols()
		thr := params.Thresholds[ref.Type]
		if thr == 0 {
			thr = 0.6
		}
		refName := ref.Path
		for _, scale := range params.Scales {
			tmplW := int(float64(tw) * scale)
			tmplH := int(float64(th) * scale)
			if tmplW < 8 || tmplH < 8 {
				continue
			}
			if tmplW >= workGray.Cols() || tmplH >= workGray.Rows() {
				continue
			}
			tmpl := gocv.NewMat()
			gocv.Resize(ref.Image, &tmpl, image.Pt(tmplW, tmplH), 0, 0, gocv.InterpolationLinear)
			result := gocv.NewMat()
			gocv.MatchTemplate(workGray, tmpl, &result, gocv.TmCcoeffNormed, gocv.NewMat())
			for y := 0; y < result.Rows(); y++ {
				for x := 0; x < result.Cols(); x++ {
					v := result.GetFloatAt(y, x)
					if float64(v) >= thr {
						raw[ref.Type] = append(raw[ref.Type], scoredRefPoint{
							x:       int(float64(x+tmplW/2) * coordScale),
							y:       int(float64(y+tmplH/2) * coordScale),
							score:   float64(v),
							refName: refName,
						})
					}
				}
			}
			result.Close()
			tmpl.Close()
		}
	}

	consensusRules := map[string][2]float64{
		models.FixtureToilet: {1, 0.68},
		models.FixtureSink:   {3, 0.74},
		models.FixtureUrinal: {2, 0.65},
	}

	var markers []models.FixtureMarker
	for _, ftype := range models.FixtureTypes {
		var points []PointScore
		if large {
			rule := consensusRules[ftype]
			points = consensusPoints(raw[ftype], params.MinSep[ftype], int(rule[0]), rule[1])
		} else {
			for _, p := range raw[ftype] {
				points = append(points, PointScore{p.x, p.y, p.score})
			}
			points = NMSPoints(points, params.MinSep[ftype])
		}
		capN := params.MaxHits[ftype]
		for i, p := range points {
			if i >= capN {
				break
			}
			markers = append(markers, models.FixtureMarker{
				Type: ftype, X: p.X, Y: p.Y, Confidence: clampConfidence(p.Score),
			})
		}
	}
	return markers
}

func templateSearchImage(gray gocv.Mat, maxDim int) (gocv.Mat, float64) {
	h, w := gray.Rows(), gray.Cols()
	if max(h, w) <= maxDim {
		clone := gocv.NewMat()
		gray.CopyTo(&clone)
		return clone, 1.0
	}
	scale := float64(maxDim) / float64(max(h, w))
	out := gocv.NewMat()
	gocv.Resize(gray, &out, image.Pt(int(float64(w)*scale), int(float64(h)*scale)), 0, 0, gocv.InterpolationArea)
	return out, 1.0 / scale
}

func consensusPoints(points []scoredRefPoint, minDist float64, minRefs int, minScore float64) []PointScore {
	sort.Slice(points, func(i, j int) bool { return points[i].score > points[j].score })
	minDist2 := minDist * minDist

	var clusters [][]scoredRefPoint
	for _, p := range points {
		placed := false
		for i := range clusters {
			cluster := clusters[i]
			sumX, sumY := 0.0, 0.0
			for _, cp := range cluster {
				sumX += float64(cp.x)
				sumY += float64(cp.y)
			}
			cx := sumX / float64(len(cluster))
			cy := sumY / float64(len(cluster))
			dx := float64(p.x) - cx
			dy := float64(p.y) - cy
			if dx*dx+dy*dy < minDist2 {
				clusters[i] = append(clusters[i], p)
				placed = true
				break
			}
		}
		if !placed {
			clusters = append(clusters, []scoredRefPoint{p})
		}
	}

	var kept []PointScore
	for _, cluster := range clusters {
		refNames := make(map[string]struct{})
		bestScore := 0.0
		for _, p := range cluster {
			refNames[p.refName] = struct{}{}
			if p.score > bestScore {
				bestScore = p.score
			}
		}
		if len(refNames) >= minRefs || bestScore >= minScore {
			sumX, sumY := 0.0, 0.0
			for _, p := range cluster {
				sumX += float64(p.x)
				sumY += float64(p.y)
			}
			n := float64(len(cluster))
			kept = append(kept, PointScore{
				X: int(sumX / n), Y: int(sumY / n), Score: bestScore,
			})
		}
	}
	return kept
}

// DetectFixturesTemplateInROIs matches references only inside bathroom ROIs.
func DetectFixturesTemplateInROIs(gray gocv.Mat, highlights []models.LabelHighlight, references []FixtureRef) []models.FixtureMarker {
	var markers []models.FixtureMarker
	for _, highlight := range highlights {
		roi, ox, oy := ExtractLabelROI(gray, highlight, 400, 300, 100)
		if roi.Empty() {
			roi.Close()
			continue
		}
		MaskLabelBoxesInROI(&roi, []models.LabelHighlight{highlight}, ox, oy, 14)
		markers = append(markers, MatchReferencesInROI(roi, ox, oy, references)...)
		roi.Close()
	}
	return markers
}

// DetectFixturesTemplateInCluster template-matches across the shared bathroom cluster.
func DetectFixturesTemplateInCluster(gray gocv.Mat, highlights []models.LabelHighlight, references []FixtureRef, imgW, imgH int) []models.FixtureMarker {
	if len(references) == 0 || len(highlights) == 0 {
		return nil
	}
	x1, y1, x2, y2 := CombinedBathroomBounds(highlights, imgW, imgH, true, 80)
	roiRegion := gray.Region(image.Rect(x1, y1, x2, y2))
	roi := gocv.NewMat()
	roiRegion.CopyTo(&roi)
	roiRegion.Close()
	if roi.Empty() {
		roi.Close()
		return nil
	}
	MaskLabelBoxesInROI(&roi, highlights, x1, y1, 14)
	out := MatchReferencesInROI(roi, x1, y1, references)
	roi.Close()
	return out
}
