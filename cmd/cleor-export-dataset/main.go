package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"

	"github.com/cleor/cleor/internal/dataset"
	"github.com/cleor/cleor/internal/project"
	"github.com/cleor/cleor/pkg/models"
)

func main() {
	repo := flag.String("repo", ".", "Repository root")
	projectID := flag.String("project", "", "Project id (e.g. project_002)")
	all := flag.Bool("all", false, "Export all projects with review.json")
	version := flag.String("version", "", "Dataset version directory (e.g. v1). Default: active version")
	newVersion := flag.Bool("new-version", false, "Create and export to a new dataset version")
	flag.Parse()

	projectsRoot := filepath.Join(*repo, "projects")
	mgr := project.NewManager(projectsRoot)

	exportVersion := *version
	if *newVersion {
		v, err := dataset.NextVersion(*repo)
		if err != nil {
			fail(err)
		}
		exportVersion = v
		if err := dataset.SetActiveVersion(*repo, v); err != nil {
			fail(err)
		}
		fmt.Fprintf(os.Stderr, "Created dataset version %s\n", v)
	}

	if *all {
		list, err := mgr.List("")
		if err != nil {
			fail(err)
		}
		total := dataset.ExportResult{}
		for _, rec := range list {
			r, err := exportOne(mgr, *repo, rec.ProjectID, exportVersion)
			if err != nil {
				fmt.Fprintf(os.Stderr, "skip %s: %v\n", rec.ProjectID, err)
				continue
			}
			total.Approved += r.Approved
			total.Rejected += r.Rejected
			total.Skipped += r.Skipped
			total.SampleIDs = append(total.SampleIDs, r.SampleIDs...)
		}
		printResult(total)
		return
	}

	if *projectID == "" {
		fail(fmt.Errorf("-project is required (or use -all)"))
	}
	r, err := exportOne(mgr, *repo, *projectID, exportVersion)
	if err != nil {
		fail(err)
	}
	printResult(r)
}

func exportOne(mgr *project.Manager, repo, id, version string) (dataset.ExportResult, error) {
	rec, err := mgr.Load(id)
	if err != nil {
		return dataset.ExportResult{}, err
	}
	reviewPath := mgr.Path(id, "output/review.json")
	data, err := os.ReadFile(reviewPath)
	if err != nil {
		return dataset.ExportResult{}, fmt.Errorf("review.json: %w", err)
	}
	var review models.ReviewProject
	if err := json.Unmarshal(data, &review); err != nil {
		return dataset.ExportResult{}, err
	}
	blueprint := mgr.Path(id, rec.BlueprintImage)
	if blueprint == "" {
		blueprint = mgr.Path(id, rec.OriginalFile)
	}
	return dataset.ExportProject(review, dataset.Options{
		RepoRoot:     repo,
		ProjectID:    id,
		BlueprintAbs: blueprint,
		Version:      version,
	})
}

func printResult(r dataset.ExportResult) {
	fmt.Printf("Exported training dataset (%s): approved=%d rejected=%d skipped=%d samples=%d\n",
		r.Version, r.Approved, r.Rejected, r.Skipped, len(r.SampleIDs))
	for _, id := range r.SampleIDs {
		fmt.Printf("  - %s\n", id)
	}
}

func fail(err error) {
	fmt.Fprintf(os.Stderr, "Error: %v\n", err)
	os.Exit(1)
}
