package dataset

import (
	"fmt"
	"os"
	"strings"

	"github.com/cleor/cleor/pkg/models"
)

var yoloClass = map[string]int{
	models.FixtureToilet: 0,
	models.FixtureSink:   1,
	models.FixtureUrinal: 2,
}

func writeYOLO(path string, fixtures []FixtureLabel, cropW, cropH int, sizes map[string]BoxSize) error {
	if cropW <= 0 || cropH <= 0 {
		return fmt.Errorf("invalid crop size for yolo")
	}
	var lines []string
	for _, f := range fixtures {
		cls, ok := yoloClass[f.Type]
		if !ok {
			continue
		}
		box := sizes[f.Type]
		if box.Width <= 0 {
			box.Width = 32
		}
		if box.Height <= 0 {
			box.Height = 32
		}
		cx := float64(f.X) / float64(cropW)
		cy := float64(f.Y) / float64(cropH)
		w := float64(box.Width) / float64(cropW)
		h := float64(box.Height) / float64(cropH)
		if cx < 0 || cy < 0 || cx > 1 || cy > 1 {
			continue
		}
		lines = append(lines, fmt.Sprintf("%d %.6f %.6f %.6f %.6f", cls, cx, cy, w, h))
	}
	return os.WriteFile(path, []byte(strings.Join(lines, "\n")+"\n"), 0o644)
}
