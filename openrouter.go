package main

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type config struct {
	APIKey       string
	BaseURL      string
	DefaultModel string
	OutputDir    string
}

func loadConfig() config {
	cfg := config{
		APIKey:       os.Getenv("OPENROUTER_API_KEY"),
		BaseURL:      strings.TrimRight(os.Getenv("OPENROUTER_BASE_URL"), "/"),
		DefaultModel: os.Getenv("OPENROUTER_IMAGE_MODEL"),
		OutputDir:    os.Getenv("IMAGE_MAKER_OUTPUT_DIR"),
	}
	if cfg.BaseURL == "" {
		cfg.BaseURL = "https://openrouter.ai/api/v1"
	}
	return cfg
}

var httpClient = &http.Client{Timeout: 10 * time.Minute}

func (c config) do(ctx context.Context, method, path string, body any) ([]byte, error) {
	if c.APIKey == "" {
		return nil, fmt.Errorf("OPENROUTER_API_KEY environment variable is not set")
	}
	var reader io.Reader
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			return nil, err
		}
		reader = bytes.NewReader(data)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.BaseURL+path, reader)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+c.APIKey)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("OpenRouter API returned %s: %s", resp.Status, strings.TrimSpace(string(data)))
	}
	return data, nil
}

type providerArgs struct {
	Only           []string        `json:"only,omitempty"`
	Order          []string        `json:"order,omitempty"`
	Ignore         []string        `json:"ignore,omitempty"`
	Sort           json.RawMessage `json:"sort,omitempty"`
	AllowFallbacks *bool           `json:"allow_fallbacks,omitempty"`
}

type generateArgs struct {
	Model             string         `json:"model"`
	Prompt            string         `json:"prompt"`
	Size              string         `json:"size"`
	Resolution        string         `json:"resolution"`
	AspectRatio       string         `json:"aspect_ratio"`
	N                 *int           `json:"n"`
	Quality           string         `json:"quality"`
	OutputFormat      string         `json:"output_format"`
	OutputCompression *int           `json:"output_compression"`
	Background        string         `json:"background"`
	Seed              *int64         `json:"seed"`
	InputImages       []string       `json:"input_images"`
	Provider          *providerArgs  `json:"provider"`
	ProviderOptions   map[string]any `json:"provider_options"`
	OutputDir         string         `json:"output_dir"`
	FilenamePrefix    string         `json:"filename_prefix"`
}

type imageResponse struct {
	Data []struct {
		B64JSON   string `json:"b64_json"`
		MediaType string `json:"media_type"`
	} `json:"data"`
	Usage json.RawMessage `json:"usage"`
}

func (s *app) generateImage(ctx context.Context, _ *mcp.CallToolRequest, a generateArgs) (*mcp.CallToolResult, any, error) {
	text, err := s.runGenerate(ctx, a)
	if err != nil {
		return nil, nil, err
	}
	return textResult(text), nil, nil
}

func (s *app) runGenerate(ctx context.Context, a generateArgs) (string, error) {
	if strings.TrimSpace(a.Prompt) == "" {
		return "", fmt.Errorf("prompt is required")
	}
	if a.Model == "" {
		a.Model = s.cfg.DefaultModel
	}
	if a.Model == "" {
		return "", fmt.Errorf("model is required (or set OPENROUTER_IMAGE_MODEL)")
	}

	body := map[string]any{"model": a.Model, "prompt": a.Prompt}
	setString := func(key, v string) {
		if v != "" {
			body[key] = v
		}
	}
	setString("size", a.Size)
	setString("resolution", a.Resolution)
	setString("aspect_ratio", a.AspectRatio)
	setString("quality", a.Quality)
	setString("output_format", a.OutputFormat)
	setString("background", a.Background)
	if a.N != nil {
		body["n"] = *a.N
	}
	if a.OutputCompression != nil {
		body["output_compression"] = *a.OutputCompression
	}
	if a.Seed != nil {
		body["seed"] = *a.Seed
	}

	if len(a.InputImages) > 0 {
		refs := make([]any, 0, len(a.InputImages))
		for _, p := range a.InputImages {
			u, err := imageToURL(p)
			if err != nil {
				return "", err
			}
			refs = append(refs, map[string]any{
				"type":      "image_url",
				"image_url": map[string]any{"url": u},
			})
		}
		body["input_references"] = refs
	}

	provider := map[string]any{}
	if p := a.Provider; p != nil {
		if len(p.Only) > 0 {
			provider["only"] = p.Only
		}
		if len(p.Order) > 0 {
			provider["order"] = p.Order
		}
		if len(p.Ignore) > 0 {
			provider["ignore"] = p.Ignore
		}
		if len(p.Sort) > 0 && string(p.Sort) != "null" {
			provider["sort"] = p.Sort
		}
		if p.AllowFallbacks != nil {
			provider["allow_fallbacks"] = *p.AllowFallbacks
		}
	}
	if len(a.ProviderOptions) > 0 {
		provider["options"] = a.ProviderOptions
	}
	if len(provider) > 0 {
		body["provider"] = provider
	}

	outDir, err := s.resolveOutputDir(a.OutputDir)
	if err != nil {
		return "", err
	}

	data, err := s.cfg.do(ctx, http.MethodPost, "/images", body)
	if err != nil {
		return "", err
	}
	var resp imageResponse
	if err := json.Unmarshal(data, &resp); err != nil {
		return "", fmt.Errorf("failed to parse OpenRouter response: %w", err)
	}
	if len(resp.Data) == 0 {
		return "", fmt.Errorf("OpenRouter returned no images: %s", truncate(string(data), 500))
	}

	prefix := sanitizeFilename(a.FilenamePrefix)
	if prefix == "" {
		prefix = "image"
	}
	stamp := time.Now().Format("20060102-150405")

	var paths []string
	for i, img := range resp.Data {
		bytesData, err := base64.StdEncoding.DecodeString(img.B64JSON)
		if err != nil {
			return "", fmt.Errorf("failed to decode image %d: %w", i+1, err)
		}
		ext := extensionFor(img.MediaType, bytesData, a.OutputFormat)
		path, err := writeUnique(outDir, fmt.Sprintf("%s-%s-%d", prefix, stamp, i+1), ext, bytesData)
		if err != nil {
			return "", err
		}
		paths = append(paths, path)
	}

	var sb strings.Builder
	fmt.Fprintf(&sb, "Generated %d image(s) with %s. Saved to:\n", len(paths), a.Model)
	for _, p := range paths {
		sb.WriteString(p + "\n")
	}
	if len(resp.Usage) > 0 && string(resp.Usage) != "null" {
		fmt.Fprintf(&sb, "usage: %s\n", resp.Usage)
	}
	return sb.String(), nil
}

type listArgs struct {
	Query string `json:"query"`
	Model string `json:"model"`
}

func (s *app) listImageModels(ctx context.Context, _ *mcp.CallToolRequest, a listArgs) (*mcp.CallToolResult, any, error) {
	text, err := s.runList(ctx, a)
	if err != nil {
		return nil, nil, err
	}
	return textResult(text), nil, nil
}

func (s *app) runList(ctx context.Context, a listArgs) (string, error) {

	if a.Model != "" {
		data, err := s.cfg.do(ctx, http.MethodGet, "/images/models/"+escapePath(a.Model)+"/endpoints", nil)
		if err != nil {
			return "", err
		}
		return string(data), nil
	}

	data, err := s.cfg.do(ctx, http.MethodGet, "/images/models", nil)
	if err != nil {
		return "", err
	}
	if a.Query == "" {
		return string(data), nil
	}
	var list struct {
		Data []json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal(data, &list); err != nil {
		return "", fmt.Errorf("failed to parse model list: %w", err)
	}
	q := strings.ToLower(a.Query)
	filtered := []json.RawMessage{}
	for _, m := range list.Data {
		if strings.Contains(strings.ToLower(string(m)), q) {
			filtered = append(filtered, m)
		}
	}
	out, err := json.Marshal(map[string]any{"data": filtered})
	return string(out), err
}

// escapePath escapes each segment of a model slug like "vendor/name".
func escapePath(slug string) string {
	parts := strings.Split(slug, "/")
	for i, p := range parts {
		parts[i] = url.PathEscape(p)
	}
	return strings.Join(parts, "/")
}

// imageToURL converts a local file path into a data URL. URLs pass through.
func imageToURL(p string) (string, error) {
	if strings.HasPrefix(p, "http://") || strings.HasPrefix(p, "https://") || strings.HasPrefix(p, "data:") {
		return p, nil
	}
	data, err := os.ReadFile(p)
	if err != nil {
		return "", fmt.Errorf("failed to read input image: %w", err)
	}
	mime := http.DetectContentType(data)
	if !strings.HasPrefix(mime, "image/") {
		return "", fmt.Errorf("input file is not a recognized image: %s", p)
	}
	return "data:" + mime + ";base64," + base64.StdEncoding.EncodeToString(data), nil
}

func (s *app) resolveOutputDir(arg string) (string, error) {
	dir := arg
	if dir == "" {
		dir = s.cfg.OutputDir
	}
	if dir == "" {
		dir = "generated-images"
	}
	abs, err := filepath.Abs(dir)
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(abs, 0o755); err != nil {
		return "", fmt.Errorf("failed to create output directory: %w", err)
	}
	return abs, nil
}

func extensionFor(mediaType string, data []byte, requested string) string {
	if mediaType == "" {
		mediaType = http.DetectContentType(data)
	}
	switch strings.ToLower(strings.Split(mediaType, ";")[0]) {
	case "image/png":
		return ".png"
	case "image/jpeg":
		return ".jpg"
	case "image/webp":
		return ".webp"
	case "image/gif":
		return ".gif"
	case "image/svg+xml":
		return ".svg"
	}
	switch requested {
	case "jpeg":
		return ".jpg"
	case "webp", "svg":
		return "." + requested
	}
	return ".png"
}

// writeUnique writes data without overwriting existing files and returns the full path.
func writeUnique(dir, base, ext string, data []byte) (string, error) {
	for i := 0; ; i++ {
		name := base + ext
		if i > 0 {
			name = fmt.Sprintf("%s_%d%s", base, i, ext)
		}
		path := filepath.Join(dir, name)
		f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
		if os.IsExist(err) {
			continue
		}
		if err != nil {
			return "", fmt.Errorf("failed to save image: %w", err)
		}
		_, werr := f.Write(data)
		cerr := f.Close()
		if werr != nil {
			return "", fmt.Errorf("failed to save image: %w", werr)
		}
		if cerr != nil {
			return "", fmt.Errorf("failed to save image: %w", cerr)
		}
		return path, nil
	}
}

func sanitizeFilename(s string) string {
	return strings.Map(func(r rune) rune {
		if strings.ContainsRune(`<>:"/\|?*`, r) || r < 32 {
			return '_'
		}
		return r
	}, strings.TrimSpace(s))
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "..."
}
