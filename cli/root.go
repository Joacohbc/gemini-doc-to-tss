package cli

import (
	"context"
	"fmt"
	"os"
	"path/filepath"

	"gemini-audiobook/core"

	"github.com/spf13/cobra"
)

var rootCmd = &cobra.Command{
	Use:   "gemini-audiobook",
	Short: "Convert text to audiobook using Gemini",
}

func Execute() error {
	return rootCmd.Execute()
}

func init() {
	var inputFile string
	var outputDir string

	var convertCmd = &cobra.Command{
		Use:   "convert",
		Short: "Convert text file to audiobook",
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := context.Background()
			apiKey := os.Getenv("GOOGLE_GENAI_API_KEY")
			if apiKey == "" {
				return fmt.Errorf("GOOGLE_GENAI_API_KEY environment variable is required")
			}

			// 1. Writer Service (now accepts file path)
			fmt.Printf("Step 1: Generating script with Gemini from %s...\n", inputFile)
			writerService, err := core.NewWriterService(ctx)
			if err != nil {
				return fmt.Errorf("failed to init writer service: %w", err)
			}
			script, err := writerService.GenerateScript(ctx, inputFile)
			if err != nil {
				return fmt.Errorf("failed to generate script: %w", err)
			}
			fmt.Printf("Generated %d script sections.\n", len(script))

			// 3. Narrator Service
			fmt.Println("Step 2: Generating audio with Gemini TTS...")
			narratorService := core.NewNarratorService(apiKey)
			audioFiles, err := narratorService.GenerateAudio(ctx, script, outputDir)
			if err != nil {
				return fmt.Errorf("failed to generate audio: %w", err)
			}
			fmt.Printf("Generated %d audio files in %s.\n", len(audioFiles), outputDir)

			// 4. Join Audio
			fmt.Println("Step 3: Joining audio files...")
			finalOutput := filepath.Join(outputDir, "audiobook.wav")
			if err := core.JoinWavFiles(audioFiles, finalOutput); err != nil {
				return fmt.Errorf("failed to join wav files: %w", err)
			}

			fmt.Printf("Success! Audiobook created at: %s\n", finalOutput)
			return nil
		},
	}

	convertCmd.Flags().StringVarP(&inputFile, "input", "i", "", "Input text file (required)")
	convertCmd.Flags().StringVarP(&outputDir, "output", "o", "./output", "Output directory")
	convertCmd.MarkFlagRequired("input")

	rootCmd.AddCommand(convertCmd)
}
