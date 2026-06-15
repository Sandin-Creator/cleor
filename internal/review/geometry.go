package review

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"strings"

	"github.com/cleor/cleor/pkg/models"
)

const (
	minSegmentBBoxW      = 120
	minSegmentBBoxH      = 120
	fixtureClusterDist   = 380
	labelFixtureNearDist = 420
	fixtureBBoxPad       = 80
	smallLabelBBoxMax    = 120
	unidentifiedLabelFI  = "WC ilman tunnusta"
)

// RoomGeometry holds wall/segment-derived room bounds for review import.
type RoomGeometry struct {
	BBox        [4]int
	Polygon     [][2]int
	FromSegment bool
}

type fixtureCluster struct {
	Fixtures []models.FixtureMarker
	BBox     [4]int
	CenterX  int
	CenterY  int
}

// LoadRoomGeometry reads segment pipeline rooms.json (bbox + polygon per room).
func LoadRoomGeometry(path string) (map[string]RoomGeometry, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	var rooms []struct {
		RoomID  string   `json:"room_id"`
		BBox    [4]int   `json:"bbox"`
		Polygon [][2]int `json:"polygon"`
	}
	if err := json.Unmarshal(data, &rooms); err != nil {
		return nil, err
	}
	out := make(map[string]RoomGeometry, len(rooms))
	for _, r := range rooms {
		rid := strings.ToUpper(strings.TrimSpace(r.RoomID))
		if rid == "" {
			continue
		}
		out[rid] = RoomGeometry{
			BBox:        r.BBox,
			Polygon:     r.Polygon,
			FromSegment: true,
		}
	}
	return out, nil
}

// LoadRoomPolygons returns only polygons from rooms.json (legacy helper).
func LoadRoomPolygons(path string) (map[string][][2]int, error) {
	geo, err := LoadRoomGeometry(path)
	if err != nil || geo == nil {
		return nil, err
	}
	out := make(map[string][][2]int, len(geo))
	for rid, g := range geo {
		if len(g.Polygon) >= 3 {
			out[rid] = g.Polygon
		}
	}
	return out, nil
}

func resolveRoomGeometry(rid string, h models.LabelHighlight, geoMap map[string]RoomGeometry) RoomGeometry {
	var out RoomGeometry
	if g, ok := geoMap[strings.ToUpper(rid)]; ok {
		out = g
	}
	if len(h.Polygon) >= 3 {
		out.Polygon = h.Polygon
	}
	if !out.FromSegment && isValidImportBBox(h.BBox) {
		out.BBox = EnsureRoomBBox(h.BBox)
	} else if out.FromSegment && !isValidImportBBox(out.BBox) && isValidImportBBox(h.BBox) {
		out.BBox = EnsureRoomBBox(h.BBox)
	}
	return out
}

// HasValidRoomBoundary reports whether geometry is good enough for an unidentified room.
func HasValidRoomBoundary(geom RoomGeometry) bool {
	if len(geom.Polygon) >= 3 {
		return true
	}
	if geom.FromSegment && isValidImportBBox(geom.BBox) {
		return geom.BBox[2] >= minSegmentBBoxW && geom.BBox[3] >= minSegmentBBoxH
	}
	return false
}

// HasFixtureClusterBoundary reports whether fixtures define a plausible room extent.
func HasFixtureClusterBoundary(fixtures []models.FixtureMarker) bool {
	usable := 0
	for _, f := range fixtures {
		if isUsableFixtureDetection(f) {
			usable++
		}
	}
	return usable > 0
}

func unionBBox(a, b [4]int) [4]int {
	if !isValidImportBBox(a) {
		return b
	}
	if !isValidImportBBox(b) {
		return a
	}
	x1 := minInt(a[0], b[0])
	y1 := minInt(a[1], b[1])
	x2 := maxInt(a[0]+a[2], b[0]+b[2])
	y2 := maxInt(a[1]+a[3], b[1]+b[3])
	return [4]int{x1, y1, x2 - x1, y2 - y1}
}

func bboxContainsPoint(bbox [4]int, x, y int) bool {
	if !isValidImportBBox(bbox) {
		return false
	}
	return x >= bbox[0] && x <= bbox[0]+bbox[2] && y >= bbox[1] && y <= bbox[1]+bbox[3]
}

func bboxContainsAllFixtures(bbox [4]int, fixtures []models.FixtureMarker) bool {
	if !isValidImportBBox(bbox) || len(fixtures) == 0 {
		return false
	}
	for _, f := range fixtures {
		if !isUsableFixtureDetection(f) {
			continue
		}
		if !bboxContainsPoint(bbox, f.X, f.Y) {
			return false
		}
	}
	return true
}

// RoomBBoxFromFixturesAndLabel picks a review bbox that contains detected fixtures.
func RoomBBoxFromFixturesAndLabel(geom RoomGeometry, fixtures []models.FixtureMarker, labelBBox [4]int) [4]int {
	usable := make([]models.FixtureMarker, 0, len(fixtures))
	for _, f := range fixtures {
		if isUsableFixtureDetection(f) {
			usable = append(usable, f)
		}
	}

	if len(usable) > 0 {
		fb := clusterBBox(usable, fixtureBBoxPad)
		if isValidImportBBox(labelBBox) {
			return unionBBox(EnsureRoomBBox(fb), labelBBox)
		}
		return EnsureRoomBBox(fb)
	}

	if geom.FromSegment && isValidImportBBox(geom.BBox) {
		return geom.BBox
	}
	if isValidImportBBox(geom.BBox) {
		return geom.BBox
	}
	return EnsureRoomBBox(labelBBox)
}

func fixturesNearPoint(x, y int, meta models.AnnotationMetadata, maxDist float64) []models.FixtureMarker {
	if x == 0 && y == 0 {
		return nil
	}
	out := make([]models.FixtureMarker, 0)
	for _, f := range meta.Fixtures {
		if f.Location != "" && f.Location != "inside_bathroom" {
			continue
		}
		if !isUsableFixtureDetection(f) {
			continue
		}
		if math.Hypot(float64(f.X-x), float64(f.Y-y)) <= maxDist {
			out = append(out, f)
		}
	}
	return out
}

func fixturesNearLabel(h models.LabelHighlight, meta models.AnnotationMetadata) []models.FixtureMarker {
	cx, cy := highlightCenter(h)
	return fixturesNearPoint(cx, cy, meta, labelFixtureNearDist)
}

func unclaimedFixturesNearLabel(h models.LabelHighlight, meta models.AnnotationMetadata, claimedValid map[string]bool) []models.FixtureMarker {
	nearby := fixturesNearLabel(h, meta)
	if len(nearby) == 0 {
		return nil
	}
	out := make([]models.FixtureMarker, 0, len(nearby))
	for _, f := range nearby {
		rid := strings.ToUpper(strings.TrimSpace(f.RoomID))
		if rid == "" {
			rid = strings.ToUpper(strings.TrimSpace(f.AreaID))
		}
		// Fixture already tied to a known room code — not evidence for a new unidentified WC.
		if IsValidImportRoomID(rid) {
			continue
		}
		if claimedValid[rid] {
			continue
		}
		out = append(out, f)
	}
	return out
}

func findSegmentGeometryForPoint(x, y int, geoMap map[string]RoomGeometry) (string, RoomGeometry) {
	bestID := ""
	best := RoomGeometry{}
	bestArea := math.MaxInt32
	for rid, g := range geoMap {
		if len(g.Polygon) >= 3 && pointInPolygon(x, y, g.Polygon) {
			area := g.BBox[2] * g.BBox[3]
			if area > 0 && area < bestArea {
				bestArea = area
				bestID = rid
				best = g
			}
		} else if pointInBBox(x, y, g.BBox) {
			area := g.BBox[2] * g.BBox[3]
			if area > 0 && area < bestArea {
				bestArea = area
				bestID = rid
				best = g
			}
		}
	}
	return bestID, best
}

func pointInBBox(x, y int, bbox [4]int) bool {
	if !isValidImportBBox(bbox) {
		return false
	}
	return x >= bbox[0] && x <= bbox[0]+bbox[2] && y >= bbox[1] && y <= bbox[1]+bbox[3]
}

func nextUnidentifiedRoomID(seen map[string]bool) string {
	for n := 1; ; n++ {
		rid := fmt.Sprintf("WC-U%d", n)
		if !seen[rid] {
			return rid
		}
	}
}

func clusterBBox(fixtures []models.FixtureMarker, pad int) [4]int {
	if len(fixtures) == 0 {
		return [4]int{}
	}
	minX, minY := fixtures[0].X, fixtures[0].Y
	maxX, maxY := minX, minY
	for _, f := range fixtures[1:] {
		if f.X < minX {
			minX = f.X
		}
		if f.Y < minY {
			minY = f.Y
		}
		if f.X > maxX {
			maxX = f.X
		}
		if f.Y > maxY {
			maxY = f.Y
		}
	}
	return [4]int{minX - pad, minY - pad, (maxX - minX) + pad*2, (maxY - minY) + pad*2}
}

func findUnassignedFixtureClusters(meta models.AnnotationMetadata, covered map[string]bool) []fixtureCluster {
	unassigned := make([]models.FixtureMarker, 0)
	for _, f := range meta.Fixtures {
		if f.Location != "" && f.Location != "inside_bathroom" {
			continue
		}
		if !hasFixtureCoordinates(f) {
			continue
		}
		rid := strings.ToUpper(strings.TrimSpace(f.RoomID))
		if rid == "" {
			rid = strings.ToUpper(strings.TrimSpace(f.AreaID))
		}
		if IsValidImportRoomID(rid) && covered[rid] {
			continue
		}
		unassigned = append(unassigned, f)
	}
	if len(unassigned) == 0 {
		return nil
	}

	used := make([]bool, len(unassigned))
	var clusters []fixtureCluster
	for i, seed := range unassigned {
		if used[i] {
			continue
		}
		cluster := []models.FixtureMarker{seed}
		used[i] = true
		cx, cy := seed.X, seed.Y
		for j, other := range unassigned {
			if used[j] {
				continue
			}
			if math.Hypot(float64(other.X-cx), float64(other.Y-cy)) <= fixtureClusterDist {
				cluster = append(cluster, other)
				used[j] = true
			}
		}
		if len(cluster) == 0 {
			continue
		}
		bbox := clusterBBox(cluster, 48)
		cl := fixtureCluster{
			Fixtures: cluster,
			BBox:     bbox,
			CenterX:  bbox[0] + bbox[2]/2,
			CenterY:  bbox[1] + bbox[3]/2,
		}
		clusters = append(clusters, cl)
	}
	return clusters
}

func markersFromFixtureCluster(roomID string, fixtures []models.FixtureMarker) []models.ReviewMarker {
	typeIdx := map[string]int{}
	markers := make([]models.ReviewMarker, 0, len(fixtures))
	for _, f := range fixtures {
		if !isUsableFixtureDetection(f) {
			continue
		}
		i := typeIdx[f.Type]
		typeIdx[f.Type] = i + 1
		markers = append(markers, models.ReviewMarker{
			ID:         fmt.Sprintf("det-%s-%s-%d", roomID, f.Type, i),
			Type:       f.Type,
			X:          f.X,
			Y:          f.Y,
			Confidence: f.Confidence,
			Source:     "ai",
			RoomID:     roomID,
		})
	}
	return markers
}

// validateMarkersInRoom clamps markers inside room geometry when real boundaries exist.
func validateMarkersInRoom(markers []models.ReviewMarker, geom RoomGeometry) ([]models.ReviewMarker, bool) {
	if len(markers) == 0 {
		return markers, false
	}
	hasRealBoundary := len(geom.Polygon) >= 3 || (geom.FromSegment && isValidImportBBox(geom.BBox) && geom.BBox[2] >= minSegmentBBoxW && geom.BBox[3] >= minSegmentBBoxH)
	if !hasRealBoundary {
		return markers, false
	}
	needsReview := false
	out := make([]models.ReviewMarker, len(markers))
	for i, m := range markers {
		out[i] = m
		inside := false
		if len(geom.Polygon) >= 3 {
			inside = pointInPolygon(m.X, m.Y, geom.Polygon)
		} else if isValidImportBBox(geom.BBox) {
			inside = pointInBBox(m.X, m.Y, geom.BBox)
		} else {
			continue
		}
		if inside {
			continue
		}
		nx, ny := clampPointToRoom(m.X, m.Y, geom)
		out[i].X = nx
		out[i].Y = ny
		needsReview = true
	}
	return out, needsReview
}

func clampPointToRoom(x, y int, geom RoomGeometry) (int, int) {
	if len(geom.Polygon) >= 3 {
		if pointInPolygon(x, y, geom.Polygon) {
			return x, y
		}
		cx, cy := polygonCentroid(geom.Polygon)
		return cx, cy
	}
	if isValidImportBBox(geom.BBox) {
		pad := 12
		b := geom.BBox
		return clampInt(x, b[0]+pad, b[0]+b[2]-pad), clampInt(y, b[1]+pad, b[1]+b[3]-pad)
	}
	return x, y
}

func polygonCentroid(polygon [][2]int) (int, int) {
	if len(polygon) == 0 {
		return 0, 0
	}
	sumX, sumY := 0, 0
	for _, p := range polygon {
		sumX += p[0]
		sumY += p[1]
	}
	return sumX / len(polygon), sumY / len(polygon)
}

func logImportLabel(h models.LabelHighlight, rid string) {
	fmt.Fprintf(os.Stderr,
		"[review-import] label %q room_id=%q resolved=%q source=%s bbox=%v\n",
		h.Label, h.RoomID, rid, h.Source, h.BBox,
	)
}

func logImportRoomCreated(rid, label string, geom RoomGeometry, source string) {
	fmt.Fprintf(os.Stderr,
		"[review-import] created room %s (%s) source=%s segment=%v bbox=%v polygon_pts=%d\n",
		rid, label, source, geom.FromSegment, geom.BBox, len(geom.Polygon),
	)
}
