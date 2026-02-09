package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"

	"gemini-audiobook/internal/core/services"
)

func main() {
	ctx := context.Background()

	// Ensure API Key is present
	if os.Getenv("GOOGLE_GENAI_API_KEY") == "" {
		log.Fatal("GOOGLE_GENAI_API_KEY environment variable is required")
	}

	// Initialize Writer Service
	writerService, err := services.NewWriterService(ctx)
	if err != nil {
		log.Fatalf("Failed to init writer service: %v", err)
	}

	http.HandleFunc("/generate", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}

		// Read raw body as text input
		body, err := io.ReadAll(r.Body)
		if err != nil {
			http.Error(w, "Failed to read body", http.StatusBadRequest)
			return
		}
		defer r.Body.Close()

		input := string(body)
		if input == "" {
			http.Error(w, "Empty body", http.StatusBadRequest)
			return
		}

		// Generate script
		script, err := writerService.GenerateScript(r.Context(), input)
		if err != nil {
			log.Printf("Generation error: %v", err)
			http.Error(w, fmt.Sprintf("Generation failed: %v", err), http.StatusInternalServerError)
			return
		}

		// Return JSON
		w.Header().Set("Content-Type", "application/json")
		if err := json.NewEncoder(w).Encode(script); err != nil {
			log.Printf("Failed to encode response: %v", err)
		}
	})

	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}

	log.Printf("Server listening on port %s", port)
	if err := http.ListenAndServe(":"+port, nil); err != nil {
		log.Fatalf("Server failed: %v", err)
	}
}
