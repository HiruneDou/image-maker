package main

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

const tinyPNG = "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mP8z8BQDwAEhQGAhKmMIQAAAABJRU5ErkJggg=="

func connect(t *testing.T, cfg config) *mcp.ClientSession {
	t.Helper()
	ctx := context.Background()
	ct, st := mcp.NewInMemoryTransports()
	if _, err := newServer(cfg).Connect(ctx, st, nil); err != nil {
		t.Fatal(err)
	}
	session, err := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "1"}, nil).Connect(ctx, ct, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { session.Close() })
	return session
}

func TestGenerateImage(t *testing.T) {
	var got map[string]any
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/images" || r.Header.Get("Authorization") != "Bearer key" {
			http.Error(w, "bad request", http.StatusBadRequest)
			return
		}
		body, _ := io.ReadAll(r.Body)
		json.Unmarshal(body, &got)
		w.Write([]byte(`{"data":[{"b64_json":"` + tinyPNG + `","media_type":"image/png"}],"usage":{"cost":0.04}}`))
	}))
	defer api.Close()

	dir := t.TempDir()
	ref := filepath.Join(dir, "ref.png")
	if err := os.WriteFile(ref, pngBytes(t), 0o644); err != nil {
		t.Fatal(err)
	}
	session := connect(t, config{APIKey: "key", BaseURL: api.URL})

	res, err := session.CallTool(context.Background(), &mcp.CallToolParams{
		Name: "generate_image",
		Arguments: map[string]any{
			"model":            "vendor/model",
			"prompt":           "a cat",
			"aspect_ratio":     "16:9",
			"n":                1,
			"seed":             5,
			"input_images":     []string{ref},
			"provider":         map[string]any{"only": []string{"a"}, "allow_fallbacks": false},
			"provider_options": map[string]any{"a": map[string]any{"steps": 4}},
			"output_dir":       filepath.Join(dir, "out"),
		},
	})
	if err != nil || res.IsError {
		t.Fatalf("call failed: %v %+v", err, res)
	}

	text := res.Content[0].(*mcp.TextContent).Text
	files, _ := filepath.Glob(filepath.Join(dir, "out", "*.png"))
	if len(files) != 1 || !strings.Contains(text, files[0]) || !filepath.IsAbs(files[0]) {
		t.Fatalf("unexpected output files %v in %q", files, text)
	}

	if got["model"] != "vendor/model" || got["aspect_ratio"] != "16:9" || got["seed"] != float64(5) {
		t.Errorf("unexpected request: %v", got)
	}
	if _, ok := got["quality"]; ok {
		t.Errorf("unset parameters must not be sent: %v", got)
	}
	refs := got["input_references"].([]any)
	url := refs[0].(map[string]any)["image_url"].(map[string]any)["url"].(string)
	if !strings.HasPrefix(url, "data:image/png;base64,") {
		t.Errorf("input image not converted to data URL: %s", url)
	}
	provider := got["provider"].(map[string]any)
	if provider["allow_fallbacks"] != false || provider["options"] == nil {
		t.Errorf("unexpected provider: %v", provider)
	}
}

func TestGenerateImageAPIError(t *testing.T) {
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, `{"error":"unsupported parameter"}`, http.StatusBadRequest)
	}))
	defer api.Close()
	session := connect(t, config{APIKey: "key", BaseURL: api.URL, OutputDir: t.TempDir()})

	res, err := session.CallTool(context.Background(), &mcp.CallToolParams{
		Name:      "generate_image",
		Arguments: map[string]any{"model": "m", "prompt": "x", "quality": "high"},
	})
	if err != nil || !res.IsError || !strings.Contains(res.Content[0].(*mcp.TextContent).Text, "unsupported parameter") {
		t.Fatalf("expected tool error, got %v %+v", err, res)
	}
}

func TestGenerateImageRequiresModel(t *testing.T) {
	session := connect(t, config{APIKey: "key", OutputDir: t.TempDir()})
	res, err := session.CallTool(context.Background(), &mcp.CallToolParams{
		Name:      "generate_image",
		Arguments: map[string]any{"prompt": "x"},
	})
	if err != nil || !res.IsError {
		t.Fatalf("expected tool error, got %v %+v", err, res)
	}
}

func pngBytes(t *testing.T) []byte {
	t.Helper()
	b, err := base64.StdEncoding.DecodeString(tinyPNG)
	if err != nil {
		t.Fatal(err)
	}
	return b
}
