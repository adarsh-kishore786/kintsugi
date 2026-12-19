package infra

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestChatRetriesOnLengthWithEmptyContent(t *testing.T) {
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req chatRequest
		_ = json.NewDecoder(r.Body).Decode(&req)
		calls++
		w.Header().Set("Content-Type", "application/json")
		if calls == 1 {
			_ = json.NewEncoder(w).Encode(map[string]any{
				"model": "greedy-reasoner",
				"choices": []any{map[string]any{
					"finish_reason": "length",
					"message":       map[string]any{"role": "assistant", "content": nil},
				}},
				"usage": map[string]any{"prompt_tokens": 100, "completion_tokens": 16384, "cost": 0.01},
			})
			return
		}
		if req.MaxTokens < 65536 {
			t.Errorf("retry max_tokens = %d, want >= 65536", req.MaxTokens)
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"model": "greedy-reasoner",
			"choices": []any{map[string]any{
				"finish_reason": "stop",
				"message":       map[string]any{"role": "assistant", "content": "ok"},
			}},
			"usage": map[string]any{"prompt_tokens": 100, "completion_tokens": 200, "cost": 0.002},
		})
	}))
	defer srv.Close()

	c := &nexusClient{baseURL: srv.URL, apiKey: "k", http: srv.Client()}
	res, err := c.Chat(t.Context(), []chatMessage{{Role: "user", Content: "hi"}}, nil, 32768, -1)
	if err != nil {
		t.Fatalf("Chat: %v", err)
	}
	if res.Content != "ok" || !res.LengthRetried {
		t.Fatalf("res = %+v", res)
	}
	if res.PromptTokens != 200 || res.CompletionTokens != 16584 {
		t.Fatalf("combined usage = %d/%d", res.PromptTokens, res.CompletionTokens)
	}
	if calls != 2 {
		t.Fatalf("calls = %d, want 2", calls)
	}
}

func TestChatNoRetryWhenContentPresent(t *testing.T) {
	srv := fakeNexus(t, func(req map[string]any) map[string]any {
		return fakeContentResponse("m", "hello")
	})
	c := &nexusClient{baseURL: srv.URL, apiKey: "k", http: srv.Client()}
	res, err := c.Chat(t.Context(), []chatMessage{{Role: "user", Content: "hi"}}, nil, 1024, -1)
	if err != nil {
		t.Fatalf("Chat: %v", err)
	}
	if res.LengthRetried || res.Content != "hello" {
		t.Fatalf("res = %+v", res)
	}
}
