package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"

	"github.com/cleor/cleor/internal/review"
	"github.com/cleor/cleor/pkg/models"
)

func main() {
	project := flag.String("project", "project_001", "Project ID under projects/")
	projectsDir := flag.String("projects-dir", "projects", "Projects root")
	flag.Parse()

	root, _ := os.Getwd()
	id := *project
	annPath := filepath.Join(root, *projectsDir, id, "output", "annotations.json")
	data, err := os.ReadFile(annPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "read annotations: %v\n", err)
		os.Exit(1)
	}
	var meta models.AnnotationMetadata
	if err := json.Unmarshal(data, &meta); err != nil {
		fmt.Fprintf(os.Stderr, "parse annotations: %v\n", err)
		os.Exit(1)
	}
	roomGeo, _ := review.LoadRoomGeometry(filepath.Join(root, *projectsDir, id, "output", "rooms.json"))
	proj := review.FromAnnotations(meta, id, "original/blueprint.png", roomGeo)
	out, err := json.MarshalIndent(proj, "", "  ")
	if err != nil {
		fmt.Fprintf(os.Stderr, "marshal review: %v\n", err)
		os.Exit(1)
	}
	reviewPath := filepath.Join(root, *projectsDir, id, "output", "review.json")
	if err := os.WriteFile(reviewPath, out, 0o644); err != nil {
		fmt.Fprintf(os.Stderr, "write review: %v\n", err)
		os.Exit(1)
	}
	markers := 0
	for _, r := range proj.Rooms {
		markers += len(r.Markers)
	}
	fmt.Printf("wrote %s: rooms=%d markers=%d\n", reviewPath, len(proj.Rooms), markers)
}
