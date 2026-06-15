package vision

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"image"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/cleor/cleor/internal/config"
	"github.com/cleor/cleor/internal/fixture"
	"github.com/cleor/cleor/pkg/models"
	"gocv.io/x/gocv"
)

// Options configures vision API calls.
type Options struct {
	Provider      string
	Model         string
	APIKey        string
	TwoPass       bool
	BlueprintOnly bool
	OllamaHost    string
}

// DetectVisionOnly runs vision-only fixture detection (gemini_only mode).
func DetectVisionOnly(
	img gocv.Mat,
	highlights []models.LabelHighlight,
	imgW, imgH int,
	opts Options,
) ([]models.FixtureMarker, string, error) {
	if opts.Provider != "openrouter" && opts.Provider != "ollama" {
		return nil, "", fmt.Errorf("vision-only for provider %q not yet implemented in Go — use openrouter or ollama", opts.Provider)
	}

	x1, y1, x2, y2 := fixture.CombinedBathroomBounds(highlights, imgW, imgH, true, 40)
	crop := img.Region(image.Rect(x1, y1, x2, y2))
	defer crop.Close()
	if crop.Empty() {
		return nil, "", fmt.Errorf("combined bathroom crop is empty")
	}

	visionCrop := upscale(crop, 2.0)
	defer visionCrop.Close()

	roomLabels := roomLabelsText(highlights)
	prompt := locatePrompt(roomLabels, "## Find every toilet, sink, and urinal in this crop.")

	payload, err := visionJSON(opts, prompt, visionCrop)
	if err != nil {
		return nil, "", err
	}
	markers := markersFromPayload(payload, crop.Cols(), crop.Rows(), x1, y1)
	notes := ""
	if n, ok := payload["notes"].(string); ok {
		notes = n
	}
	return markers, notes, nil
}

// RefinePositions adjusts template marker coordinates using per-room vision calls.
func RefinePositions(
	img gocv.Mat,
	markers []models.FixtureMarker,
	highlights []models.LabelHighlight,
	imgW, imgH int,
	opts Options,
) ([]models.FixtureMarker, []models.AuditNote, error) {
	if opts.Provider != "openrouter" && opts.Provider != "ollama" {
		return markers, nil, fmt.Errorf("vision refine for %q not yet implemented", opts.Provider)
	}

	var allVision []models.FixtureMarker
	var notes []models.AuditNote

	for _, h := range highlights {
		roomID := strings.ToUpper(h.RoomID)
		roomMarkers := markersForHighlight(markers, h, imgW, imgH)
		if len(roomMarkers) == 0 {
			continue
		}

		x1, y1, x2, y2 := fixture.BathroomZoneBounds(h, imgW, imgH, 320, 220, 60, len(roomID) == 1 && (roomID == "N" || roomID == "M"))
		crop := img.Region(image.Rect(x1, y1, x2, y2))
		if crop.Empty() {
			crop.Close()
			continue
		}
		cw, ch := crop.Cols(), crop.Rows()

		counts := map[string]int{}
		for _, m := range roomMarkers {
			counts[m.Type]++
		}

		prompt := refinePrompt(h, roomMarkers, counts, x1, y1, cw, ch, roomID)
		visionCrop := upscale(crop, 2.0)
		crop.Close()

		fmt.Printf("  Vision refine room %s: %dT/%dS/%dU (%dx%dpx)...\n",
			roomID, counts[models.FixtureToilet], counts[models.FixtureSink], counts[models.FixtureUrinal], cw, ch)

		payload, err := visionJSON(opts, prompt, visionCrop)
		visionCrop.Close()
		if err != nil {
			notes = append(notes, models.AuditNote{"room_id": roomID, "error": err.Error()})
			continue
		}

		roomVision := markersFromPayload(payload, cw, ch, x1, y1)
		for i := range roomVision {
			roomVision[i].Location = "inside_bathroom"
			roomVision[i].RoomID = roomID
		}
		allVision = append(allVision, roomVision...)
	}

	if len(allVision) == 0 {
		return markers, notes, nil
	}
	refined, shiftNotes := mergeVisionRefined(markers, allVision)
	return refined, append(notes, shiftNotes...), nil
}

func visionJSON(opts Options, prompt string, img gocv.Mat) (map[string]any, error) {
	png, err := encodePNG(img)
	if err != nil {
		return nil, err
	}
	switch opts.Provider {
	case "openrouter":
		return openRouterCall(opts.Model, opts.APIKey, prompt, png)
	case "ollama":
		host := opts.OllamaHost
		if host == "" {
			host = config.DefaultOllamaHost
		}
		return ollamaCall(host, opts.Model, prompt, png)
	default:
		return nil, fmt.Errorf("unknown provider %s", opts.Provider)
	}
}

func openRouterCall(model, apiKey, prompt string, png []byte) (map[string]any, error) {
	modelsToTry := []string{model}
	for _, m := range config.OpenRouterFallbackModels {
		if m != model {
			modelsToTry = append(modelsToTry, m)
		}
	}
	var lastErr error
	for _, candidate := range modelsToTry {
		payload, err := openRouterRequest(candidate, apiKey, prompt, png)
		if err == nil {
			return payload, nil
		}
		lastErr = err
		if strings.Contains(err.Error(), "404") {
			fmt.Printf("  OpenRouter model unavailable: %s\n", candidate)
			continue
		}
		return nil, err
	}
	return nil, lastErr
}

func openRouterRequest(model, apiKey, prompt string, png []byte) (map[string]any, error) {
	b64 := base64.StdEncoding.EncodeToString(png)
	body := map[string]any{
		"model": model,
		"messages": []map[string]any{{
			"role": "user",
			"content": []map[string]any{
				{"type": "text", "text": prompt},
				{"type": "image_url", "image_url": map[string]string{
					"url": "data:image/png;base64," + b64,
				}},
			},
		}},
		"temperature":     0,
		"response_format": map[string]string{"type": "json_object"},
	}
	raw, _ := json.Marshal(body)

	req, err := http.NewRequest(http.MethodPost, "https://openrouter.ai/api/v1/chat/completions", bytes.NewReader(raw))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+apiKey)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("HTTP-Referer", "https://github.com/cleor")
	req.Header.Set("X-Title", "Cleor Blueprint Annotator")

	client := &http.Client{Timeout: 180 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("OpenRouter API error %d: %s", resp.StatusCode, string(data))
	}

	var parsed struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
	}
	if err := json.Unmarshal(data, &parsed); err != nil {
		return nil, err
	}
	if len(parsed.Choices) == 0 {
		return map[string]any{}, nil
	}
	return parseJSONResponse(parsed.Choices[0].Message.Content)
}

func ollamaCall(host, model, prompt string, png []byte) (map[string]any, error) {
	b64 := base64.StdEncoding.EncodeToString(png)
	body := map[string]any{
		"model":    model,
		"messages": []map[string]any{{"role": "user", "content": prompt, "images": []string{b64}}},
		"stream":   false,
		"format":   "json",
		"options":  map[string]any{"temperature": 0},
	}
	raw, _ := json.Marshal(body)
	url := strings.TrimRight(host, "/") + "/api/chat"
	resp, err := http.Post(url, "application/json", bytes.NewReader(raw))
	if err != nil {
		return nil, fmt.Errorf("Ollama not reachable at %s: %w", host, err)
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(resp.Body)
	var parsed struct {
		Message struct {
			Content string `json:"content"`
		} `json:"message"`
	}
	if err := json.Unmarshal(data, &parsed); err != nil {
		return nil, err
	}
	return parseJSONResponse(parsed.Message.Content)
}

func encodePNG(img gocv.Mat) ([]byte, error) {
	buf, err := gocv.IMEncode(gocv.PNGFileExt, img)
	if err != nil {
		return nil, err
	}
	return buf, nil
}

func upscale(img gocv.Mat, factor float64) gocv.Mat {
	if factor <= 1.0 {
		return img.Clone()
	}
	out := gocv.NewMat()
	gocv.Resize(img, &out, image.Point{}, factor, factor, gocv.InterpolationCubic)
	return out
}
