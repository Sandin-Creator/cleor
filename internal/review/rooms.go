package review

import (
	"fmt"
	"math"
	"os"
	"regexp"
	"strings"

	"github.com/cleor/cleor/pkg/models"
)

var (
	numberedRoomIDPattern = regexp.MustCompile(`^10\d{2}$`)
	alphaRoomIDPattern    = regexp.MustCompile(`^A\d{3}$`)
	letterRoomIDPattern   = regexp.MustCompile(`^[NM]$`)
	numberedInLabel       = regexp.MustCompile(`(?i)(?:^|\b)(?:WC|KPH)[\s/\-]*(10\d{2})\b`)
	alphaInLabel          = regexp.MustCompile(`(?i)(?:^|\b)(?:WC)[\s/\-]*(A\d{3})\b`)
	letterInLabel         = regexp.MustCompile(`(?i)^WC[\s/\-]+([NM])$`)
)

type acceptedRoomCenter struct {
	RoomID string
	X, Y   int
}

// IsKnownRoomCode reports a plan label room id (numbered, A-series, or letter N/M).
func IsKnownRoomCode(rid string) bool {
	rid = strings.ToUpper(strings.TrimSpace(rid))
	if rid == "" || rid == "WC" {
		return false
	}
	return numberedRoomIDPattern.MatchString(rid) ||
		alphaRoomIDPattern.MatchString(rid) ||
		letterRoomIDPattern.MatchString(rid)
}

// IsUnidentifiedRoomID reports synthetic ids for WCs without a plan room code.
func IsUnidentifiedRoomID(rid string) bool {
	rid = strings.ToUpper(strings.TrimSpace(rid))
	return strings.HasPrefix(rid, "WC-U")
}

// IsValidImportRoomID reports whether a room id is specific enough for review import.
func IsValidImportRoomID(rid string) bool {
	return IsKnownRoomCode(rid) || IsUnidentifiedRoomID(rid)
}

// IsGenericBathroomLabel reports standalone bathroom tokens without a room code.
func IsGenericBathroomLabel(label string) bool {
	switch strings.ToUpper(strings.TrimSpace(label)) {
	case "WC", "KPH", "KYLPYHUONE", "PESUHUONE", "WE":
		return true
	default:
		return false
	}
}

// ExtractRoomIDFromLabel pulls a numbered, A-series, or letter room id from label text.
func ExtractRoomIDFromLabel(label string) string {
	label = strings.TrimSpace(label)
	upper := strings.ToUpper(label)
	if m := numberedInLabel.FindStringSubmatch(label); len(m) > 1 {
		return strings.ToUpper(m[1])
	}
	if m := alphaInLabel.FindStringSubmatch(label); len(m) > 1 {
		return strings.ToUpper(m[1])
	}
	if m := letterInLabel.FindStringSubmatch(upper); len(m) > 1 {
		return strings.ToUpper(m[1])
	}
	return ""
}

// ResolveImportRoomID returns a specific room id from highlight metadata, or "" if unknown.
func ResolveImportRoomID(h models.LabelHighlight) string {
	if rid := strings.ToUpper(strings.TrimSpace(h.RoomID)); IsValidImportRoomID(rid) {
		return rid
	}
	return ExtractRoomIDFromLabel(h.Label)
}

func isValidImportBBox(bbox [4]int) bool {
	return bbox[2] > 0 && bbox[3] > 0
}

func highlightCenter(h models.LabelHighlight) (int, int) {
	if !isValidImportBBox(h.BBox) {
		return 0, 0
	}
	return h.BBox[0] + h.BBox[2]/2, h.BBox[1] + h.BBox[3]/2
}

// ShouldSkipBathroomLabel decides whether an annotation label should not become a review room.
func ShouldSkipBathroomLabel(h models.LabelHighlight, rid string, geom RoomGeometry, markerFixtures []models.FixtureMarker) (bool, string) {
	if IsKnownRoomCode(rid) {
		return false, ""
	}

	label := strings.TrimSpace(h.Label)
	if label == "" {
		label = "WC"
	}

	hasFixtures := HasFixtureClusterBoundary(markerFixtures)
	hasBoundary := HasValidRoomBoundary(geom) || hasFixtures

	if IsUnidentifiedRoomID(rid) {
		// WC-U needs real fixture coordinates assigned to this label — not expanded label bbox.
		hasBoundary = hasFixtures
	}

	if hasFixtures && hasBoundary {
		return false, ""
	}

	reasons := make([]string, 0, 3)
	if IsGenericBathroomLabel(label) || IsUnidentifiedRoomID(rid) || strings.TrimSpace(h.RoomID) == "" || strings.ToUpper(strings.TrimSpace(h.RoomID)) == "WC" {
		reasons = append(reasons, "missing room id")
	}
	if !hasBoundary {
		reasons = append(reasons, "invalid bbox")
	}
	if !hasFixtures {
		reasons = append(reasons, "no fixtures")
	}
	if len(reasons) == 0 {
		return false, ""
	}
	return true, strings.Join(reasons, " / ")
}

// IsDuplicateUnpairedLabel reports whether a generic label sits on/near an already accepted room.
func IsDuplicateUnpairedLabel(h models.LabelHighlight, rid string, accepted []acceptedRoomCenter) bool {
	if IsKnownRoomCode(rid) {
		return false
	}
	hcx, hcy := highlightCenter(h)
	if hcx == 0 && hcy == 0 {
		return false
	}
	for _, a := range accepted {
		if !IsKnownRoomCode(a.RoomID) {
			continue
		}
		if math.Hypot(float64(hcx-a.X), float64(hcy-a.Y)) < 280 {
			return true
		}
	}
	return false
}

func logSkippedBathroomLabel(label, reason string) {
	fmt.Fprintf(os.Stderr, "[review-import] Skipping unpaired bathroom label: %s, reason: %s\n", label, reason)
}
