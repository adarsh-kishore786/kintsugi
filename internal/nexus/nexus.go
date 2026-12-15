package nexus

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"time"
)

// Client calls a Fireworks-compatible chat endpoint. The default model is
// `auto`, so Nexus routes each patch attempt.
type Client struct {
	BaseURL string
	APIKey  string
	Model   string
	HTTP    *http.Client
}

func NewFromEnv() *Client {
	base := os.Getenv("NEXUS_BASE_URL")
	if base == "" {
		base = "https://api.fireworks.ai/inference/v1"
	}
	model := os.Getenv("NEXUS_MODEL")
	if model == "" {
		model = "auto"
	}
	return &Client{
		BaseURL: base,
		APIKey:  os.Getenv("FIREWORKS_API_KEY"),
		Model:   model,
		HTTP:    &http.Client{Timeout: 90 * time.Second},
	}
}

// Complete returns the text and the model that actually served the turn.
func (c *Client) Complete(ctx context.Context, system, user string) (string, string, error) {
	if c.APIKey == "" {
		return "", "", errors.New("FIREWORKS_API_KEY is not set")
	}

	body, err := json.Marshal(map[string]any{
		"model": c.Model,
		"messages": []map[string]string{
			{"role": "system", "content": system},
			{"role": "user", "content": user},
		},
		"temperature": 0.2,
	})
	if err != nil {
		return "", "", err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.BaseURL+"/chat/completions", bytes.NewReader(body))
	if err != nil {
		return "", "", err
	}
	req.Header.Set("Authorization", "Bearer "+c.APIKey)
	req.Header.Set("Content-Type", "application/json")

	res, err := c.HTTP.Do(req)
	if err != nil {
		return "", "", err
	}
	defer res.Body.Close()

	if res.StatusCode >= 300 {
		return "", "", errors.New("nexus: " + res.Status)
	}

	var payload struct {
		Model   string `json:"model"`
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
	}
	if err := json.NewDecoder(res.Body).Decode(&payload); err != nil {
		return "", "", err
	}
	if len(payload.Choices) == 0 {
		return "", payload.Model, errors.New("nexus: empty choices")
	}
	return payload.Choices[0].Message.Content, payload.Model, nil
}
