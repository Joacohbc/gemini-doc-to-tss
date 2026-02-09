package core

import (
	"context"
	_ "embed"
	"encoding/base64"
	"fmt"
	"log"
	"mime"
	"os"
	"path/filepath"
	"strings"

	"gemini-audiobook/models"

	"github.com/firebase/genkit/go/ai"
	"github.com/firebase/genkit/go/genkit"
	"github.com/firebase/genkit/go/plugins/googlegenai"
)

//go:embed prompt.txt
var systemPrompt string

type WriterService struct {
	g    *genkit.Genkit
	flow func(context.Context, string) (models.AudiobookScript, error)
}

func NewWriterService(ctx context.Context) (*WriterService, error) {
	// Initialize Genkit
	g := genkit.Init(ctx, genkit.WithPlugins(&googlegenai.GoogleAI{}))
	if g == nil {
		return nil, fmt.Errorf("failed to initialize genkit")
	}

	// Define the flow
	flowHandle := genkit.DefineFlow(g, "generateScript", func(ctx context.Context, inputPath string) (models.AudiobookScript, error) {

		// Create the system prompt part
		promptPart := ai.NewTextPart(systemPrompt)

		// Create the content part based on input file type
		contentPart, err := createContentPart(inputPath)
		if err != nil {
			return models.AudiobookScript{}, fmt.Errorf("failed to process input file: %w", err)
		}

		// GenerateData returns (*T, metadata, error)
		// We use gemini-3-flash-preview for multimodal capabilities
		scriptPtr, _, err := genkit.GenerateData[models.AudiobookScript](ctx, g,
			ai.WithModelName("googleai/gemini-3-flash-preview"),
			ai.WithMessages(ai.NewUserMessage(promptPart, contentPart)),
		)
		if err != nil {
			log.Printf("Genkit error: %v", err)
			return models.AudiobookScript{}, err
		}
		if scriptPtr == nil {
			return models.AudiobookScript{}, fmt.Errorf("generated script is nil")
		}
		return *scriptPtr, nil
	})

	// Wrap the Run call
	runFunc := func(c context.Context, i string) (models.AudiobookScript, error) {
		return flowHandle.Run(c, i)
	}

	return &WriterService{g: g, flow: runFunc}, nil
}

func (s *WriterService) GenerateScript(ctx context.Context, inputPath string) (models.AudiobookScript, error) {
	return s.flow(ctx, inputPath)
}

func createContentPart(path string) (*ai.Part, error) {
	// If it's not a file but raw text (fallback for testing or if logic changes), treat as text
	if _, err := os.Stat(path); os.IsNotExist(err) {
		// Assume it's raw text if file doesn't exist
		return ai.NewTextPart(path), nil
	}

	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}

	ext := strings.ToLower(filepath.Ext(path))
	mimeType := mime.TypeByExtension(ext)
	if mimeType == "" {
		// Default to text/plain if unknown, or maybe application/octet-stream
		mimeType = "text/plain"
	}

	// For PDF and Images, we use Data URI scheme (inline data) as Genkit Go seems to support "data:" URLs in NewMediaPart
	// creating a data URI: data:[<mediatype>][;base64],<data>
	encoded := base64.StdEncoding.EncodeToString(data)
	dataURI := fmt.Sprintf("data:%s;base64,%s", mimeType, encoded)

	return ai.NewMediaPart(mimeType, dataURI), nil
}
