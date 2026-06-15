package labels

import (
	"math"
	"strings"

	"github.com/cleor/cleor/pkg/models"
)

// ExpandMergedRoomTokens splits merged OCR tokens (e.g. "51017") into extractable room codes.
func ExpandMergedRoomTokens(words []models.OcrWord) []models.OcrWord {
	extra := make([]models.OcrWord, 0)
	for _, word := range words {
		code := ExtractRoomCode(word.Text)
		if code != "" && code != NormalizeText(word.Text) && roomCodePattern.MatchString(code) {
			extra = append(extra, models.OcrWord{
				Text:   code,
				Conf:   word.Conf,
				Left:   word.Left,
				Top:    word.Top,
				Width:  word.Width,
				Height: word.Height,
			})
		}
	}
	return append(words, extra...)
}

// BuildCompositeLabels combines nearby OCR tokens into composite labels like WC/N.
func BuildCompositeLabels(words []models.OcrWord) []models.OcrWord {
	composites := make([]models.OcrWord, 0)
	used := make(map[int]bool)

	for i, word := range words {
		if used[i] {
			continue
		}

		normalized := NormalizeText(word.Text)
		if normalized != "WC" && normalized != "WE" {
			continue
		}

		slashIdx := -1
		suffixIdx := -1

		for j, other := range words {
			if j == i || used[j] {
				continue
			}
			dist := math.Hypot(float64(other.CX()-word.CX()), float64(other.CY()-word.CY()))
			if dist > 80 {
				continue
			}

			if other.Text == "/" {
				slashIdx = j
			} else if len(other.Text) == 1 {
				r := other.Text[0]
				if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') {
					suffixIdx = j
				}
			}
		}

		if slashIdx >= 0 && suffixIdx >= 0 {
			suffix := strings.ToUpper(words[suffixIdx].Text)
			labelText := "WC/" + suffix
			avgConf := (word.Conf + words[slashIdx].Conf + words[suffixIdx].Conf) / 3
			composites = append(composites, models.OcrWord{
				Text:   labelText,
				Conf:   avgConf,
				Left:   word.Left,
				Top:    word.Top,
				Width:  word.Width,
				Height: word.Height,
			})
			used[i] = true
			used[slashIdx] = true
			used[suffixIdx] = true
		} else if suffixIdx >= 0 {
			suffix := strings.ToUpper(words[suffixIdx].Text)
			if suffix == "N" || suffix == "M" {
				suffixWord := words[suffixIdx]
				if suffixWord.Width > 50 || suffixWord.Height > 50 ||
					suffixWord.Left+suffixWord.Width < word.Left-30 {
					composites = append(composites, tightWCLetterComposite(word, suffix))
					used[i] = true
					continue
				}
				labelText := "WC/" + suffix
				avgConf := (word.Conf + suffixWord.Conf) / 2
				left := min(word.Left, suffixWord.Left)
				top := min(word.Top, suffixWord.Top)
				right := max(word.Left+word.Width, suffixWord.Left+suffixWord.Width)
				bottom := max(word.Top+word.Height, suffixWord.Top+suffixWord.Height)
				composites = append(composites, models.OcrWord{
					Text:   labelText,
					Conf:   avgConf,
					Left:   left,
					Top:    top,
					Width:  right - left,
					Height: bottom - top,
				})
				used[i] = true
				used[suffixIdx] = true
			}
		} else if slashIdx >= 0 {
			avgConf := (word.Conf + words[slashIdx].Conf) / 2
			composites = append(composites, models.OcrWord{
				Text:   "WC/",
				Conf:   avgConf,
				Left:   word.Left,
				Top:    word.Top,
				Width:  word.Width,
				Height: word.Height,
			})
			used[i] = true
			used[slashIdx] = true
		}
	}

	// OCR sometimes splits "WC" into "W" with a nearby N|M suffix (e.g. test1.pdf).
	for i, word := range words {
		if used[i] {
			continue
		}
		if NormalizeText(word.Text) != "W" {
			continue
		}
		for j, other := range words {
			if used[j] || j == i {
				continue
			}
			upper := strings.ToUpper(other.Text)
			if upper != "N" && upper != "M" {
				continue
			}
			dist := math.Hypot(float64(other.CX()-word.CX()), float64(other.CY()-word.CY()))
			if dist > 150 {
				continue
			}
			if other.Width > 50 || other.Height > 50 ||
				other.Left+other.Width < word.Left-30 {
				if math.Abs(float64(other.CY()-word.CY())) < 50 {
					composites = append(composites, tightWCLetterComposite(word, upper))
					used[i] = true
					break
				}
				continue
			}
			left := min(word.Left, other.Left)
			top := min(word.Top, other.Top)
			right := max(word.Left+word.Width, other.Left+other.Width)
			bottom := max(word.Top+word.Height, other.Top+other.Height)
			composites = append(composites, models.OcrWord{
				Text:   "WC/" + upper,
				Conf:   (word.Conf + other.Conf) / 2,
				Left:   left,
				Top:    top,
				Width:  right - left,
				Height: bottom - top,
			})
			used[i] = true
			used[j] = true
			break
		}
	}

	return composites
}

func tightWCLetterComposite(wc models.OcrWord, letter string) models.OcrWord {
	return models.OcrWord{
		Text:   "WC/" + letter,
		Conf:   wc.Conf,
		Left:   wc.Left,
		Top:    wc.Top,
		Width:  wc.Width + 35,
		Height: wc.Height,
	}
}
