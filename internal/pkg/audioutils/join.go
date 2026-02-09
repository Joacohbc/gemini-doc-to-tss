package audioutils

import (
	"encoding/binary"
	"fmt"
	"io"
	"os"
)

type WavParams struct {
	NumChannels   uint16
	SampleRate    uint32
	BitsPerSample uint16
}

type fileInfo struct {
	path      string
	dataStart int64
	dataSize  uint32
}

// JoinWavFiles concatenates multiple WAV files into a single WAV file.
// It ensures that all input files have compatible parameters (SampleRate, Channels, BitsPerSample).
func JoinWavFiles(inputs []string, outputPath string) error {
	if len(inputs) == 0 {
		return fmt.Errorf("no input files provided")
	}

	// 1. Validate inputs and calculate total size
	var firstParams WavParams
	var fileInfos []fileInfo
	var totalDataSize uint32

	for i, input := range inputs {
		params, start, size, err := parseWav(input)
		if err != nil {
			return fmt.Errorf("failed to parse %s: %w", input, err)
		}

		if i == 0 {
			firstParams = params
		} else {
			if params != firstParams {
				return fmt.Errorf("incompatible format in %s: expected %+v, got %+v", input, firstParams, params)
			}
		}

		fileInfos = append(fileInfos, fileInfo{
			path:      input,
			dataStart: start,
			dataSize:  size,
		})
		totalDataSize += size
	}

	// 2. Create output file
	out, err := os.Create(outputPath)
	if err != nil {
		return fmt.Errorf("failed to create output file: %w", err)
	}
	defer out.Close()

	// 3. Write Header
	if err := writeWavHeader(out, firstParams, totalDataSize); err != nil {
		return fmt.Errorf("failed to write header: %w", err)
	}

	// 4. Append Data
	for _, info := range fileInfos {
		if err := appendWavData(out, info); err != nil {
			return fmt.Errorf("failed to append data from %s: %w", info.path, err)
		}
	}

	return nil
}

func parseWav(filepath string) (WavParams, int64, uint32, error) {
	f, err := os.Open(filepath)
	if err != nil {
		return WavParams{}, 0, 0, err
	}
	defer f.Close()

	// Read RIFF header
	buf := make([]byte, 12)
	if _, err := io.ReadFull(f, buf); err != nil {
		return WavParams{}, 0, 0, err
	}
	if string(buf[0:4]) != "RIFF" || string(buf[8:12]) != "WAVE" {
		return WavParams{}, 0, 0, fmt.Errorf("invalid WAV header")
	}

	var params WavParams
	foundFmt := false
	foundData := false
	var dataStart int64
	var dataSize uint32

	// Iterate chunks
	for {
		var chunkHeader struct {
			ID   [4]byte
			Size uint32
		}
		if err := binary.Read(f, binary.LittleEndian, &chunkHeader); err != nil {
			if err == io.EOF {
				break
			}
			return WavParams{}, 0, 0, err
		}

		chunkID := string(chunkHeader.ID[:])

		if chunkID == "fmt " {
			var fmtData struct {
				AudioFormat   uint16
				NumChannels   uint16
				SampleRate    uint32
				ByteRate      uint32
				BlockAlign    uint16
				BitsPerSample uint16
			}
			if chunkHeader.Size < 16 {
				return WavParams{}, 0, 0, fmt.Errorf("fmt chunk too small")
			}
			if err := binary.Read(f, binary.LittleEndian, &fmtData); err != nil {
				return WavParams{}, 0, 0, err
			}
			params.NumChannels = fmtData.NumChannels
			params.SampleRate = fmtData.SampleRate
			params.BitsPerSample = fmtData.BitsPerSample
			foundFmt = true

			// Skip extra bytes
			if chunkHeader.Size > 16 {
				if _, err := f.Seek(int64(chunkHeader.Size-16), io.SeekCurrent); err != nil {
					return WavParams{}, 0, 0, err
				}
			}
		} else if chunkID == "data" {
			dataSize = chunkHeader.Size
			currentPos, _ := f.Seek(0, io.SeekCurrent)
			dataStart = currentPos
			foundData = true
			break // Found data, we are done
		} else {
			// Skip unknown chunk
			if _, err := f.Seek(int64(chunkHeader.Size), io.SeekCurrent); err != nil {
				return WavParams{}, 0, 0, err
			}
		}
	}

	if !foundFmt {
		return WavParams{}, 0, 0, fmt.Errorf("fmt chunk not found")
	}
	if !foundData {
		return WavParams{}, 0, 0, fmt.Errorf("data chunk not found")
	}

	return params, dataStart, dataSize, nil
}

func writeWavHeader(w io.Writer, params WavParams, dataSize uint32) error {
	byteRate := params.SampleRate * uint32(params.NumChannels) * uint32(params.BitsPerSample) / 8
	blockAlign := params.NumChannels * params.BitsPerSample / 8
	chunkSize := 36 + dataSize

	// Helpers
	writeString := func(s string) error {
		_, err := io.WriteString(w, s)
		return err
	}
	writeBinary := func(v interface{}) error {
		return binary.Write(w, binary.LittleEndian, v)
	}

	if err := writeString("RIFF"); err != nil { return err }
	if err := writeBinary(chunkSize); err != nil { return err }
	if err := writeString("WAVE"); err != nil { return err }

	if err := writeString("fmt "); err != nil { return err }
	if err := writeBinary(uint32(16)); err != nil { return err }
	if err := writeBinary(uint16(1)); err != nil { return err } // PCM
	if err := writeBinary(params.NumChannels); err != nil { return err }
	if err := writeBinary(params.SampleRate); err != nil { return err }
	if err := writeBinary(byteRate); err != nil { return err }
	if err := writeBinary(blockAlign); err != nil { return err }
	if err := writeBinary(params.BitsPerSample); err != nil { return err }

	if err := writeString("data"); err != nil { return err }
	if err := writeBinary(dataSize); err != nil { return err }

	return nil
}

func appendWavData(w io.Writer, info fileInfo) error {
	f, err := os.Open(info.path)
	if err != nil {
		return err
	}
	defer f.Close()

	if _, err := f.Seek(info.dataStart, io.SeekStart); err != nil {
		return err
	}

	// Copy exactly dataSize bytes
	copied, err := io.CopyN(w, f, int64(info.dataSize))
	if err != nil {
		return err
	}
	if copied != int64(info.dataSize) {
		return fmt.Errorf("copied %d bytes, expected %d", copied, info.dataSize)
	}
	return nil
}
