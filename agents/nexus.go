package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"time"
)

// nexusClient is a minimal OpenAI-compatible client for Fireworks Nexus.
// Every call uses model id "auto"; the response's "model" field names
// the model that actually served it, and we log it.
type nexusClient struct {
	baseURL string
	apiKey  string
	http    *http.Client
}

type chatMessage struct {
	Role       string     `json:"role"`
	Content    string     `json:"content,omitempty"`
	ToolCalls  []toolCall `json:"tool_calls,omitempty"`
	ToolCallID string     `json:"tool_call_id,omitempty"`
	Name       string     `json:"name,omitempty"`
}

type toolCall struct {
	ID       string `json:"id"`
	Type     string `json:"type"`
	Function struct {
		Name      string `json:"name"`
		Arguments string `json:"arguments"`
	} `json:"function"`
}

type toolDef struct {
	Type     string          `json:"type"`
	Function toolFunctionDef `json:"function"`
}

type toolFunctionDef struct {
	Name        string         `json:"name"`
	Description string         `json:"description"`
	Parameters  map[string]any `json:"parameters"`
}

type chatResult struct {
	Content          string
	ToolCalls        []toolCall
	Model            string
	PromptTokens     int
	CompletionTokens int
	CostUSD          float64
	LatencyMs        int64
	FinishReason     string
	// LengthRetried is true when the first attempt hit max_tokens with
	// empty content (all budget spent on reasoning) and was retried once
	// with a doubled budget.
	LengthRetried bool
}

func newNexusClient() (*nexusClient, error) {
	key, err := resolveAPIKey()
	if err != nil {
		return nil, err
	}
	base := os.Getenv("NEXUS_BASE_URL")
	if base == "" {
		base = "https://api.fireworks.ai/inference/v1"
	}
	return &nexusClient{
		baseURL: base,
		apiKey:  key,
		http:    &http.Client{Timeout: 240 * time.Second},
	}, nil
}

// resolveAPIKey looks in the environment first, then falls back to the
// local OpenCode Nexus provider config (dev convenience on this machine).
func resolveAPIKey() (string, error) {
	for _, env := range []string{"FIREWORKS_API_KEY", "NEXUS_API_KEY"} {
		if v := os.Getenv(env); v != "" {
			return v, nil
		}
	}
	home, err := os.UserHomeDir()
	if err == nil {
		path := filepath.Join(home, ".config", "opencode", "opencode.json")
		if raw, err := os.ReadFile(path); err == nil {
			var cfg struct {
				Provider map[string]struct {
					Options struct {
						APIKey string `json:"apiKey"`
					} `json:"options"`
				} `json:"provider"`
			}
			if json.Unmarshal(raw, &cfg) == nil {
				if p, ok := cfg.Provider["nexus-fireworks"]; ok && p.Options.APIKey != "" {
					return p.Options.APIKey, nil
				}
			}
		}
	}
	return "", fmt.Errorf("no API key: set FIREWORKS_API_KEY (or NEXUS_API_KEY)")
}

type chatRequest struct {
	Model       string        `json:"model"`
	Messages    []chatMessage `json:"messages"`
	MaxTokens   int           `json:"max_tokens,omitempty"`
	Temperature *float64      `json:"temperature,omitempty"`
	Tools       []toolDef     `json:"tools,omitempty"`
}

type chatResponse struct {
	Model   string `json:"model"`
	Choices []struct {
		FinishReason string `json:"finish_reason"`
		Message      struct {
			Content          *string    `json:"content"`
			ReasoningContent string     `json:"reasoning_content"`
			ToolCalls        []toolCall `json:"tool_calls"`
		} `json:"message"`
	} `json:"choices"`
	Usage struct {
		PromptTokens     int     `json:"prompt_tokens"`
		CompletionTokens int     `json:"completion_tokens"`
		Cost             float64 `json:"cost"`
	} `json:"usage"`
	Error *struct {
		Message string `json:"message"`
	} `json:"error"`
}

// Chat sends one completion request (optionally with tool definitions)
// and returns content and/or tool calls plus telemetry. modelRequested
// is "auto"; temperature < 0 means omit.
//
// If the first attempt burns its whole token budget on reasoning
// (finish_reason=length, empty content, no tool calls), it is retried
// once with a doubled budget; usage and latency are combined.
func (c *nexusClient) Chat(ctx context.Context, messages []chatMessage, toolDefs []toolDef, maxTokens int, temperature float64) (chatResult, error) {
	res, err := c.chatOnce(ctx, messages, toolDefs, maxTokens, temperature)
	if err != nil {
		return chatResult{}, err
	}
	if res.Content != "" || len(res.ToolCalls) > 0 {
		return res, nil
	}
	if res.FinishReason != "length" {
		return chatResult{}, fmt.Errorf("nexus: empty content (finish_reason=%s)", res.FinishReason)
	}
	// All budget spent on reasoning: retry once, doubled.
	retryTokens := maxTokens * 2
	if retryTokens < 32768 {
		retryTokens = 32768
	}
	retry, rerr := c.chatOnce(ctx, messages, toolDefs, retryTokens, temperature)
	if rerr != nil {
		return chatResult{}, rerr
	}
	if retry.Content == "" && len(retry.ToolCalls) == 0 {
		return chatResult{}, fmt.Errorf("nexus: empty content after doubled retry (finish_reason=%s); raise -max-tokens", retry.FinishReason)
	}
	retry.PromptTokens += res.PromptTokens
	retry.CompletionTokens += res.CompletionTokens
	retry.CostUSD += res.CostUSD
	retry.LatencyMs += res.LatencyMs
	retry.LengthRetried = true
	return retry, nil
}

func (c *nexusClient) chatOnce(ctx context.Context, messages []chatMessage, toolDefs []toolDef, maxTokens int, temperature float64) (chatResult, error) {
	req := chatRequest{Model: "auto", Messages: messages, MaxTokens: maxTokens, Tools: toolDefs}
	if temperature >= 0 {
		t := temperature
		req.Temperature = &t
	}
	body, err := json.Marshal(req)
	if err != nil {
		return chatResult{}, err
	}

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+"/chat/completions", bytes.NewReader(body))
	if err != nil {
		return chatResult{}, err
	}
	httpReq.Header.Set("Authorization", "Bearer "+c.apiKey)
	httpReq.Header.Set("Content-Type", "application/json")

	start := time.Now()
	resp, err := c.http.Do(httpReq)
	if err != nil {
		return chatResult{}, err
	}
	defer resp.Body.Close()
	latency := time.Since(start).Milliseconds()

	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		return chatResult{}, err
	}
	if resp.StatusCode != http.StatusOK {
		return chatResult{}, fmt.Errorf("nexus: HTTP %d: %s", resp.StatusCode, truncate(string(raw), 500))
	}
	var parsed chatResponse
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return chatResult{}, fmt.Errorf("nexus: decode: %w", err)
	}
	if parsed.Error != nil {
		return chatResult{}, fmt.Errorf("nexus: %s", parsed.Error.Message)
	}
	if len(parsed.Choices) == 0 {
		return chatResult{}, fmt.Errorf("nexus: no choices in response")
	}
	ch := parsed.Choices[0]
	content := ""
	if ch.Message.Content != nil {
		content = *ch.Message.Content
	}
	return chatResult{
		Content:          content,
		ToolCalls:        ch.Message.ToolCalls,
		Model:            parsed.Model,
		PromptTokens:     parsed.Usage.PromptTokens,
		CompletionTokens: parsed.Usage.CompletionTokens,
		CostUSD:          parsed.Usage.Cost,
		LatencyMs:        latency,
		FinishReason:     ch.FinishReason,
	}, nil
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "..."
}
