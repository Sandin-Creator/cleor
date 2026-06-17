package main

import (
	"flag"
	"fmt"
	"os"

	"github.com/cleor/cleor/internal/annotate"
	"github.com/cleor/cleor/internal/config"
	"github.com/cleor/cleor/pkg/models"
)

func main() {
	config.LoadEnvFile(config.DefaultEnvFile)

	image := flag.String("image", "", "Blueprint image path (positional arg also accepted)")
	output := flag.String("o", "output", "Output directory")
	model := flag.String("model", "", "Vision model override")
	provider := flag.String("provider", config.VisionProvider(), "Vision provider: none, openrouter, gemini, ollama")
	referenceDir := flag.String("reference-dir", config.DefaultReferenceDir, "Fixture reference images directory")
	skipFixtures := flag.Bool("skip-fixtures", false, "Only highlight labels")
	geminiOnly := flag.Bool("gemini-only", config.GeminiOnlyEnabled(), "Vision-only fixture detection (requires VISION_PROVIDER)")
	visionRefine := flag.Bool("vision-refine", config.VisionRefineEnabled(), "Hybrid: template + vision position refine")
	blueprintOnly := flag.Bool("blueprint-only", false, "Vision: blueprint crop only")
	noTwoPass := flag.Bool("no-gemini-two-pass", false, "Vision: single API pass")
	ollamaHost := flag.String("ollama-host", config.DefaultOllamaHost, "Ollama API host")
	cacheDir := flag.String("cache-dir", "", "Cache OCR results in this directory")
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

	modelName := *model
	if modelName == "" && *provider != "none" {
		modelName = config.DefaultVisionModel(*provider)
	}

	opts := models.AnnotateOptions{
		OutputDir:           *output,
		ModelName:           modelName,
		SkipFixtures:        *skipFixtures,
		ReferenceDir:        *referenceDir,
		GeminiOnly:          *geminiOnly,
		GeminiTwoPass:       !*noTwoPass,
		GeminiBlueprintOnly: *blueprintOnly,
		VisionProvider:      *provider,
		VisionRefine:        *visionRefine,
		OllamaHost:          *ollamaHost,
		CacheDir:            *cacheDir,
	}

	if err := annotate.Run(imgPath, *output, opts); err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
}
