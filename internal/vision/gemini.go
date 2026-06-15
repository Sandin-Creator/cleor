package vision

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

const geminiBaseURL = "https://generativelanguage.googleapis.com/v1beta/models"

// GeminiGenerateJSON sends a text+image prompt to Gemini and parses a JSON object response.
func GeminiGenerateJSON(model, apiKey, prompt string, imageData []byte, mimeType string) (map[string]any, error) {
	if mimeType == "" {
		mimeType = "image/png"
	}

	var lastErr error
	for attempt := 0; attempt < 3; attempt++ {
		payload, err := geminiRequest(model, apiKey, prompt, imageData, mimeType)
		if err == nil {
			return payload, nil
		}
		lastErr = err
		msg := err.Error()
		if (strings.Contains(msg, "429") || strings.Contains(msg, "RESOURCE_EXHAUSTED")) && attempt < 2 {
			time.Sleep(time.Duration(15*(attempt+1)) * time.Second)
			continue
		}
		if strings.Contains(msg, "429") || strings.Contains(msg, "RESOURCE_EXHAUSTED") {
			return nil, fmt.Errorf(
				"Gemini quota exceeded for model %s. Wait a minute and retry, try --model gemini-2.5-flash, or enable billing at https://aistudio.google.com/",
				model,
			)
		}
		return nil, err
	}
	if lastErr != nil {
		return nil, lastErr
	}
	return map[string]any{}, nil
}

func geminiRequest(model, apiKey, prompt string, imageData []byte, mimeType string) (map[string]any, error) {
	b64 := base64.StdEncoding.EncodeToString(imageData)
	body := map[string]any{
		"contents": []map[string]any{{
			"parts": []map[string]any{
				{"text": prompt},
				{"inline_data": map[string]string{
					"mime_type": mimeType,
					"data":      b64,
				}},
			},
		}},
		"generationConfig": map[string]any{
			"temperature":      0.1,
			"responseMimeType": "application/json",
		},
	}
	raw, err := json.Marshal(body)
	if err != nil {
		return nil, err
	}

	url := fmt.Sprintf("%s/%s:generateContent?key=%s", geminiBaseURL, model, apiKey)
	req, err := http.NewRequest(http.MethodPost, url, bytes.NewReader(raw))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")

	client := &http.Client{Timeout: 180 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("Gemini API error %d: %s", resp.StatusCode, string(data))
	}

	var parsed struct {
		Candidates []struct {
			Content struct {
				Parts []struct {
					Text string `json:"text"`
				} `json:"parts"`
			} `json:"content"`
		} `json:"candidates"`
	}
	if err := json.Unmarshal(data, &parsed); err != nil {
		return nil, err
	}
	if len(parsed.Candidates) == 0 || len(parsed.Candidates[0].Content.Parts) == 0 {
		return map[string]any{}, nil
	}
	text := parsed.Candidates[0].Content.Parts[0].Text
	if text == "" {
		return map[string]any{}, nil
	}
	return parseJSONResponse(text)
}
