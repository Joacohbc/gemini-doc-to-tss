package domain

type ScriptSection struct {
	ID      string `json:"id"`
	Title   string `json:"title"`
	Content string `json:"content"` // Texto plano para el TTS
}

type AudiobookScript []ScriptSection
