package room

import (
	"container/list"
	"fmt"
	"image"
	"image/color"
	"math"
	"os"
	"path/filepath"

	"github.com/cleor/cleor/internal/labels"
	"github.com/cleor/cleor/internal/ocr"
	"github.com/cleor/cleor/pkg/models"
	"gocv.io/x/gocv"
)

// SegmentOptions configures the room segmentation pipeline.
type SegmentOptions struct {
	OutputDir        string
	Threshold        int
	MinAreaRatio     float64
	MaxAreaRatio     float64
	MinWallArea      int
	InteriorClose    int
	BridgeClose      int
	PartitionMaxArea int
	LoDiff           int
	UpDiff           int
	UseThresh        bool
}

// SegmentationResult is the output of SegmentRooms.
type SegmentationResult struct {
	SourceImage   string
	Rooms         []models.RoomSegment
	AnnotatedPath string
	MetadataPath  string
}

type pendingRoom struct {
	seg    models.RoomSegment
	mask   gocv.Mat
	seed   image.Point
	label  models.BathroomLabel
	areaPx int
}

// FindFloodSeed finds a walkable pixel near the label to use as flood-fill seed.
func FindFloodSeed(mask gocv.Mat, cx, cy, maxRadius int) (image.Point, bool) {
	h, w := mask.Rows(), mask.Cols()

	for radius := 3; radius < maxRadius; radius += 3 {
		for dy := -radius; dy <= radius; dy += 3 {
			for dx := -radius; dx <= radius; dx += 3 {
				if abs(dx)+abs(dy) > radius {
					continue
				}
				x := cx + dx
				y := cy + dy - 15
				if x >= 0 && x < w && y >= 0 && y < h && mask.GetUCharAt(y, x) == 255 {
					return image.Pt(x, y), true
				}
			}
		}
	}
	return image.Point{}, false
}

// FloodFillRoom flood-fills from a seed point on a binary walkable mask.
func FloodFillRoom(mask gocv.Mat, seed image.Point, loDiff, upDiff int) gocv.Mat {
	h, w := mask.Rows(), mask.Cols()
	result := gocv.NewMatWithSizeFromScalar(gocv.NewScalar(0, 0, 0, 0), h, w, gocv.MatTypeCV8U)

	sx, sy := seed.X, seed.Y
	if sx < 0 || sx >= w || sy < 0 || sy >= h {
		return result
	}
	seedVal := int(mask.GetUCharAt(sy, sx))
	if seedVal == 0 {
		return result
	}

	visited := make([]bool, w*h)
	queue := []image.Point{seed}
	markVisited(visited, w, seed)
	result.SetUCharAt(sy, sx, 255)

	for len(queue) > 0 {
		p := queue[0]
		queue = queue[1:]
		for _, d := range []image.Point{{1, 0}, {-1, 0}, {0, 1}, {0, -1}} {
			nx, ny := p.X+d.X, p.Y+d.Y
			if nx < 0 || nx >= w || ny < 0 || ny >= h {
				continue
			}
			if visited[ny*w+nx] {
				continue
			}
			val := int(mask.GetUCharAt(ny, nx))
			if val == 0 {
				continue
			}
			if abs(val-seedVal) > max(loDiff, upDiff) {
				continue
			}
			visited[ny*w+nx] = true
			result.SetUCharAt(ny, nx, 255)
			queue = append(queue, image.Pt(nx, ny))
		}
	}
	return result
}

// GeodesicDistance returns BFS geodesic distance from seed within the room mask.
func GeodesicDistance(mask gocv.Mat, seed image.Point) []int {
	h, w := mask.Rows(), mask.Cols()
	dist := make([]int, w*h)
	for i := range dist {
		dist[i] = -1
	}

	sx, sy := seed.X, seed.Y
	if sx < 0 || sx >= w || sy < 0 || sy >= h || mask.GetUCharAt(sy, sx) == 0 {
		return dist
	}

	queue := list.New()
	queue.PushBack(seed)
	dist[sy*w+sx] = 0

	for queue.Len() > 0 {
		front := queue.Front()
		queue.Remove(front)
		p := front.Value.(image.Point)
		step := dist[p.Y*w+p.X] + 1
		for _, d := range []image.Point{{1, 0}, {-1, 0}, {0, 1}, {0, -1}} {
			nx, ny := p.X+d.X, p.Y+d.Y
			if nx < 0 || nx >= w || ny < 0 || ny >= h {
				continue
			}
			idx := ny*w + nx
			if dist[idx] >= 0 || mask.GetUCharAt(ny, nx) == 0 {
				continue
			}
			dist[idx] = step
			queue.PushBack(image.Pt(nx, ny))
		}
	}
	return dist
}

// KeepSeedComponent keeps only the connected component containing the seed point.
func KeepSeedComponent(mask gocv.Mat, seed image.Point) gocv.Mat {
	labelsMat := gocv.NewMat()
	defer labelsMat.Close()
	nLabels := gocv.ConnectedComponents(mask, &labelsMat)
	if nLabels <= 1 {
		return mask.Clone()
	}
	seedLabel := labelsMat.GetIntAt(seed.Y, seed.X)
	lower := labelScalar(int(seedLabel))
	defer lower.Close()
	upper := lower.Clone()
	defer upper.Close()
	component := gocv.NewMat()
	defer component.Close()
	gocv.InRange(labelsMat, lower, upper, &component)
	return component
}

// RefineRoomMask trims flood-fill leaks using geodesic distance from the seed.
func RefineRoomMask(rawMask gocv.Mat, seed image.Point) (gocv.Mat, bool) {
	dist := GeodesicDistance(rawMask, seed)
	valid := make([]int, 0)
	for i, d := range dist {
		if d >= 0 && rawMask.GetUCharAt(i/rawMask.Cols(), i%rawMask.Cols()) != 0 {
			valid = append(valid, d)
		}
	}
	if len(valid) == 0 {
		return rawMask.Clone(), true
	}

	rawCount := gocv.CountNonZero(rawMask)
	cutoff94 := int(percentile(valid, 94))
	kept := 0
	for i, d := range dist {
		if d >= 0 && d <= cutoff94 {
			y, x := i/rawMask.Cols(), i%rawMask.Cols()
			if rawMask.GetUCharAt(y, x) != 0 {
				kept++
			}
		}
	}
	leakRatio := 1.0 - float64(kept)/float64(max(rawCount, 1))
	if leakRatio <= 0.04 {
		return rawMask.Clone(), false
	}

	pct := 88
	if leakRatio <= 0.04 {
		pct = 90
	}
	cutoff := int(percentile(valid, float64(pct)))

	trimmed := gocv.NewMatWithSizeFromScalar(gocv.NewScalar(0, 0, 0, 0), rawMask.Rows(), rawMask.Cols(), gocv.MatTypeCV8U)
	for i, d := range dist {
		if d >= 0 && d <= cutoff {
			y, x := i/rawMask.Cols(), i%rawMask.Cols()
			if rawMask.GetUCharAt(y, x) != 0 {
				trimmed.SetUCharAt(y, x, 255)
			}
		}
	}
	refined := KeepSeedComponent(trimmed, seed)
	trimmed.Close()

	refinedCount := gocv.CountNonZero(refined)
	removedRatio := 1.0 - float64(refinedCount)/float64(max(rawCount, 1))
	return refined, removedRatio > 0.05
}

// ExpandRoomToStalls includes connected toilet stalls in the same WC room mask.
func ExpandRoomToStalls(
	roomMask, structuralWalls gocv.Mat,
	seed image.Point,
	interiorClose, zonePad, partitionMaxArea, bridgeClose int,
) gocv.Mat {
	h, w := roomMask.Rows(), roomMask.Cols()
	bounds, ok := maskBounds(roomMask)
	if !ok {
		return roomMask.Clone()
	}

	x1 := max(0, bounds.Min.X-zonePad)
	x2 := min(w, bounds.Max.X+zonePad)
	y1 := max(0, bounds.Min.Y-zonePad)
	y2 := min(h, bounds.Max.Y+zonePad)

	zone := gocv.NewMatWithSizeFromScalar(gocv.NewScalar(0, 0, 0, 0), h, w, gocv.MatTypeCV8U)
	zoneROI := zone.Region(image.Rect(x1, y1, x2, y2))
	white := gocv.NewMatWithSize(zoneROI.Rows(), zoneROI.Cols(), gocv.MatTypeCV8U)
	white.SetTo(gocv.NewScalar(255, 255, 255, 0))
	white.CopyTo(&zoneROI)
	white.Close()

	walls := structuralWalls.Clone()
	labelsMat := gocv.NewMat()
	stats := gocv.NewMat()
	centroids := gocv.NewMat()
	defer labelsMat.Close()
	defer stats.Close()
	defer centroids.Close()

	nLabels := gocv.ConnectedComponentsWithStats(walls, &labelsMat, &stats, &centroids)
	for i := 1; i < nLabels; i++ {
		area := int(stats.GetIntAt(i, int(gocv.CC_STAT_AREA)))
		if area > partitionMaxArea {
			continue
		}
		lower := labelScalar(i)
		upper := lower.Clone()
		component := gocv.NewMat()
		gocv.InRange(labelsMat, lower, upper, &component)
		lower.Close()
		upper.Close()

		overlap := gocv.NewMat()
		gocv.BitwiseAnd(component, zone, &overlap)
		overlapCount := gocv.CountNonZero(overlap)
		overlap.Close()
		if overlapCount > area*7/10 {
			inverted := gocv.NewMat()
			gocv.BitwiseNot(component, &inverted)
			gocv.BitwiseAnd(walls, inverted, &walls)
			inverted.Close()
		}
		component.Close()
	}
	zone.Close()

	fillable := gocv.NewMat()
	gocv.BitwiseNot(walls, &fillable)
	walls.Close()

	expanded := FloodFillRoom(fillable, seed, 5, 5)
	fillable.Close()
	expanded = FillInteriorGaps(expanded, interiorClose)

	if bridgeClose > 0 {
		kernel := gocv.GetStructuringElement(gocv.MorphEllipse, image.Pt(bridgeClose, bridgeClose))
		bridged := gocv.NewMat()
		gocv.MorphologyEx(expanded, &bridged, gocv.MorphClose, kernel)
		kernel.Close()
		expanded.Close()
		expanded = bridged
	}

	compLabels := gocv.NewMat()
	defer compLabels.Close()
	gocv.ConnectedComponents(expanded, &compLabels)
	seedLabel := compLabels.GetIntAt(seed.Y, seed.X)
	out := gocv.NewMatWithSizeFromScalar(gocv.NewScalar(0, 0, 0, 0), h, w, gocv.MatTypeCV8U)
	lower := labelScalar(int(seedLabel))
	defer lower.Close()
	upper := lower.Clone()
	defer upper.Close()
	gocv.InRange(compLabels, lower, upper, &out)
	expanded.Close()
	return out
}

// SegmentRooms runs the full bathroom room segmentation pipeline.
func SegmentRooms(imagePath string, opts SegmentOptions) (*SegmentationResult, error) {
	img := gocv.IMRead(imagePath, gocv.IMReadColor)
	if img.Empty() {
		return nil, fmt.Errorf("could not read image: %s", imagePath)
	}
	defer img.Close()

	gray := gocv.NewMat()
	defer gray.Close()
	gocv.CvtColor(img, &gray, gocv.ColorBGRToGray)

	var fillable, thresh, structural gocv.Mat
	if opts.UseThresh {
		fillable, thresh, structural = BuildFillMaskFromThresh(gray, opts.Threshold, opts.MinWallArea, opts.OutputDir)
		fmt.Printf("Using thresh-based fill mask (min_wall_area=%d)\n", opts.MinWallArea)
	} else {
		fillable = BuildWalkableMask(gray, opts.Threshold)
		thresh = BuildThreshWallMask(gray, opts.Threshold)
		structural = RemoveSmallWallLines(thresh, opts.MinWallArea)
		fmt.Println("Using legacy walkable mask")
	}
	defer fillable.Close()
	defer thresh.Close()
	defer structural.Close()

	imgH, imgW := img.Rows(), img.Cols()
	imgArea := imgH * imgW
	fullPage := imgArea > 800_000
	roiRadius := 0
	if fullPage {
		roiRadius = RoiRadiusForImage(imgH, imgW, opts.MaxAreaRatio)
	}

	var minArea, maxArea int
	if fullPage {
		minArea = max(8_000, int(float64(imgArea)*0.001))
		maxArea = int(float64(imgArea) * 0.05)
	} else {
		minArea = int(float64(imgArea) * opts.MinAreaRatio)
		maxArea = int(float64(imgArea) * opts.MaxAreaRatio)
	}

	words, err := ocr.RunTSV(imagePath)
	if err != nil {
		return nil, fmt.Errorf("OCR failed: %w", err)
	}
	foundLabels := labels.FindBathroomLabels(words, imgW, imgH)

	fmt.Printf("Found %d bathroom label candidate(s)\n", len(foundLabels))
	if fullPage {
		fmt.Printf("Full-page mode: label-local ROI radius=%dpx\n", roiRadius)
	}

	roomsDir := filepath.Join(opts.OutputDir, "rooms")
	if err := os.MkdirAll(roomsDir, 0o755); err != nil {
		return nil, err
	}

	result := &SegmentationResult{SourceImage: imagePath}
	var pending []pendingRoom
	var usedMasks []gocv.Mat
	defer func() {
		for _, m := range usedMasks {
			m.Close()
		}
	}()

	loDiff := opts.LoDiff
	if loDiff == 0 {
		loDiff = 5
	}
	upDiff := opts.UpDiff
	if upDiff == 0 {
		upDiff = 5
	}

	for idx, label := range foundLabels {
		if fullPage && label.Source == "area_validated" {
			fmt.Printf("  [%s] Skipped (area_validated on full-page blueprint)\n", label.RoomCode)
			continue
		}

		fillableLocal := fillable
		wallsLocal := structural
		var fillableROIMat, wallsROIMat gocv.Mat
		if roiRadius > 0 {
			fillableROIMat = ConstrainFillableToROI(fillable, label.CX, label.CY, roiRadius)
			wallsROIMat = ConstrainWallsToROI(structural, label.CX, label.CY, roiRadius)
			fillableLocal = fillableROIMat
			wallsLocal = wallsROIMat
		}

		maxSeedRadius := 100
		if roiRadius > 0 {
			maxSeedRadius = roiRadius
		}
		seed, ok := FindFloodSeed(fillableLocal, label.CX, label.CY, maxSeedRadius)
		if !ok {
			name := label.RoomCode
			if name == "" {
				name = label.LabelText
			}
			fmt.Printf("  [%s] No walkable seed found — skipped\n", name)
			if roiRadius > 0 {
				fillableROIMat.Close()
				wallsROIMat.Close()
			}
			continue
		}

		roomMask := FloodFillRoom(fillableLocal, seed, loDiff, upDiff)
		gapFilled := FillInteriorGaps(roomMask, opts.InteriorClose)
		roomMask.Close()
		roomMask = gapFilled

		if opts.UseThresh {
			expanded := ExpandRoomToStalls(
				roomMask, wallsLocal, seed,
				opts.InteriorClose, 60, opts.PartitionMaxArea, opts.BridgeClose,
			)
			roomMask.Close()
			roomMask = expanded
		}

		if roiRadius > 0 {
			fillableROIMat.Close()
			wallsROIMat.Close()
		}

		areaPx := gocv.CountNonZero(roomMask)
		skipOverlap := false
		for _, prev := range usedMasks {
			overlap := gocv.NewMat()
			gocv.BitwiseAnd(roomMask, prev, &overlap)
			overlapPx := gocv.CountNonZero(overlap)
			overlap.Close()
			if overlapPx > areaPx/2 {
				fmt.Printf("  [%s] Overlaps with existing room — skipped\n", label.RoomCode)
				roomMask.Close()
				skipOverlap = true
				break
			}
		}
		if skipOverlap {
			continue
		}

		if areaPx < minArea || areaPx > maxArea {
			name := label.RoomCode
			if name == "" {
				name = label.LabelText
			}
			fmt.Printf("  [%s] Area %dpx outside [%d, %d] — skipped\n", name, areaPx, minArea, maxArea)
			roomMask.Close()
			continue
		}

		rawMask := roomMask.Clone()
		boundaryUncertain := false
		if areaPx > maxArea/2 {
			refined, uncertain := RefineRoomMask(rawMask, seed)
			roomMask.Close()
			roomMask = refined
			boundaryUncertain = uncertain
		}
		rawMask.Close()
		areaPx = gocv.CountNonZero(roomMask)
		if areaPx < minArea {
			fmt.Printf("  [%s] Too small after refinement (%dpx) — skipped\n", label.RoomCode, areaPx)
			roomMask.Close()
			continue
		}

		usedMasks = append(usedMasks, roomMask.Clone())

		polygon, bbox := ExtractPolygon(roomMask)
		roomID := label.RoomCode
		if roomID == "" {
			roomID = fmt.Sprintf("room_%d", idx+1)
		}

		roomType, typeConf := InferRoomType(words, imagePath, label.CX, label.CY, roomID)
		if label.LabelText != "" && label.LabelText != "WC" && label.LabelText != "WC/" {
			roomType = label.LabelText
			typeConf = max(typeConf, label.Confidence)
		}

		cropPath := filepath.Join(roomsDir, fmt.Sprintf("room_%s.png", roomID))
		maskPath := filepath.Join(roomsDir, fmt.Sprintf("room_%s_mask.png", roomID))
		if err := ExportRoomCrop(img, roomMask, bbox, cropPath, 8); err != nil {
			roomMask.Close()
			return nil, err
		}
		gocv.IMWrite(maskPath, roomMask)

		confidence := ComputeConfidence(label, roomType, true, boundaryUncertain, typeConf)
		review := ComputeReviewStatus(areaPx, minArea, maxArea, boundaryUncertain, roomType, label)

		seg := models.RoomSegment{
			RoomID:            roomID,
			RoomType:          roomType,
			Confidence:        confidence,
			ReviewStatus:      review,
			BBox:              bbox,
			Polygon:           polygon,
			CropPath:          cropPath,
			MaskPath:          maskPath,
			BoundaryUncertain: boundaryUncertain,
		}
		result.Rooms = append(result.Rooms, seg)
		pending = append(pending, pendingRoom{
			seg: seg, mask: roomMask, seed: seed, label: label, areaPx: areaPx,
		})

		fmt.Printf(
			"  [%s] %s | area=%dpx | conf=%.3f | status=%s | boundary=%s\n",
			roomID, roomType, areaPx, confidence, review,
			boundaryStatus(boundaryUncertain),
		)
	}

	RefinePairedRoomTypes(result.Rooms)

	annotated := img.Clone()
	defer annotated.Close()
	for i := range pending {
		p := &pending[i]
		p.seg.Confidence = ComputeConfidence(
			p.label, p.seg.RoomType, true, p.seg.BoundaryUncertain, p.label.Confidence,
		)
		p.seg.ReviewStatus = ComputeReviewStatus(
			p.areaPx, minArea, maxArea, p.seg.BoundaryUncertain, p.seg.RoomType, p.label,
		)
		result.Rooms[i] = p.seg

		color := reviewColor(p.seg.ReviewStatus)
		overlay := annotated.Clone()
		paintMaskColor(&overlay, p.mask, color)
		blended := gocv.NewMat()
		gocv.AddWeighted(overlay, 0.40, annotated, 0.60, 0, &blended)
		overlay.Close()
		annotated.Close()
		annotated = blended

		gocv.Circle(&annotated, p.seed, 4, color, -1)
		gocv.PutText(
			&annotated,
			fmt.Sprintf("%s %s", p.seg.RoomID, p.seg.RoomType),
			image.Pt(p.seed.X+8, p.seed.Y-8),
			gocv.FontHersheySimplex,
			0.45,
			color,
			1,
		)

		fmt.Printf(
			"  → %s %s | conf=%.3f | status=%s\n",
			p.seg.RoomID, p.seg.RoomType, p.seg.Confidence, p.seg.ReviewStatus,
		)
	}

	annotatedPath := filepath.Join(opts.OutputDir, "annotated_rooms.png")
	metadataPath := filepath.Join(opts.OutputDir, "rooms.json")
	gocv.IMWrite(annotatedPath, annotated)
	if err := WriteRoomsJSON(metadataPath, result.Rooms); err != nil {
		return nil, err
	}

	result.AnnotatedPath = annotatedPath
	result.MetadataPath = metadataPath

	fmt.Printf("\nSegmented %d room(s)\n", len(result.Rooms))
	fmt.Printf("Annotated blueprint: %s\n", annotatedPath)
	fmt.Printf("Room metadata:       %s\n", metadataPath)
	fmt.Printf("Room crops:          %s/\n", roomsDir)

	for _, p := range pending {
		p.mask.Close()
	}
	return result, nil
}

func paintMaskColor(dst *gocv.Mat, mask gocv.Mat, c color.RGBA) {
	colorMat := gocv.NewMatWithSizeFromScalar(
		gocv.NewScalar(float64(c.B), float64(c.G), float64(c.R), 0),
		dst.Rows(), dst.Cols(), gocv.MatTypeCV8UC3,
	)
	defer colorMat.Close()
	colorMat.CopyToWithMask(dst, mask)
}

func reviewColor(status string) color.RGBA {
	switch status {
	case "green":
		return color.RGBA{B: 0, G: 255, R: 0, A: 255}
	case "yellow":
		return color.RGBA{B: 0, G: 255, R: 255, A: 255}
	default:
		return color.RGBA{B: 0, G: 0, R: 255, A: 255}
	}
}

func boundaryStatus(uncertain bool) string {
	if uncertain {
		return "uncertain"
	}
	return "ok"
}

func markVisited(visited []bool, w int, p image.Point) {
	visited[p.Y*w+p.X] = true
}

func maskBounds(mask gocv.Mat) (image.Rectangle, bool) {
	idx := gocv.NewMat()
	defer idx.Close()
	gocv.FindNonZero(mask, &idx)
	if idx.Empty() || idx.Rows() == 0 {
		return image.Rectangle{}, false
	}
	minX, minY := math.MaxInt, math.MaxInt
	maxX, maxY := 0, 0
	for i := 0; i < idx.Rows(); i++ {
		v := idx.GetVeciAt(i, 0)
		x, y := int(v[0]), int(v[1])
		if x < minX {
			minX = x
		}
		if y < minY {
			minY = y
		}
		if x > maxX {
			maxX = x
		}
		if y > maxY {
			maxY = y
		}
	}
	return image.Rect(minX, minY, maxX+1, maxY+1), true
}

func labelScalar(label int) gocv.Mat {
	return gocv.NewMatWithSizeFromScalar(
		gocv.NewScalar(float64(label), 0, 0, 0), 1, 1, gocv.MatTypeCV32S,
	)
}

func percentile(values []int, pct float64) float64 {
	if len(values) == 0 {
		return 0
	}
	sorted := append([]int(nil), values...)
	for i := 0; i < len(sorted); i++ {
		for j := i + 1; j < len(sorted); j++ {
			if sorted[j] < sorted[i] {
				sorted[i], sorted[j] = sorted[j], sorted[i]
			}
		}
	}
	rank := (pct / 100.0) * float64(len(sorted)-1)
	lo := int(math.Floor(rank))
	hi := int(math.Ceil(rank))
	if lo == hi {
		return float64(sorted[lo])
	}
	weight := rank - float64(lo)
	return float64(sorted[lo])*(1-weight) + float64(sorted[hi])*weight
}

func abs(x int) int {
	if x < 0 {
		return -x
	}
	return x
}
