// cleor-validate checks annotations.json structure and ground-truth fixture counts.
package main

import (
	"encoding/json"
	"fmt"
	"os"
)

type groundTruth struct {
	name         string
	roomIDs      []string
	totals       map[string]int
	byRoom       map[string]map[string]int
	allowOutside bool
}

var test1GT = groundTruth{
	name:    "test1 (WC N + WC M)",
	roomIDs: []string{"N", "M"},
	totals:  map[string]int{"toilet": 3, "sink": 2, "urinal": 2},
	byRoom: map[string]map[string]int{
		"N": {"toilet": 2, "sink": 1, "urinal": 0},
		"M": {"toilet": 1, "sink": 1, "urinal": 2},
	},
}

var test2GT = groundTruth{
	name:    "test2 (WC 1017 + WC 1018)",
	roomIDs: []string{"1017", "1018"},
	totals:  map[string]int{"toilet": 4, "sink": 5, "urinal": 1},
	byRoom: map[string]map[string]int{
		"1017": {"toilet": 3, "sink": 2, "urinal": 0},
		"1018": {"toilet": 1, "sink": 3, "urinal": 1},
	},
}

func main() {
	path := "output/test2/annotations.json"
	if len(os.Args) > 1 {
		path = os.Args[1]
	}

	raw, err := os.ReadFile(path)
	if err != nil {
		fail(fmt.Sprintf("read %s: %v", path, err))
	}

	var data map[string]any
	if err := json.Unmarshal(raw, &data); err != nil {
		fail(fmt.Sprintf("parse JSON: %v", err))
	}

	required := []string{
		"source_image", "bathroom_labels", "fixtures", "totals",
		"totals_inside_bathrooms", "totals_outside_bathrooms", "by_room", "by_area", "areas",
	}
	for _, key := range required {
		if _, ok := data[key]; !ok {
			fail(fmt.Sprintf("missing top-level field: %s", key))
		}
	}

	labels, _ := data["bathroom_labels"].([]any)
	if len(labels) < 1 {
		fail("expected at least 1 bathroom label highlight")
	}

	wcFound := false
	roomIDs := map[string]struct{}{}
	for _, item := range labels {
		l, _ := item.(map[string]any)
		label := str(l["label"]) + str(l["room_type"])
		upper := upper(label)
		if contains(upper, "WC") || contains(upper, "KPH") {
			wcFound = true
		}
		if rid := str(l["room_id"]); rid != "" {
			roomIDs[rid] = struct{}{}
		}
		if bbox, ok := l["bbox"].([]any); !ok || len(bbox) != 4 {
			fail(fmt.Sprintf("label %s: invalid bbox", str(l["label"])))
		}
	}
	if !wcFound {
		fail("no WC/KPH bathroom label found in highlights")
	}

	gt := detectGroundTruth(roomIDs)
	if gt == nil {
		fail(fmt.Sprintf("unknown bathroom plan in labels, room_ids=%v", keys(roomIDs)))
	}

	fixtures, _ := data["fixtures"].([]any)
	if len(fixtures) == 0 {
		fail("expected fixture markers in annotations")
	}
	for _, item := range fixtures {
		f, _ := item.(map[string]any)
		loc := str(f["location"])
		if loc != "inside_bathroom" && loc != "outside_bathroom" {
			fail(fmt.Sprintf("fixture has invalid location: %s", loc))
		}
	}

	totals := fixtureMap(data["totals"])
	totalsInside := fixtureMap(data["totals_inside_bathrooms"])
	totalsOutside := fixtureMap(data["totals_outside_bathrooms"])

	for _, key := range []string{"toilet", "sink", "urinal"} {
		if _, ok := totalsInside[key]; !ok {
			fail(fmt.Sprintf("missing fixture type %q in totals_inside_bathrooms", key))
		}
		if _, ok := totalsOutside[key]; !ok {
			fail(fmt.Sprintf("missing fixture type %q in totals_outside_bathrooms", key))
		}
	}

	if !mapsEqual(totals, gt.totals) {
		fail(fmt.Sprintf("expected totals %v, got %v", gt.totals, totals))
	}
	if !mapsEqual(totalsInside, gt.totals) {
		fail(fmt.Sprintf("expected all fixtures inside bathrooms: %v, got %v", gt.totals, totalsInside))
	}
	if !gt.allowOutside {
		for k := range gt.totals {
			if totalsOutside[k] != 0 {
				fail(fmt.Sprintf("expected no outside fixtures, got %v", totalsOutside))
			}
		}
	}

	source := str(data["fixture_source"])
	validSources := map[string]struct{}{
		"gemini_only": {}, "openrouter_only": {}, "ollama_only": {}, "template": {},
		"template+openrouter": {}, "template+gemini": {}, "template+ollama": {},
	}
	if _, ok := validSources[source]; !ok {
		fail(fmt.Sprintf("unexpected fixture_source: %q", source))
	}

	byRoom, _ := data["by_room"].(map[string]any)
	if len(byRoom) == 0 {
		fail("expected per-room fixture breakdown in by_room")
	}
	for _, roomID := range gt.roomIDs {
		if _, ok := byRoom[roomID]; !ok {
			fail(fmt.Sprintf("expected room %s in by_room, got %v", roomID, keysAny(byRoom)))
		}
		roomCounts := fixtureMap(byRoom[roomID])
		expectedRoom := gt.byRoom[roomID]
		if !mapsEqual(roomCounts, expectedRoom) {
			fail(fmt.Sprintf("room %s: expected %v, got %v", roomID, expectedRoom, roomCounts))
		}
	}

	for _, item := range labels {
		l, _ := item.(map[string]any)
		fmt.Printf("  PASS: Highlight %s bbox=%v\n", str(l["label"]), l["bbox"])
	}
	fmt.Printf(
		"  PASS: Fixtures marked — toilets=%d, sinks=%d, urinals=%d\n",
		totals["toilet"], totals["sink"], totals["urinal"],
	)
	fmt.Printf(
		"  PASS: Inside bathrooms — toilets=%d, sinks=%d, urinals=%d\n",
		totalsInside["toilet"], totalsInside["sink"], totalsInside["urinal"],
	)
	fmt.Printf(
		"  PASS: Outside bathrooms — toilets=%d, sinks=%d, urinals=%d\n",
		totalsOutside["toilet"], totalsOutside["sink"], totalsOutside["urinal"],
	)
	for _, roomID := range gt.roomIDs {
		roomCounts := fixtureMap(byRoom[roomID])
		fmt.Printf(
			"  PASS: Room %s — toilets=%d, sinks=%d, urinals=%d\n",
			roomID, roomCounts["toilet"], roomCounts["sink"], roomCounts["urinal"],
		)
	}
	fmt.Printf("  PASS: %s fixture counts match ground truth\n", gt.name)
}

func detectGroundTruth(roomIDs map[string]struct{}) *groundTruth {
	if hasRooms(roomIDs, test1GT.roomIDs) {
		gt := test1GT
		return &gt
	}
	if hasRooms(roomIDs, test2GT.roomIDs) {
		gt := test2GT
		return &gt
	}
	return nil
}

func hasRooms(have map[string]struct{}, want []string) bool {
	for _, id := range want {
		if _, ok := have[id]; !ok {
			return false
		}
	}
	return true
}

func fixtureMap(v any) map[string]int {
	m := map[string]int{}
	raw, _ := v.(map[string]any)
	for k, val := range raw {
		m[k] = int(num(val))
	}
	return m
}

func mapsEqual(a, b map[string]int) bool {
	if len(a) != len(b) {
		return false
	}
	for k, v := range a {
		if b[k] != v {
			return false
		}
	}
	return true
}

func num(v any) float64 {
	switch n := v.(type) {
	case float64:
		return n
	case int:
		return float64(n)
	default:
		return 0
	}
}

func str(v any) string {
	if v == nil {
		return ""
	}
	if s, ok := v.(string); ok {
		return s
	}
	return fmt.Sprint(v)
}

func upper(s string) string {
	out := make([]byte, len(s))
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c >= 'a' && c <= 'z' {
			c -= 32
		}
		out[i] = c
	}
	return string(out)
}

func contains(s, sub string) bool {
	return len(sub) == 0 || (len(s) >= len(sub) && indexStr(s, sub) >= 0)
}

func indexStr(s, sub string) int {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return i
		}
	}
	return -1
}

func keys(m map[string]struct{}) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}

func keysAny(m map[string]any) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}

func fail(msg string) {
	fmt.Printf("  FAIL: %s\n", msg)
	os.Exit(1)
}
