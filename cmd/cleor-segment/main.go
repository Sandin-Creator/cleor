package main

import (
	"flag"
	"fmt"
	"os"

	"github.com/cleor/cleor/internal/room"
)

func main() {
	image := flag.String("image", "", "Blueprint image path (positional arg also accepted)")
	output := flag.String("o", "output", "Output directory")
	minWallArea := flag.Int("min-wall-area", 60, "Remove wall line components smaller than this (fixtures/text)")
	interiorClose := flag.Int("interior-close", 19, "Morphological close kernel to fill fixture gaps inside room (0=off)")
	bridgeClose := flag.Int("bridge-close", 35, "Bridge doorway gaps to include toilet stalls (0=off)")
	partitionMaxArea := flag.Int("partition-max-area", 800, "Max partition wall area to remove inside room zone")
	legacyMask := flag.Bool("legacy-mask", false, "Use legacy white-background walkable mask instead of thresh.png approach")
	threshold := flag.Int("threshold", 180, "Binarization threshold for walkable space")
	minAreaRatio := flag.Float64("min-area-ratio", 0.005, "Minimum room area as fraction of image")
	maxAreaRatio := flag.Float64("max-area-ratio", 0.15, "Maximum room area as fraction of image")
	flag.Parse()

	imgPath := *image
	if imgPath == "" && flag.NArg() > 0 {
		imgPath = flag.Arg(0)
	}
	if imgPath == "" {
		imgPath = "tmp/wc-crop.png"
	}

	if _, err := os.Stat(imgPath); err != nil {
		fmt.Fprintf(os.Stderr, "Error: image not found: %s\n", imgPath)
		os.Exit(1)
	}

	if err := os.MkdirAll(*output, 0o755); err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}

	_, err := room.SegmentRooms(imgPath, room.SegmentOptions{
		OutputDir:        *output,
		Threshold:        *threshold,
		MinAreaRatio:     *minAreaRatio,
		MaxAreaRatio:     *maxAreaRatio,
		MinWallArea:      *minWallArea,
		InteriorClose:    *interiorClose,
		BridgeClose:      *bridgeClose,
		PartitionMaxArea: *partitionMaxArea,
		UseThresh:        !*legacyMask,
	})
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
}
