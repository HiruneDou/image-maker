package main

import "github.com/modelcontextprotocol/go-sdk/mcp"

type schema = map[string]any

func strProp(desc string) schema {
	return schema{"type": "string", "description": desc}
}

func generateImageTool() *mcp.Tool {
	return &mcp.Tool{
		Name: "generate_image",
		Description: "Generate image(s) from a text prompt (and optional local reference images) via the OpenRouter Image API. " +
			"The images are saved to the local disk and the full path of each saved file is returned. " +
			"Only pass optional parameters when needed; not every model/provider supports every parameter, " +
			"and unsupported ones cause an error. Use list_image_models to see which models and parameters are available.",
		InputSchema: schema{
			"type":     "object",
			"required": []string{"prompt"},
			"properties": schema{
				"model":  strProp("OpenRouter image model slug, e.g. 'bytedance-seed/seedream-4.5', 'openai/gpt-image-2', 'google/gemini-2.5-flash-image', 'black-forest-labs/flux.2-pro'. Optional if OPENROUTER_IMAGE_MODEL is configured on the server."),
				"prompt": strProp("Text description of the image to generate (or, with input_images, how to transform them)."),
				"size":   strProp("Image size shorthand: a tier ('1K', '2K', '4K') or explicit pixels ('2048x2048'). Explicit pixels conflict with resolution/aspect_ratio."),
				"resolution": schema{
					"type":        "string",
					"enum":        []string{"512", "768", "1K", "1.5K", "2K", "4K"},
					"description": "Resolution tier. Concrete pixel dimensions are derived per provider. Combines with aspect_ratio.",
				},
				"aspect_ratio": strProp("Aspect ratio such as '1:1', '16:9', '9:16', '4:3', '3:4', '3:2', '2:3', '4:5', '5:4', '21:9', '9:21', '1:4', '4:1', or 'auto' to let the provider choose."),
				"n": schema{
					"type":        "integer",
					"minimum":     1,
					"maximum":     10,
					"description": "Maximum number of images to generate (1-10). Providers may return fewer; some reject n > 1.",
				},
				"quality": schema{
					"type":        "string",
					"enum":        []string{"auto", "low", "medium", "high"},
					"description": "Quality level. Providers without a quality setting ignore it.",
				},
				"output_format": schema{
					"type":        "string",
					"enum":        []string{"png", "jpeg", "webp", "svg"},
					"description": "Output file format. 'svg' is only for vectorization models. Provider default if omitted.",
				},
				"output_compression": schema{
					"type":        "integer",
					"minimum":     0,
					"maximum":     100,
					"description": "Compression level (0-100) for jpeg/webp output. Ignored for png.",
				},
				"background": schema{
					"type":        "string",
					"enum":        []string{"auto", "transparent", "opaque"},
					"description": "Background handling. 'transparent' returns a PNG with a transparent background (stickers, icons, cut-out assets); supported by google/gemini-nano-banana-3 and later, even if list_image_models does not list it. Use output_format 'png' with 'transparent'.",
				},
				"seed": schema{
					"type":        "integer",
					"description": "Seed for reproducible generation (where supported).",
				},
				"input_images": schema{
					"type":        "array",
					"items":       schema{"type": "string"},
					"description": "Local file paths of reference images for image-to-image generation / editing. The number of references accepted varies by model.",
				},
				"provider": schema{
					"type":        "object",
					"description": "Provider routing for models served by multiple providers. Slugs come from list_image_models (model + endpoints, 'provider_tag').",
					"properties": schema{
						"only":            schema{"type": "array", "items": schema{"type": "string"}, "description": "Allow only these provider slugs."},
						"order":           schema{"type": "array", "items": schema{"type": "string"}, "description": "Try provider slugs in this order."},
						"ignore":          schema{"type": "array", "items": schema{"type": "string"}, "description": "Exclude these provider slugs."},
						"sort":            schema{"type": "string", "enum": []string{"price", "throughput", "latency"}, "description": "Sort eligible providers."},
						"allow_fallbacks": schema{"type": "boolean", "description": "If false, stop after the primary provider fails instead of trying another."},
					},
				},
				"provider_options": schema{
					"type":                 "object",
					"description":          "Provider-specific parameters keyed by provider slug, e.g. {\"black-forest-labs\": {\"steps\": 40, \"guidance\": 3}}.",
					"additionalProperties": true,
				},
				"output_dir":      strProp("Directory to save images in. Relative paths resolve against the server's working directory. Defaults to IMAGE_MAKER_OUTPUT_DIR or './generated-images'."),
				"filename_prefix": strProp("Filename prefix for saved images (default 'image'). A timestamp, index and extension are appended."),
			},
		},
	}
}

func listImageModelsTool() *mcp.Tool {
	return &mcp.Tool{
		Name: "list_image_models",
		Description: "List OpenRouter image generation models with their supported parameters (e.g. resolution, seed). " +
			"Pass 'model' to get per-provider endpoint details (provider slugs, supported parameters, passthrough options, pricing) for that model.",
		InputSchema: schema{
			"type": "object",
			"properties": schema{
				"query": strProp("Case-insensitive substring filter applied to the model list."),
				"model": strProp("Model slug to fetch endpoint details for, e.g. 'bytedance-seed/seedream-4.5'."),
			},
		},
	}
}
