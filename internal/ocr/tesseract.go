package ocr

import (
	"encoding/csv"
	"fmt"
	"image"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"

	"github.com/cleor/cleor/pkg/models"
	"gocv.io/x/gocv"
)

const tileSize = 3200
const tileOverlap = 400

// RunTSV runs Tesseract at native + optional 2x upscale (Finnish + English).
func RunTSV(imagePath string) ([]models.OcrWord, error) {
	if err := os.MkdirAll("tmp", 0o755); err != nil {
		return nil, err
	}

	words, err := runTesseractTSV(imagePath, 1.0)
	if err != nil {
		return nil, err
	}

	img := gocv.IMRead(imagePath, gocv.IMReadColor)
	if img.Empty() {
		return words, nil
	}
	defer img.Close()

	h, w := img.Rows(), img.Cols()
	if h <= 6000 && w <= 6000 {
		up := gocv.NewMat()
		defer up.Close()
		gocv.Resize(img, &up, image.Point{}, 2, 2, gocv.InterpolationCubic)
		ocrInput := filepath.Join("tmp", "ocr_upscaled.png")
		if gocv.IMWrite(ocrInput, up) {
			base := filepath.Join("tmp", "ocr_upscaled")
			if err := execTesseract(ocrInput, base); err == nil {
				sup, err := parseTSV(base+".tsv", 2.0)
				if err == nil {
					words = mergeWords(words, sup)
				}
			}
		}
	} else if h > 6000 || w > 6000 || h*w > 25_000_000 {
		if tiled, err := runTiledUpscaleOCR(img); err == nil {
			words = mergeWords(words, tiled)
		}
	}

	return words, nil
}

func runTiledUpscaleOCR(img gocv.Mat) ([]models.OcrWord, error) {
	h, w := img.Rows(), img.Cols()
	step := tileSize - tileOverlap
	var all []models.OcrWord
	tileIdx := 0
	for y := 0; y < h; y += step {
		for x := 0; x < w; x += step {
			x2 := min(x+tileSize, w)
			y2 := min(y+tileSize, h)
			if x2-x < 400 || y2-y < 400 {
				continue
			}
			region := img.Region(image.Rect(x, y, x2, y2))
			up := gocv.NewMat()
			gocv.Resize(region, &up, image.Point{}, 2, 2, gocv.InterpolationCubic)
			region.Close()

			tilePath := filepath.Join("tmp", fmt.Sprintf("ocr_tile_%d.png", tileIdx))
			base := filepath.Join("tmp", fmt.Sprintf("ocr_tile_%d", tileIdx))
			tileIdx++
			if !gocv.IMWrite(tilePath, up) {
				up.Close()
				continue
			}
			up.Close()
			if err := execTesseract(tilePath, base); err != nil {
				continue
			}
			tileWords, err := parseTSV(base+".tsv", 2.0)
			if err != nil {
				continue
			}
			for i := range tileWords {
				tileWords[i].Left += x
				tileWords[i].Top += y
			}
			all = mergeWords(all, tileWords)
		}
	}
	return all, nil
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func execTesseract(imagePath, outBase string) error {
	cmd := exec.Command("tesseract", imagePath, outBase, "-l", "fin+eng", "--psm", "11", "tsv")
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("tesseract failed: %w: %s", err, string(out))
	}
	return nil
}

func runTesseractTSV(imagePath string, _ float64) ([]models.OcrWord, error) {
	base := filepath.Join("tmp", "ocr_"+filepath.Base(imagePath))
	if err := execTesseract(imagePath, base); err != nil {
		return nil, err
	}
	return parseTSV(base+".tsv", 1.0)
}

func parseTSV(path string, scale float64) ([]models.OcrWord, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	inv := 1.0 / scale
	reader := csv.NewReader(f)
	reader.Comma = '\t'
	reader.FieldsPerRecord = -1
	reader.LazyQuotes = true
	records, err := reader.ReadAll()
	if err != nil {
		return nil, err
	}
	if len(records) < 2 {
		return nil, nil
	}

	var words []models.OcrWord
	for _, row := range records[1:] {
		if len(row) < 12 {
			continue
		}
		if row[0] != "5" {
			continue
		}
		text := row[11]
		if text == "" {
			continue
		}
		conf, err := strconv.ParseFloat(row[10], 64)
		if err != nil || conf < 0 {
			continue
		}
		left, _ := strconv.Atoi(row[6])
		top, _ := strconv.Atoi(row[7])
		width, _ := strconv.Atoi(row[8])
		height, _ := strconv.Atoi(row[9])
		words = append(words, models.OcrWord{
			Text:   text,
			Conf:   conf,
			Left:   int(float64(left) * inv),
			Top:    int(float64(top) * inv),
			Width:  int(float64(width) * inv),
			Height: int(float64(height) * inv),
		})
	}
	return words, nil
}

func mergeWords(primary, supplemental []models.OcrWord) []models.OcrWord {
	merged := append([]models.OcrWord{}, primary...)
	for _, w := range supplemental {
		dup := false
		for _, e := range merged {
			if e.Text == w.Text &&
				abs(e.CX()-w.CX()) < 25 &&
				abs(e.CY()-w.CY()) < 25 {
				dup = true
				break
			}
		}
		if !dup {
			merged = append(merged, w)
		}
	}
	return merged
}

func abs(x int) int {
	if x < 0 {
		return -x
	}
	return x
}
