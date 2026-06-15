package main

import (
	"flag"
	"fmt"
	"os"

	"github.com/cleor/cleor/internal/config"
	"github.com/cleor/cleor/internal/count"
)

func main() {
	roomsJSON := flag.String("rooms", "output/rooms.json", "Path to rooms.json from cleor-segment")
	output := flag.String("o", "output", "Output directory")
	model := flag.String("model", "gemini-2.5-flash", "Gemini model name")
	skipIfNoKey := flag.Bool("skip-if-no-key", false, "Exit successfully when GEMINI_API_KEY is not set")
	flag.Parse()

	if flag.NArg() > 0 {
		*roomsJSON = flag.Arg(0)
	}

	config.LoadEnvFile(config.DefaultEnvFile)

	opts := count.Options{
		RoomsJSONPath: *roomsJSON,
		OutputDir:     *output,
		ModelName:     *model,
		SkipIfNoKey:   *skipIfNoKey,
	}

	if _, err := count.CountFixtures(opts); err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
}
