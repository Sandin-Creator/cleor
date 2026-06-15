package pdf

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// Convert renders the first page of a PDF to PNG via pdftoppm.
func Convert(pdfPath string, dpi int) (string, error) {
	if dpi <= 0 {
		dpi = 300
	}
	if err := os.MkdirAll("tmp", 0o755); err != nil {
		return "", err
	}
	base := strings.TrimSuffix(filepath.Base(pdfPath), filepath.Ext(pdfPath))
	outBase := filepath.Join("tmp", base)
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
