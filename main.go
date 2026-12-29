// image-maker is a stdio MCP server that generates images through the
// OpenRouter Image API.
package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"

	"github.com/joho/godotenv"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

const (
	serverName    = "image-maker"
	serverVersion = "0.2.0"
)

type app struct {
	cfg config
}

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()

	loadDotEnv()
	server := newServer(loadConfig())
	if err := server.Run(ctx, &mcp.StdioTransport{}); err != nil {
		fmt.Fprintln(os.Stderr, "server error:", err)
		os.Exit(1)
	}
}

// loadDotEnv loads .env from the working directory and then from the
// executable's directory. Existing environment variables are never overridden,
// and a missing file is ignored.
func loadDotEnv() {
	_ = godotenv.Load()
	if exe, err := os.Executable(); err == nil {
		_ = godotenv.Load(filepath.Join(filepath.Dir(exe), ".env"))
	}
}

func newServer(cfg config) *mcp.Server {
	a := &app{cfg: cfg}
	server := mcp.NewServer(
		&mcp.Implementation{Name: serverName, Version: serverVersion},
		&mcp.ServerOptions{
			Instructions: "Generate images with OpenRouter. Use generate_image to create image files on the local disk; the result lists the full path of every saved file.",
		},
	)
	mcp.AddTool(server, generateImageTool(), a.generateImage)
	mcp.AddTool(server, listImageModelsTool(), a.listImageModels)
	return server
}

func textResult(text string) *mcp.CallToolResult {
	return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: text}}}
}
