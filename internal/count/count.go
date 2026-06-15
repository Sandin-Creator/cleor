package count

import (
	"encoding/json"
	"fmt"
	"math"
	"mime"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/cleor/cleor/internal/config"
	"github.com/cleor/cleor/internal/vision"
	"github.com/cleor/cleor/pkg/models"
)

var fixtureTypes = []string{"toilet", "urinal", "sink", "shower", "floor_drain"}

const toiletPrompt = `You are analyzing an architectural floor plan crop of a bathroom (Finnish blueprint style).

Room ID: %s
Room type: %s

Count ONLY toilet and urinal symbols:
- toilet: top-down U-shaped or oval bowl with rectangular tank behind it; may be labeled "c1" or "C1"
- urinal: wall-mounted narrow basin against a wall

A WC room often has multiple toilet stalls — count every separate bowl/tank symbol.
Search the entire image including corners and edges. Count partial symbols at crop boundaries.
Do NOT count sinks, crosses inside oval basins, or drain marks on counters.

Return ONLY valid JSON:
{
  "fixtures": [{"type": "toilet", "count": 2, "confidence": 0.9}],
  "notes": "optional short note"
}
`

const sinkPrompt = `You are analyzing an architectural floor plan crop of a bathroom (Finnish blueprint style).

Room ID: %s
Room type: %s

Count ALL sink / washbasin symbols in this room. A WC room often has 2-4 sinks.

Count every distinct basin — each symbol below is ONE sink:

1. **Vanity/counter sink:** large oval or circle with a cross (+) inside, often grouped on a wall or counter
2. **Stall sink:** small rectangular basin mounted on a wall inside a toilet stall, usually next to the toilet bowl
3. **Compact basin:** small rectangle with a circle or faucet mark inside

Search the ENTIRE crop:
- Check inside every toilet stall/compartment (c1 areas) for small wall-mounted basins
- Check common areas and walls for larger oval/circular vanity sinks
- Count each symbol separately even if styles differ (rectangular + oval = multiple sinks)

Rules:
- Only count sinks clearly visible in THIS crop — do not infer fixtures outside the image
- A small rectangle next to a toilet bowl may be a stall sink — count it only if it is clearly a separate basin, not the toilet tank
- Do NOT count toilet tanks, bowls, or urinals as sinks

Return ONLY valid JSON:
{
  "fixtures": [{"type": "sink", "count": 3, "confidence": 0.9}],
  "notes": "brief note listing what you found"
}
`

// RoomRecord is one entry in rooms.json from segment_rooms.py.
type RoomRecord struct {
	RoomID              string                `json:"room_id"`
	RoomType            string                `json:"room_type"`
	Confidence          float64               `json:"confidence,omitempty"`
	ReviewStatus        string                `json:"review_status"`
	BBox                [4]int                `json:"bbox,omitempty"`
	Polygon             [][2]int              `json:"polygon,omitempty"`
	CropPath            string                `json:"crop_path"`
	MaskPath            string                `json:"mask_path,omitempty"`
	Fixtures            []models.FixtureCount `json:"fixtures,omitempty"`
	FixtureNotes        string                `json:"fixture_notes,omitempty"`
	FixturesNeedsReview bool                  `json:"fixtures_needs_review,omitempty"`
	FixturesSource      string                `json:"fixtures_source,omitempty"`
}

// RoomFixtureResult is the Gemini count result for one room crop.
type RoomFixtureResult struct {
	RoomID      string
	RoomType    string
	CropPath    string
	Fixtures    []models.FixtureCount
	Notes       string
	NeedsReview bool
	Source      string
}

// Options configures the fixture counting pipeline.
type Options struct {
	RoomsJSONPath string
	OutputDir     string
	ModelName     string
	APIKey        string
	SkipIfNoKey   bool
}

// CountFixtures reads rooms.json, counts fixtures per crop via Gemini, and writes results back.
func CountFixtures(opts Options) ([]RoomFixtureResult, error) {
	roomsPath := opts.RoomsJSONPath
	if roomsPath == "" {
		roomsPath = "output/rooms.json"
	}
	if _, err := os.Stat(roomsPath); err != nil {
		return nil, fmt.Errorf("rooms.json not found: %s", roomsPath)
	}

	key := opts.APIKey
	if key == "" {
		key = config.ResolveAPIKey("gemini", "")
	}
	if key == "" {
		if opts.SkipIfNoKey {
			fmt.Println("Skipping fixture counting (GEMINI_API_KEY not set)")
			return nil, nil
		}
		return nil, fmt.Errorf("GEMINI_API_KEY not set. Export your API key:\n  export GEMINI_API_KEY=your_key_here")
	}

	model := opts.ModelName
	if model == "" {
		model = config.DefaultVisionModel("gemini")
	}

	outputDir := opts.OutputDir
	if outputDir == "" {
		outputDir = "output"
	}
	if err := os.MkdirAll(outputDir, 0o755); err != nil {
		return nil, err
	}

	data, err := os.ReadFile(roomsPath)
	if err != nil {
		return nil, err
	}
	var rooms []RoomRecord
	if err := json.Unmarshal(data, &rooms); err != nil {
		return nil, err
	}

	baseDir := resolveBaseDir(roomsPath)
	var results []RoomFixtureResult

	for i := range rooms {
		room := &rooms[i]
		if room.ReviewStatus == "red" {
			fmt.Printf("  [%s] Skipped (review_status=red)\n", room.RoomID)
			continue
		}

		cropPath := resolvePath(room.CropPath, baseDir)
		if _, err := os.Stat(cropPath); err != nil {
			fmt.Printf("  [%s] Crop missing: %s — skipped\n", room.RoomID, cropPath)
			continue
		}

		roomType := room.RoomType
		if roomType == "" {
			roomType = "Unknown"
		}

		fmt.Printf("  [%s] Counting fixtures in %s...\n", room.RoomID, filepath.Base(cropPath))
		result, err := callGemini(cropPath, room.RoomID, roomType, model, key)
		if err != nil {
			return results, err
		}
		results = append(results, result)

		room.Fixtures = make([]models.FixtureCount, len(result.Fixtures))
		for j, f := range result.Fixtures {
			room.Fixtures[j] = models.FixtureCount{
				Type:       f.Type,
				Count:      f.Count,
				Confidence: roundConfidence(f.Confidence),
			}
		}
		room.FixtureNotes = result.Notes
		room.FixturesNeedsReview = result.NeedsReview
		room.FixturesSource = result.Source

		summary := formatFixtureSummary(result.Fixtures)
		review := "ok"
		if result.NeedsReview {
			review = "review"
		}
		fmt.Printf("  [%s] %s (%s)\n", room.RoomID, summary, review)

		if err := writeRoomsJSON(roomsPath, rooms); err != nil {
			return results, err
		}
	}

	summary := buildSummary(results)
	summaryPath := filepath.Join(outputDir, "fixtures_summary.json")
	summaryData, err := json.MarshalIndent(summary, "", "  ")
	if err != nil {
		return results, err
	}
	if err := os.WriteFile(summaryPath, summaryData, 0o644); err != nil {
		return results, err
	}

	fmt.Printf("\nUpdated room metadata: %s\n", roomsPath)
	fmt.Printf("Fixture summary:      %s\n", summaryPath)
	return results, nil
}

func callGemini(imagePath, roomID, roomType, modelName, apiKey string) (RoomFixtureResult, error) {
	imageData, mimeType, err := loadImageBytes(imagePath)
	if err != nil {
		return RoomFixtureResult{}, err
	}

	toiletPayload, err := vision.GeminiGenerateJSON(
		modelName, apiKey,
		fmt.Sprintf(toiletPrompt, roomID, roomType),
		imageData, mimeType,
	)
	if err != nil {
		return RoomFixtureResult{}, err
	}

	sinkPayload, err := vision.GeminiGenerateJSON(
		modelName, apiKey,
		fmt.Sprintf(sinkPrompt, roomID, roomType),
		imageData, mimeType,
	)
	if err != nil {
		return RoomFixtureResult{}, err
	}

	fixtures := mergeFixtures(
		normalizeFixtures(fixturesFromPayload(toiletPayload)),
		normalizeFixtures(fixturesFromPayload(sinkPayload)),
	)

	notes := joinNotes(
		stringField(toiletPayload, "notes"),
		stringField(sinkPayload, "notes"),
	)

	lowConf := false
	for _, f := range fixtures {
		if f.Confidence < 0.6 {
			lowConf = true
			break
		}
	}
	needsReview := lowConf || len(fixtures) == 0

	return RoomFixtureResult{
		RoomID:      roomID,
		RoomType:    roomType,
		CropPath:    imagePath,
		Fixtures:    fixtures,
		Notes:       notes,
		NeedsReview: needsReview,
		Source:      "gemini",
	}, nil
}

func fixturesFromPayload(payload map[string]any) []map[string]any {
	raw, ok := payload["fixtures"].([]any)
	if !ok {
		return nil
	}
	var out []map[string]any
	for _, item := range raw {
		if obj, ok := item.(map[string]any); ok {
			out = append(out, obj)
		}
	}
	return out
}

func normalizeFixtures(raw []map[string]any) []models.FixtureCount {
	seen := map[string]bool{}
	var fixtures []models.FixtureCount

	for _, item := range raw {
		fixtureType := strings.ToLower(strings.TrimSpace(stringField(item, "type")))
		fixtureType = strings.ReplaceAll(fixtureType, " ", "_")
		if !isFixtureType(fixtureType) || seen[fixtureType] {
			continue
		}

		count := intField(item, "count")
		if count <= 0 {
			continue
		}

		confidence := floatField(item, "confidence")
		if confidence == 0 {
			confidence = 0.5
		}
		confidence = math.Max(0, math.Min(confidence, 1))

		fixtures = append(fixtures, models.FixtureCount{
			Type:       fixtureType,
			Count:      count,
			Confidence: confidence,
		})
		seen[fixtureType] = true
	}
	return fixtures
}

func mergeFixtures(lists ...[]models.FixtureCount) []models.FixtureCount {
	merged := map[string]models.FixtureCount{}
	for _, fixtures := range lists {
		for _, f := range fixtures {
			existing, ok := merged[f.Type]
			if !ok || f.Count > existing.Count {
				merged[f.Type] = f
			} else if f.Count == existing.Count && f.Confidence > existing.Confidence {
				merged[f.Type] = f
			}
		}
	}

	order := map[string]int{}
	for i, t := range fixtureTypes {
		order[t] = i
	}

	out := make([]models.FixtureCount, 0, len(merged))
	for _, f := range merged {
		out = append(out, f)
	}
	sort.Slice(out, func(i, j int) bool {
		oi, oki := order[out[i].Type]
		if !oki {
			oi = 99
		}
		oj, okj := order[out[j].Type]
		if !okj {
			oj = 99
		}
		return oi < oj
	})
	return out
}

func buildSummary(results []RoomFixtureResult) map[string]any {
	totals := map[string]int{}
	for _, t := range fixtureTypes {
		totals[t] = 0
	}

	byRoom := make([]map[string]any, 0, len(results))
	for _, result := range results {
		entryFixtures := make([]map[string]any, len(result.Fixtures))
		for i, f := range result.Fixtures {
			entryFixtures[i] = map[string]any{
				"type":       f.Type,
				"count":      f.Count,
				"confidence": roundConfidence(f.Confidence),
			}
			totals[f.Type] += f.Count
		}
		byRoom = append(byRoom, map[string]any{
			"room_id":      result.RoomID,
			"room_type":    result.RoomType,
			"fixtures":     entryFixtures,
			"needs_review": result.NeedsReview,
			"notes":        result.Notes,
		})
	}

	return map[string]any{
		"rooms_analyzed": len(results),
		"totals":         totals,
		"by_room":        byRoom,
	}
}

func resolveBaseDir(roomsPath string) string {
	parent := filepath.Dir(roomsPath)
	if filepath.Base(parent) == "output" {
		return filepath.Dir(parent)
	}
	wd, err := os.Getwd()
	if err != nil {
		return "."
	}
	return wd
}

func resolvePath(path, baseDir string) string {
	if filepath.IsAbs(path) {
		return path
	}
	return filepath.Clean(filepath.Join(baseDir, path))
}

func loadImageBytes(imagePath string) ([]byte, string, error) {
	data, err := os.ReadFile(imagePath)
	if err != nil {
		return nil, "", err
	}
	mimeType := mime.TypeByExtension(filepath.Ext(imagePath))
	if mimeType == "" {
		mimeType = "image/png"
	}
	return data, mimeType, nil
}

func writeRoomsJSON(path string, rooms []RoomRecord) error {
	data, err := json.MarshalIndent(rooms, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o644)
}

func formatFixtureSummary(fixtures []models.FixtureCount) string {
	if len(fixtures) == 0 {
		return "none detected"
	}
	parts := make([]string, len(fixtures))
	for i, f := range fixtures {
		parts[i] = fmt.Sprintf("%s=%d", f.Type, f.Count)
	}
	return strings.Join(parts, ", ")
}

func joinNotes(parts ...string) string {
	var notes []string
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p != "" {
			notes = append(notes, p)
		}
	}
	return strings.Join(notes, "; ")
}

func roundConfidence(v float64) float64 {
	return math.Round(v*1000) / 1000
}

func isFixtureType(t string) bool {
	for _, ft := range fixtureTypes {
		if ft == t {
			return true
		}
	}
	return false
}

func stringField(m map[string]any, key string) string {
	v, ok := m[key]
	if !ok {
		return ""
	}
	switch s := v.(type) {
	case string:
		return s
	default:
		return fmt.Sprint(v)
	}
}

func intField(m map[string]any, key string) int {
	v, ok := m[key]
	if !ok {
		return 0
	}
	switch n := v.(type) {
	case float64:
		return int(n)
	case json.Number:
		i, _ := n.Int64()
		return int(i)
	case int:
		return n
	case int64:
		return int(n)
	default:
		return 0
	}
}

func floatField(m map[string]any, key string) float64 {
	v, ok := m[key]
	if !ok {
		return 0
	}
	switch n := v.(type) {
	case float64:
		return n
	case json.Number:
		f, _ := n.Float64()
		return f
	case int:
		return float64(n)
	case int64:
		return float64(n)
	default:
		return 0
	}
}
