package services

import (
	"context"
	_ "embed"
	"fmt"
	"log"

	"gemini-audiobook/internal/core/domain"

	"github.com/firebase/genkit/go/ai"
	"github.com/firebase/genkit/go/genkit"
	"github.com/firebase/genkit/go/plugins/googlegenai"
)

//go:embed prompt.txt
var systemPrompt string

type WriterService struct {
	g    *genkit.Genkit
	flow func(context.Context, string) (domain.AudiobookScript, error)
}

func NewWriterService(ctx context.Context) (*WriterService, error) {
	// Initialize Genkit
	g := genkit.Init(ctx, genkit.WithPlugins(&googlegenai.GoogleAI{}))
	if g == nil {
		return nil, fmt.Errorf("failed to initialize genkit")
	}

	// Define the flow
	flowHandle := genkit.DefineFlow(g, "generateScript", func(ctx context.Context, input string) (domain.AudiobookScript, error) {
		fullPrompt := fmt.Sprintf("%s\n\n---\n\nDOCUMENTO ORIGINAL:\n%s", systemPrompt, input)

		// GenerateData returns (*T, metadata, error)
		scriptPtr, _, err := genkit.GenerateData[domain.AudiobookScript](ctx, g,
			ai.WithModelName("googleai/gemini-1.5-flash"),
			ai.WithPrompt(fullPrompt),
		)
		if err != nil {
			log.Printf("Genkit error: %v", err)
			return domain.AudiobookScript{}, err
		}
		if scriptPtr == nil {
			return domain.AudiobookScript{}, fmt.Errorf("generated script is nil")
		}
		return *scriptPtr, nil
	})

	// Wrap the Run call
	runFunc := func(c context.Context, i string) (domain.AudiobookScript, error) {
		return flowHandle.Run(c, i)
	}

	return &WriterService{g: g, flow: runFunc}, nil
}

func (s *WriterService) GenerateScript(ctx context.Context, input string) (domain.AudiobookScript, error) {
	return s.flow(ctx, input)
}
