package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"

	"gemini-audiobook/internal/core/services"
	"gemini-audiobook/internal/pkg/audioutils"

	"github.com/spf13/cobra"
)

func main() {
	var inputFile string
	var outputDir string

	var rootCmd = &cobra.Command{
		Use:   "gemini-audiobook",
		Short: "Convert text to audiobook using Gemini",
	}

	var convertCmd = &cobra.Command{
		Use:   "convert",
		Short: "Convert text file to audiobook",
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := context.Background()
			apiKey := os.Getenv("GOOGLE_GENAI_API_KEY")
			if apiKey == "" {
				return fmt.Errorf("GOOGLE_GENAI_API_KEY environment variable is required")
			}

			// 1. Read input
			content, err := os.ReadFile(inputFile)
			if err != nil {
				return fmt.Errorf("failed to read input file: %w", err)
			}

			// 2. Writer Service
			fmt.Println("Step 1: Generating script with Gemini...")
			writerService, err := services.NewWriterService(ctx)
			if err != nil {
				return fmt.Errorf("failed to init writer service: %w", err)
			}
			script, err := writerService.GenerateScript(ctx, string(content))
			if err != nil {
				return fmt.Errorf("failed to generate script: %w", err)
			}
			fmt.Printf("Generated %d script sections.\n", len(script))

			// 3. Narrator Service
			fmt.Println("Step 2: Generating audio with Gemini TTS...")
			narratorService := services.NewNarratorService(apiKey)
			audioFiles, err := narratorService.GenerateAudio(ctx, script, outputDir)
			if err != nil {
				return fmt.Errorf("failed to generate audio: %w", err)
			}
			fmt.Printf("Generated %d audio files in %s.\n", len(audioFiles), outputDir)

			// 4. Join Audio
			fmt.Println("Step 3: Joining audio files...")
			finalOutput := filepath.Join(outputDir, "audiobook.wav")
			if err := audioutils.JoinWavFiles(audioFiles, finalOutput); err != nil {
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

	if err := rootCmd.Execute(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
