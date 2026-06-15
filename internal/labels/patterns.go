package labels

import (
	"regexp"
	"strings"
)

var (
	bathroomLabelPatterns = []*regexp.Regexp{
		regexp.MustCompile(`(?i)^WC$`),
		regexp.MustCompile(`(?i)^WC[/\-][MN]$`),
		regexp.MustCompile(`(?i)^WE$`),
		regexp.MustCompile(`(?i)^KPH$`),
		regexp.MustCompile(`(?i)^KPH[/\-][MN]$`),
		regexp.MustCompile(`(?i)^KYLPYHUONE$`),
		regexp.MustCompile(`(?i)^PESUHUONE$`),
	}

	roomCodePattern    = regexp.MustCompile(`^[|]?\d{4}$`)
	roomCodeSubPattern = regexp.MustCompile(`1\d{3}`)
	leadingNonAlnum    = regexp.MustCompile(`^[^A-Z0-9]+`)
)

// NormalizeText uppercases OCR text and fixes common misreads (WER/WE → WC).
func NormalizeText(text string) string {
	text = strings.ToUpper(strings.TrimSpace(text))
	text = strings.TrimLeft(text, "|")
	text = leadingNonAlnum.ReplaceAllString(text, "")
	text = strings.ReplaceAll(text, "WER", "WC")
	text = strings.ReplaceAll(text, "WE", "WC")
	return text
}

// IsBathroomToken reports whether text matches a bathroom label pattern.
func IsBathroomToken(text string) bool {
	normalized := NormalizeText(text)
	for _, p := range bathroomLabelPatterns {
		if p.MatchString(normalized) {
			return true
		}
	}
	return false
}

// IsRoomCode reports whether text is or contains a numbered or A-series room code.
func IsRoomCode(text string) bool {
	normalized := NormalizeText(text)
	if roomCodePattern.MatchString(normalized) {
		return true
	}
	if roomCodeSubPattern.MatchString(normalized) {
		return true
	}
	return IsAlphaRoomCode(normalized)
}

// ExtractRoomCode returns the room code from OCR text, or normalized text if none found.
func ExtractRoomCode(text string) string {
	normalized := NormalizeText(text)
	if roomCodePattern.MatchString(normalized) {
		return normalized
	}
	if m := roomCodeSubPattern.FindString(normalized); m != "" {
		return m
	}
	if code := ExtractAlphaRoomCode(normalized); code != "" && alphaRoomCodePattern.MatchString(code) {
		return code
	}
	return normalized
}
