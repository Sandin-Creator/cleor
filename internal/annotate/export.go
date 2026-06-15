package annotate

import (
	"encoding/json"
	"os"

	"github.com/cleor/cleor/internal/fixture"
	"github.com/cleor/cleor/pkg/models"
)

// BuildMetadata constructs the annotations.json payload.
func BuildMetadata(
	imagePath string,
	highlights []models.LabelHighlight,
	fixtures []models.FixtureMarker,
	areas []models.PlanArea,
	audit, visionRefine []models.AuditNote,
	fixtureSource, fixtureNotes, provider, model string,
	opts models.AnnotateOptions,
	refs []fixture.FixtureRef,
) models.AnnotationMetadata {
	refPaths := make([]string, len(refs))
	for i, r := range refs {
		refPaths[i] = r.Path
	}

	var vp, vm *string
	if opts.GeminiOnly || opts.VisionRefine {
		vp = &provider
		vm = &model
	}

	return models.AnnotationMetadata{
		SourceImage:            imagePath,
		ReferenceImages:        refPaths,
		BathroomLabels:         highlights,
		Fixtures:               fixtures,
		Totals:                 CountFixtures(fixtures, ""),
		TotalsInsideBathrooms:  CountFixtures(fixtures, "inside_bathroom"),
		TotalsOutsideBathrooms: CountFixtures(fixtures, "outside_bathroom"),
		ByRoom:                 FixturesByRoom(fixtures),
		ByArea:                 FixturesByArea(fixtures),
		Areas:                  areas,
		FixtureNotes:           fixtureNotes,
		FixtureAudit:           audit,
		VisionRefine:           visionRefine,
		FixtureSource:          fixtureSource,
		VisionProvider:         vp,
		VisionModel:            vm,
	}
}

// WriteMetadata writes annotations.json.
func WriteMetadata(path string, meta models.AnnotationMetadata) error {
	data, err := json.MarshalIndent(meta, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o644)
}
