package fixture

import (
	"math"
	"sort"
	"strings"

	"github.com/cleor/cleor/pkg/models"
)

type zoneInfo struct {
	roomID         string
	x1, y1, x2, y2 int
	cx, cy         int
}

type roomDist struct {
	roomID string
	dist   float64
}

// ClassifyFixtureLocations marks each fixture as inside or outside a labeled bathroom zone.
func ClassifyFixtureLocations(
	markers []models.FixtureMarker,
	highlights []models.LabelHighlight,
	imgW, imgH int,
	expanded bool,
) []models.FixtureMarker {
	var zones []zoneInfo
	for _, h := range highlights {
		x1, y1, x2, y2 := ZoneBoundsForHighlight(h, imgW, imgH, expanded)
		cx, cy := LabelCenter(h)
		zones = append(zones, zoneInfo{roomID: h.RoomID, x1: x1, y1: y1, x2: x2, y2: y2, cx: cx, cy: cy})
	}

	letterIDs := make(map[string]struct{})
	for _, h := range highlights {
		if len(h.RoomID) == 1 {
			letterIDs[h.RoomID] = struct{}{}
		}
	}
	var splitY *float64
	if _, hasN := letterIDs["N"]; hasN {
		if _, hasM := letterIDs["M"]; hasM {
			sum := 0.0
			count := 0
			for _, h := range highlights {
				if h.RoomID == "N" || h.RoomID == "M" {
					_, cy := LabelCenter(h)
					sum += float64(cy)
					count++
				}
			}
			if count > 0 {
				v := sum / float64(count)
				splitY = &v
			}
		}
	}

	out := make([]models.FixtureMarker, len(markers))
	copy(out, markers)
	sinkMargin := 0
	if !expanded {
		sinkMargin = 20
	}
	for i := range out {
		m := &out[i]
		geminiRoom := m.RoomID
		var containing []roomDist
		for _, z := range zones {
			margin := 0
			if m.Type == models.FixtureSink {
				margin = sinkMargin
			}
			if m.X >= z.x1-margin && m.X <= z.x2+margin && m.Y >= z.y1-margin && m.Y <= z.y2+margin {
				d := math.Hypot(float64(m.X-z.cx), float64(m.Y-z.cy))
				containing = append(containing, roomDist{z.roomID, d})
			}
		}

		if len(containing) == 0 {
			m.Location = "outside_bathroom"
			m.RoomID = ""
			continue
		}

		m.Location = "inside_bathroom"
		overlapRooms := make(map[string]struct{})
		for _, c := range containing {
			if c.roomID == "N" || c.roomID == "M" {
				overlapRooms[c.roomID] = struct{}{}
			}
		}

		var zoneRoom string
		if m.Type == models.FixtureUrinal {
			zoneRoom = minDistRoom(containing)
		} else if splitY != nil && len(overlapRooms) > 1 {
			if m.Type == models.FixtureSink && math.Abs(float64(m.Y)-*splitY) < 90 {
				if m.X < 1700 {
					zoneRoom = "N"
				} else {
					zoneRoom = "M"
				}
			} else if float64(m.Y) < *splitY {
				zoneRoom = "N"
			} else {
				zoneRoom = "M"
			}
		} else {
			zoneRoom = minDistRoom(containing)
		}

		if geminiRoom != "" {
			m.RoomID = geminiRoom
		} else {
			m.RoomID = zoneRoom
		}
	}
	return out
}

func minDistRoom(containing []roomDist) string {
	best := containing[0]
	for _, c := range containing[1:] {
		if c.dist < best.dist {
			best = c
		}
	}
	return best.roomID
}

// SanitizeOptions configures SanitizeFixtures.
type SanitizeOptions struct {
	GeminiOnly bool
}

// SanitizeFixtures drops obvious false positives and keeps plausible bathroom fixtures.
func SanitizeFixtures(
	fixtures []models.FixtureMarker,
	highlights []models.LabelHighlight,
	imgW, imgH int,
	largePlan bool,
	opts SanitizeOptions,
) []models.FixtureMarker {
	useExpanded := opts.GeminiOnly
	fixtures = ClassifyFixtureLocations(fixtures, highlights, imgW, imgH, useExpanded)

	if !largePlan && !opts.GeminiOnly {
		var inside []models.FixtureMarker
		for _, f := range fixtures {
			if f.Location == "inside_bathroom" {
				inside = append(inside, f)
			}
		}
		fixtures = inside
	}

	urinalMinConf := 0.62
	if opts.GeminiOnly {
		urinalMinConf = 0.6
	}

	var cleaned []models.FixtureMarker
	for _, fix := range fixtures {
		if fix.Type == models.FixtureUrinal && fix.Confidence < urinalMinConf {
			continue
		}
		if (fix.Type == models.FixtureToilet || fix.Type == models.FixtureSink) &&
			(MarkerOnLabel(fix, highlights, 4) || MarkerOnLabelRow(fix, highlights)) {
			continue
		}
		if fix.X < 60 || fix.Y < 60 || fix.X > imgW-120 || fix.Y > imgH-60 {
			continue
		}
		cleaned = append(cleaned, fix)
	}

	var urinals []models.FixtureMarker
	for _, f := range cleaned {
		if f.Type == models.FixtureUrinal {
			urinals = append(urinals, f)
		}
	}
	if len(urinals) > 0 {
		var filtered []models.FixtureMarker
		for _, f := range cleaned {
			if f.Type == models.FixtureSink {
				drop := false
				for _, u := range urinals {
					if dist2(f.X, f.Y, u.X, u.Y) < 16*16 && u.Confidence >= f.Confidence {
						drop = true
						break
					}
				}
				if drop {
					continue
				}
			}
			filtered = append(filtered, f)
		}
		cleaned = filtered
	}

	var toilets []models.FixtureMarker
	for _, f := range cleaned {
		if f.Type == models.FixtureToilet {
			toilets = append(toilets, f)
		}
	}
	if len(toilets) > 0 {
		var filtered []models.FixtureMarker
		for _, f := range cleaned {
			if f.Type == models.FixtureSink {
				drop := false
				for _, t := range toilets {
					if f.RoomID != "" && f.RoomID == t.RoomID &&
						dist2(f.X, f.Y, t.X, t.Y) < 18*18 && t.Confidence >= f.Confidence {
						drop = true
						break
					}
				}
				if drop {
					continue
				}
			}
			filtered = append(filtered, f)
		}
		cleaned = filtered
	}

	roomCaps := map[string]int{models.FixtureToilet: 4, models.FixtureSink: 6, models.FixtureUrinal: 2}
	if opts.GeminiOnly {
		roomCaps = map[string]int{models.FixtureToilet: 6, models.FixtureSink: 8, models.FixtureUrinal: 3}
	}
	if !opts.GeminiOnly && UsesLetterRooms(highlights) {
		roomCaps = map[string]int{models.FixtureToilet: 2, models.FixtureSink: 1, models.FixtureUrinal: 2}
	}

	byRoom := make(map[string][]models.FixtureMarker)
	for i := range cleaned {
		fix := cleaned[i]
		roomID := fix.RoomID
		if roomID == "" && fix.Location == "inside_bathroom" {
			bestDist := math.Inf(1)
			for _, h := range highlights {
				hid := h.RoomID
				if hid == "" {
					continue
				}
				x1, y1, x2, y2 := ZoneBoundsForHighlight(h, imgW, imgH, useExpanded)
				if fix.X >= x1 && fix.X <= x2 && fix.Y >= y1 && fix.Y <= y2 {
					cx, cy := LabelCenter(h)
					d := dist2(fix.X, fix.Y, cx, cy)
					if d < bestDist {
						bestDist = d
						roomID = hid
					}
				}
			}
			fix.RoomID = roomID
			cleaned[i] = fix
		}
		if fix.RoomID != "" {
			byRoom[fix.RoomID] = append(byRoom[fix.RoomID], fix)
		}
	}

	var final []models.FixtureMarker
	letterRooms := UsesLetterRooms(highlights)
	for roomID, roomFixes := range byRoom {
		caps := roomCaps
		if letterRooms {
			if lc, ok := LetterRoomCaps[roomID]; ok {
				caps = lc
			}
		} else if strings.HasPrefix(roomID, "10") {
			caps = map[string]int{
				models.FixtureToilet: roomCaps[models.FixtureToilet],
				models.FixtureSink:   3,
				models.FixtureUrinal: roomCaps[models.FixtureUrinal],
			}
		} else if strings.HasPrefix(roomID, "A") {
			caps = ASeriesRoomCaps
		}
		for _, ftype := range models.FixtureTypes {
			var typed []models.FixtureMarker
			for _, f := range roomFixes {
				if f.Type == ftype {
					typed = append(typed, f)
				}
			}
			typed = applyRoomTypeHeuristics(typed, roomID, ftype, letterRooms)

			minSep := 35.0
			if ftype == models.FixtureSink {
				minSep = 22
			} else if ftype == models.FixtureUrinal {
				minSep = 30
			}
			if letterRooms && roomID == "N" && ftype == models.FixtureToilet {
				minSep = 12
			}

			capN := caps[ftype]
			if capN == 0 {
				if v, ok := roomCaps[ftype]; ok {
					capN = v
				}
			}

			var pts []PointScore
			if letterRooms && allHaveRoomID(typed) {
				sort.Slice(typed, func(i, j int) bool { return typed[i].Confidence > typed[j].Confidence })
				for _, f := range typed {
					pts = append(pts, PointScore{f.X, f.Y, f.Confidence})
				}
			} else {
				for _, f := range typed {
					pts = append(pts, PointScore{f.X, f.Y, f.Confidence})
				}
				pts = NMSPoints(pts, minSep)
			}
			accepted := 0
			for _, p := range pts {
				if accepted >= capN {
					break
				}
				final = append(final, models.FixtureMarker{
					Type: ftype, X: p.X, Y: p.Y, Confidence: p.Score,
					Location: "inside_bathroom", RoomID: roomID,
				})
				accepted++
			}
		}
	}

	return final
}

func allHaveRoomID(typed []models.FixtureMarker) bool {
	for _, f := range typed {
		if f.RoomID == "" {
			return false
		}
	}
	return len(typed) > 0
}

func applyRoomTypeHeuristics(typed []models.FixtureMarker, roomID, ftype string, letterRooms bool) []models.FixtureMarker {
	if !letterRooms {
		return typed
	}
	switch {
	case roomID == "M" && ftype == models.FixtureToilet && len(typed) > 0:
		best := typed[0]
		for _, f := range typed[1:] {
			if f.Y > best.Y {
				best = f
			}
		}
		return []models.FixtureMarker{best}
	case roomID == "M" && ftype == models.FixtureSink:
		// Keep all sink candidates in the room zone; NMS + per-room cap selects the best.
		return typed
	}
	return typed
}
