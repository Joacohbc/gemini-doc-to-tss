package http

import (
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"

	"gemini-audiobook/core"
)

type Handler struct {
	writerService *core.WriterService
}

func NewHandler(writerService *core.WriterService) *Handler {
	return &Handler{writerService: writerService}
}

func (h *Handler) Generate(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	// 10MB limit for upload
	if err := r.ParseMultipartForm(10 << 20); err != nil {
		http.Error(w, "Failed to parse form data", http.StatusBadRequest)
		return
	}

	file, header, err := r.FormFile("file")
	if err != nil {
		http.Error(w, "Missing 'file' field", http.StatusBadRequest)
		return
	}
	defer file.Close()

	// Save temp file
	tempFile, err := os.CreateTemp("", "upload-*"+header.Filename)
	if err != nil {
		http.Error(w, "Failed to create temp file", http.StatusInternalServerError)
		return
	}
	defer os.Remove(tempFile.Name()) // Clean up
	defer tempFile.Close()

	if _, err := io.Copy(tempFile, file); err != nil {
		http.Error(w, "Failed to save upload", http.StatusInternalServerError)
		return
	}

	// Important: close file to flush write before reading in service
	tempFile.Close()

	// Generate script
	script, err := h.writerService.GenerateScript(r.Context(), tempFile.Name())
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
}
