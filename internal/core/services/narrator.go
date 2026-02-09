package services

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sync"

	"gemini-audiobook/internal/core/domain"
)

type NarratorService struct {
	apiKey string
}

func NewNarratorService(apiKey string) *NarratorService {
	return &NarratorService{apiKey: apiKey}
}

// GenerateAudio processes the script and returns the list of generated WAV files in order.
func (s *NarratorService) GenerateAudio(ctx context.Context, script domain.AudiobookScript, outputDir string) ([]string, error) {
	if err := os.MkdirAll(outputDir, 0755); err != nil {
		return nil, fmt.Errorf("failed to create output directory: %w", err)
	}

	var wg sync.WaitGroup
	sem := make(chan struct{}, 5) // Semaphore for 5 concurrent requests

	// Results map to keep track of order
	type result struct {
		index int
		path  string
		err   error
	}
	resultsChan := make(chan result, len(script))

	for i, section := range script {
		wg.Add(1)
		go func(i int, sec domain.ScriptSection) {
			defer wg.Done()
			sem <- struct{}{}        // Acquire
			defer func() { <-sem }() // Release

			// Use Index for filename to ensure order.
			filename := filepath.Join(outputDir, fmt.Sprintf("section_%03d.wav", i+1))

			// Call API
			err := s.callGeminiTTS(ctx, sec.Content, filename)
			resultsChan <- result{index: i, path: filename, err: err}
		}(i, section)
	}

	wg.Wait()
	close(resultsChan)

	// Collect results
	var filePaths = make([]string, len(script))
	var errs []error

	for res := range resultsChan {
		if res.err != nil {
			errs = append(errs, fmt.Errorf("section %d: %w", res.index, res.err))
		} else {
			filePaths[res.index] = res.path
		}
	}

	if len(errs) > 0 {
		return nil, fmt.Errorf("errors generating audio: %v", errs)
	}

	return filePaths, nil
}

func (s *NarratorService) callGeminiTTS(ctx context.Context, text string, outputPath string) error {
	// Using gemini-2.0-flash-exp as it is likely to support the new audio generation capabilities
	url := fmt.Sprintf("https://generativelanguage.googleapis.com/v1beta/models/gemini-2.0-flash-exp:generateContent?key=%s", s.apiKey)

	payload := map[string]interface{}{
		"contents": []map[string]interface{}{
			{
				"parts": []map[string]interface{}{
					{"text": text},
				},
			},
		},
		"generationConfig": map[string]interface{}{
			"responseModalities": []string{"AUDIO"},
			"speechConfig": map[string]interface{}{
				"voiceConfig": map[string]interface{}{
					"prebuiltVoiceConfig": map[string]interface{}{
						"voiceName": "Puck",
					},
				},
			},
		},
	}

	jsonData, err := json.Marshal(payload)
	if err != nil {
		return err
	}

	req, err := http.NewRequestWithContext(ctx, "POST", url, bytes.NewBuffer(jsonData))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode != 200 {
		body, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("api request failed with status %d: %s", resp.StatusCode, string(body))
	}

	var response struct {
		Candidates []struct {
			Content struct {
				Parts []struct {
					InlineData struct {
						MimeType string `json:"mimeType"`
						Data     string `json:"data"`
					} `json:"inlineData"`
				} `json:"parts"`
			} `json:"content"`
		} `json:"candidates"`
	}

	if err := json.NewDecoder(resp.Body).Decode(&response); err != nil {
		return err
	}

	if len(response.Candidates) == 0 || len(response.Candidates[0].Content.Parts) == 0 {
		return fmt.Errorf("no content generated")
	}

	part := response.Candidates[0].Content.Parts[0]
	// The data is base64 encoded PCM (usually)
	audioData, err := base64.StdEncoding.DecodeString(part.InlineData.Data)
	if err != nil {
		return err
	}

	// Wrap PCM in WAV
	// Assumption: 24kHz, 1 channel, 16-bit based on typical Gemini TTS output
	return saveWav(outputPath, audioData, 24000, 1, 16)
}

func saveWav(filename string, pcmData []byte, sampleRate int, channels int, bitsPerSample int) (err error) {
	f, err := os.Create(filename)
	if err != nil {
		return err
	}
	defer func() {
		if closeErr := f.Close(); closeErr != nil && err == nil {
			err = closeErr
		}
	}()

	// Helpers to handle errors during write
	writeString := func(s string) {
		if err != nil {
			return
		}
		_, err = f.WriteString(s)
	}
	writeBinary := func(v interface{}) {
		if err != nil {
			return
		}
		err = binary.Write(f, binary.LittleEndian, v)
	}
	writeBytes := func(b []byte) {
		if err != nil {
			return
		}
		_, err = f.Write(b)
	}

	// WAV Header
	byteRate := sampleRate * channels * bitsPerSample / 8
	blockAlign := channels * bitsPerSample / 8
	dataSize := len(pcmData)
	chunkSize := 36 + dataSize

	// Write RIFF
	writeString("RIFF")
	writeBinary(uint32(chunkSize))
	writeString("WAVE")

	// Write fmt
	writeString("fmt ")
	writeBinary(uint32(16)) // Subchunk1Size
	writeBinary(uint16(1))  // AudioFormat (1=PCM)
	writeBinary(uint16(channels))
	writeBinary(uint32(sampleRate))
	writeBinary(uint32(byteRate))
	writeBinary(uint16(blockAlign))
	writeBinary(uint16(bitsPerSample))

	// Write data
	writeString("data")
	writeBinary(uint32(dataSize))
	writeBytes(pcmData)

	return err
}
