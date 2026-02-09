package cli

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"os"

	"gemini-audiobook/core"
	appHttp "gemini-audiobook/http" // Alias to avoid conflict with stdlib

	"github.com/spf13/cobra"
)

var serverCmd = &cobra.Command{
	Use:   "server",
	Short: "Start the HTTP server",
	RunE: func(cmd *cobra.Command, args []string) error {
		ctx := context.Background()

		// Ensure API Key is present
		if os.Getenv("GOOGLE_GENAI_API_KEY") == "" {
			return fmt.Errorf("GOOGLE_GENAI_API_KEY environment variable is required")
		}

		// Initialize Writer Service
		writerService, err := core.NewWriterService(ctx)
		if err != nil {
			return fmt.Errorf("failed to init writer service: %w", err)
		}

		handler := appHttp.NewHandler(writerService)

		http.HandleFunc("/generate", handler.Generate)

		port := os.Getenv("PORT")
		if port == "" {
			port = "8080"
		}

		log.Printf("Server listening on port %s", port)
		return http.ListenAndServe(":"+port, nil)
	},
}

func init() {
	rootCmd.AddCommand(serverCmd)
}
