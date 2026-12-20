package service

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"prayer-reminder/internal/model"
)

// AIComposer membuat subject + body email. Implementasi bisa OpenAI/Anthropic-compatible.
type AIComposer interface {
	Compose(ctx context.Context, pt *model.PrayerTimes) (subject, body string, err error)
}

// OpenAIClient memanggil endpoint chat completions OpenAI-compatible.
type OpenAIClient struct {
	BaseURL string
	APIKey  string
	Model   string
	client  *http.Client
}

func NewOpenAIClient(baseURL, apiKey, model string) *OpenAIClient {
	return &OpenAIClient{
		BaseURL: strings.TrimRight(baseURL, "/"),
		APIKey:  apiKey,
		Model:   model,
		client:  &http.Client{Timeout: 20 * time.Second},
	}
}

func (a *OpenAIClient) Compose(ctx context.Context, pt *model.PrayerTimes) (string, string, error) {
	if a.APIKey == "" {
		return "", "", fmt.Errorf("AI_API_KEY kosong")
	}
	prompt := buildPrompt(pt)
	body := map[string]any{
		"model": a.Model,
		"messages": []map[string]string{
			{"role": "system", "content": "Kamu asisten yang menulis email ringkas dalam Bahasa Indonesia."},
			{"role": "user", "content": prompt},
		},
		"temperature": 0.3,
	}
	b, _ := json.Marshal(body)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, a.BaseURL+"/chat/completions", bytes.NewReader(b))
	if err != nil {
		return "", "", err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+a.APIKey)
	resp, err := a.client.Do(req)
	if err != nil {
		return "", "", err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode != 200 {
		return "", "", fmt.Errorf("ai: status %d", resp.StatusCode)
	}
	var out struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return "", "", err
	}
	if len(out.Choices) == 0 {
		return "", "", fmt.Errorf("ai: tidak ada jawaban")
	}
	subject := fmt.Sprintf("🕌 Jadwal Sholat — %s, %s", pt.CityName, pt.Date)
	return subject, out.Choices[0].Message.Content, nil
}

func buildPrompt(pt *model.PrayerTimes) string {
	return fmt.Sprintf(`Tulis email ringkas untuk mengingatkan jadwal sholat hari ini.
Kota: %s
Tanggal: %s
Imsak: %s
Subuh: %s
Terbit: %s
Dhuha: %s
Dzuhur: %s
Ashar: %s
Maghrib: %s
Isya: %s

Gunakan angka di atas apa adanya, jangan mengubah atau mengarang waktu. Tambahkan satu kalimat doa singkat.
Format HTML sederhana.`, pt.CityName, pt.Date, pt.Imsak, pt.Subuh, pt.Terbit, pt.Dhuha, pt.Dzuhur, pt.Ashar, pt.Maghrib, pt.Isya)
}
