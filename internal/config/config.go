package config

import (
	"bufio"
	"os"
	"strconv"
	"strings"
)

const (
	DefaultReferenceDir    = "fixtures/reference"
	DefaultGroundTruthPath = "fixtures/test2-ground-truth.png"
	DefaultEnvFile         = ".env"
	DefaultVisionProvider  = "none"
	DefaultOpenRouterModel = "nvidia/nemotron-nano-12b-v2-vl:free"
	DefaultOllamaModel     = "qwen2.5vl:7b"
	DefaultOllamaHost      = "http://localhost:11434"
	DefaultPDFDPI          = 300
)

var OpenRouterFallbackModels = []string{
	"nvidia/nemotron-nano-12b-v2-vl:free",
	"google/gemma-4-31b-it:free",
	"google/gemma-4-26b-a4b-it:free",
}

// LoadEnvFile loads KEY=VALUE pairs from .env without overriding existing env vars.
func LoadEnvFile(path string) {
	f, err := os.Open(path)
	if err != nil {
		return
	}
	defer f.Close()

	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		key, val, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		key = strings.TrimSpace(key)
		val = strings.Trim(strings.TrimSpace(val), `"'`)
		if key == "" {
			continue
		}
		if os.Getenv(key) == "" {
			_ = os.Setenv(key, val)
		}
	}
}

func EnvBool(key string, def bool) bool {
	v := os.Getenv(key)
	if v == "" {
		return def
	}
	b, err := strconv.ParseBool(v)
	if err != nil {
		return def
	}
	return b
}

func EnvString(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func EnvInt(key string, def int) int {
	v := os.Getenv(key)
	if v == "" {
		return def
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return def
	}
	return n
}

func EnvFloat(key string, def float64) float64 {
	v := os.Getenv(key)
	if v == "" {
		return def
	}
	f, err := strconv.ParseFloat(v, 64)
	if err != nil {
		return def
	}
	return f
}

func ResolveAPIKey(provider string, explicit string) string {
	if explicit != "" {
		return explicit
	}
	switch provider {
	case "openrouter":
		return os.Getenv("OPENROUTER_API_KEY")
	case "gemini":
		if k := os.Getenv("GEMINI_API_KEY"); k != "" {
			return k
		}
		return os.Getenv("GOOGLE_API_KEY")
	}
	return ""
}

func DefaultVisionModel(provider string) string {
	switch provider {
	case "openrouter":
		return DefaultOpenRouterModel
	case "ollama":
		return DefaultOllamaModel
	case "none", "":
		return ""
	default:
		return "gemini-2.5-flash"
	}
}

// VisionProvider returns configured vision provider (default: none).
func VisionProvider() string {
	return EnvString("VISION_PROVIDER", DefaultVisionProvider)
}

// VisionRefineEnabled is true only when explicitly enabled with a real provider.
func VisionRefineEnabled() bool {
	if !EnvBool("VISION_REFINE", false) {
		return false
	}
	return VisionProviderEnabled()
}

// GeminiOnlyEnabled is true only when explicitly enabled with a real provider.
func GeminiOnlyEnabled() bool {
	if !EnvBool("GEMINI_ONLY", false) {
		return false
	}
	return VisionProviderEnabled()
}

// VisionProviderEnabled reports whether an external vision API may be called.
func VisionProviderEnabled() bool {
	p := strings.ToLower(strings.TrimSpace(VisionProvider()))
	return p != "" && p != "none"
}

// VisionAPIEnabled reports whether any vision API path is active.
func VisionAPIEnabled() bool {
	return VisionRefineEnabled() || GeminiOnlyEnabled()
}
