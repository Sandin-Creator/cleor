package pdf

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/cleor/cleor/internal/cache"
)

// Convert renders the first page of a PDF to PNG via pdftoppm (legacy tmp/ output).
func Convert(pdfPath string, dpi int) (string, error) {
	if err := os.MkdirAll("tmp", 0o755); err != nil {
		return "", err
	}
	return convertToDir(pdfPath, "tmp", dpi)
}

// ConvertCached renders PDF to outDir when source changed; returns (path, cached, err).
func ConvertCached(pdfPath, outDir string, dpi int) (string, bool, error) {
	if dpi <= 0 {
		dpi = 300
	}
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		return "", false, err
	}
	base := strings.TrimSuffix(filepath.Base(pdfPath), filepath.Ext(pdfPath))
	imagePath := filepath.Join(outDir, base+"-1.png")
	metaPath := filepath.Join(outDir, base+".pdf.meta")

	if meta, err := cache.ReadMeta(metaPath); err == nil && cache.IsValid(meta, pdfPath) {
		if _, err := os.Stat(imagePath); err == nil {
			return imagePath, true, nil
		}
	}

	outPath, err := convertToDir(pdfPath, outDir, dpi)
	if err != nil {
		return "", false, err
	}
	m, err := cache.RefreshMeta(pdfPath)
	if err != nil {
		return outPath, false, nil
	}
	_ = cache.WriteMeta(metaPath, m)
	return outPath, false, nil
}

func convertToDir(pdfPath, outDir string, dpi int) (string, error) {
	if dpi <= 0 {
		dpi = 300
	}
	base := strings.TrimSuffix(filepath.Base(pdfPath), filepath.Ext(pdfPath))
	outBase := filepath.Join(outDir, base)
	cmd := exec.Command("pdftoppm", "-png", "-r", fmt.Sprintf("%d", dpi), pdfPath, outBase)
	if out, err := cmd.CombinedOutput(); err != nil {
		return "", fmt.Errorf("pdftoppm failed: %w: %s", err, string(out))
	}
	imagePath := outBase + "-1.png"
	if _, err := os.Stat(imagePath); err != nil {
		return "", fmt.Errorf("PDF conversion failed — expected %s", imagePath)
	}
	return imagePath, nil
}
