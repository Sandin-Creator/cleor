package vision

import (
	"encoding/json"
	"fmt"
	"math"
	"regexp"
	"strings"

	"github.com/cleor/cleor/internal/fixture"
	"github.com/cleor/cleor/internal/labels"
	"github.com/cleor/cleor/pkg/models"
)

const symbolGuide = `**Toilet:** top-down bowl (U-shape or oval) with rectangular tank behind it
**Sink:** washbasin — oval/circle with cross (+) inside, or small rectangular wall basin
**Urinal:** wall-mounted narrow basin against a wall`

func locatePrompt(roomLabels, expectedBlock string) string {
	return fmt.Sprintf(`You are an expert at reading Finnish architectural floor plans.

%s

## Your task
Analyze the FLOOR PLAN CROP below. Bathroom labels in this drawing: %s.

%s
Find EVERY toilet, sink, and urinal symbol visible in this crop.

For EACH fixture return:
- x_pct, y_pct: center of the symbol as percentage of THIS crop image (0=left/top, 100=right/bottom)
- confidence: 0.0–1.0
- room_id: nearest labeled room number if clear, else ""

Return ONLY valid JSON:
{
  "toilets": [{"x_pct": 25.0, "y_pct": 60.0, "confidence": 0.95, "room_id": "1017"}],
  "sinks": [{"x_pct": 40.0, "y_pct": 55.0, "confidence": 0.9, "room_id": "1017"}],
  "urinals": [{"x_pct": 70.0, "y_pct": 80.0, "confidence": 0.85, "room_id": "1018"}],
  "notes": "brief summary"
}`, symbolGuide, roomLabels, expectedBlock)
}

func refinePrompt(
	h models.LabelHighlight,
	roomMarkers []models.FixtureMarker,
	counts map[string]int,
	ox, oy, cw, ch int,
	roomID string,
) string {
	return fmt.Sprintf(`You are correcting fixture marker positions on a Finnish architectural floor plan.

%s

## Room
%s (room %s)

## Template matcher hints (approximate — may be 20–80px off)
%s

## Your task
Return the EXACT center of each real fixture symbol in this crop.
- Find exactly %d toilet(s), %d sink(s), and %d urinal(s).
- x_pct, y_pct: center as percentage of THIS crop (0=left/top, 100=right/bottom).
- room_id: "%s"

CRITICAL — do NOT place markers on room label text, dimensions, doors, or empty space.

Return ONLY valid JSON with toilets, sinks, urinals arrays and notes.`,
		symbolGuide,
		h.Label, roomID,
		fixtureHints(roomMarkers, ox, oy, cw, ch),
		counts[models.FixtureToilet], counts[models.FixtureSink], counts[models.FixtureUrinal],
		roomID,
	)
}

func fixtureHints(markers []models.FixtureMarker, ox, oy, cw, ch int) string {
	if len(markers) == 0 || cw <= 0 || ch <= 0 {
		return "- (no prior detections in this room)"
	}
	var lines []string
	for _, m := range markers {
		xPct := float64(m.X-ox) / float64(cw) * 100
		yPct := float64(m.Y-oy) / float64(ch) * 100
		lines = append(lines, fmt.Sprintf("- %s at approx (%.1f%%, %.1f%%) confidence=%.2f", m.Type, xPct, yPct, m.Confidence))
	}
	return strings.Join(lines, "\n")
}

func roomLabelsText(highlights []models.LabelHighlight) string {
	var parts []string
	for _, h := range highlights {
		label := h.Label
		if label == "" {
			label = h.RoomType
		}
		if label == "" {
			label = "WC"
		}
		roomID := h.RoomID
		if roomID == "" {
			roomID = "unknown"
		}
		parts = append(parts, fmt.Sprintf("%s (room %s)", label, roomID))
	}
	if len(parts) == 0 {
		return "WC/KPH"
	}
	return strings.Join(parts, ", ")
}

func parseJSONResponse(text string) (map[string]any, error) {
	cleaned := strings.TrimSpace(text)
	if strings.HasPrefix(cleaned, "```") {
		re := regexp.MustCompile("(?s)^```(?:json)?\\s*|\\s*```$")
		cleaned = re.ReplaceAllString(cleaned, "")
	}
	var data map[string]any
	if err := json.Unmarshal([]byte(cleaned), &data); err != nil {
		return nil, err
	}
	return data, nil
}

func markersFromPayload(payload map[string]any, roiW, roiH, offsetX, offsetY int) []models.FixtureMarker {
	mapping := []struct {
		key  string
		typ  string
	}{
		{"toilets", models.FixtureToilet},
		{"sinks", models.FixtureSink},
		{"urinals", models.FixtureUrinal},
	}
	var markers []models.FixtureMarker
	for _, m := range mapping {
		items, ok := payload[m.key].([]any)
		if !ok {
			continue
		}
		for _, item := range items {
			obj, ok := item.(map[string]any)
			if !ok {
				continue
			}
			xPct := floatVal(obj["x_pct"])
			if xPct == 0 {
				xPct = floatVal(obj["x"])
			}
			yPct := floatVal(obj["y_pct"])
			if yPct == 0 {
				yPct = floatVal(obj["y"])
			}
			if xPct > 100 || yPct > 100 {
				xPct /= 10
				yPct /= 10
			}
			conf := floatVal(obj["confidence"])
			if conf == 0 {
				conf = 0.8
			}
			roomID, _ := obj["room_id"].(string)
			markers = append(markers, models.FixtureMarker{
				Type:       m.typ,
				X:          offsetX + int(xPct/100*float64(roiW)),
				Y:          offsetY + int(yPct/100*float64(roiH)),
				Confidence: math.Min(1, math.Max(0, conf)),
				RoomID:     roomID,
			})
		}
	}
	return markers
}

func floatVal(v any) float64 {
	switch n := v.(type) {
	case float64:
		return n
	case json.Number:
		f, _ := n.Float64()
		return f
	default:
		return 0
	}
}

func markersForHighlight(markers []models.FixtureMarker, h models.LabelHighlight, imgW, imgH int) []models.FixtureMarker {
	roomID := strings.ToUpper(h.RoomID)
	expanded := len(roomID) == 1 && (roomID == "N" || roomID == "M")
	x1, y1, x2, y2 := fixture.BathroomZoneBounds(h, imgW, imgH, 320, 220, 60, expanded)
	var matched []models.FixtureMarker
	for _, m := range markers {
		if expanded {
			if strings.ToUpper(m.RoomID) == roomID {
				matched = append(matched, m)
			}
			continue
		}
		if m.RoomID != "" && roomID != "" && strings.ToUpper(m.RoomID) == roomID {
			matched = append(matched, m)
		} else if m.X >= x1 && m.X <= x2 && m.Y >= y1 && m.Y <= y2 {
			matched = append(matched, m)
		}
	}
	return matched
}

func mergeVisionRefined(template []models.FixtureMarker, vision []models.FixtureMarker) ([]models.FixtureMarker, []models.AuditNote) {
	const maxShift = 100.0
	const minConf = 0.55
	var refined []models.FixtureMarker
	var notes []models.AuditNote
	used := map[int]bool{}

	for _, t := range template {
		bestIdx := -1
		bestDist := math.MaxFloat64
		for i, v := range vision {
			if used[i] || v.Type != t.Type {
				continue
			}
			if t.RoomID != "" && v.RoomID != "" && t.RoomID != v.RoomID {
				continue
			}
			d := math.Hypot(float64(t.X-v.X), float64(t.Y-v.Y))
			if d < bestDist && d <= maxShift {
				bestDist = d
				bestIdx = i
			}
		}
		if bestIdx >= 0 && vision[bestIdx].Confidence >= minConf {
			used[bestIdx] = true
			v := vision[bestIdx]
			refined = append(refined, models.FixtureMarker{
				Type:       t.Type,
				X:          v.X,
				Y:          v.Y,
				Confidence: math.Max(t.Confidence, v.Confidence),
				Location:   t.Location,
				RoomID:     t.RoomID,
			})
			if int(bestDist) > 8 {
				notes = append(notes, models.AuditNote{
					"type":              t.Type,
					"room_id":           t.RoomID,
					"action":            "vision_refined",
					"shift_px":          int(bestDist),
					"before":            []int{t.X, t.Y},
					"after":             []int{v.X, v.Y},
					"vision_confidence": v.Confidence,
				})
			}
		} else {
			refined = append(refined, t)
		}
	}
	return refined, notes
}

// UsesLetterRooms re-export for vision package convenience.
func UsesLetterRooms(highlights []models.LabelHighlight) bool {
	return labels.UsesLetterRooms(highlights)
}
