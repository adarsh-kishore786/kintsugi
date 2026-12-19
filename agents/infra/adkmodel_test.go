package infra

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"google.golang.org/adk/v2/model"
	"google.golang.org/genai"
)

func TestNexusModelConvertsRequestAndResponse(t *testing.T) {
	var gotReq map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(body, &gotReq)
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(fakeToolCallResponse("replay", `{"schedule":"seed-001.json"}`))
	}))
	defer srv.Close()

	client := &nexusClient{baseURL: srv.URL, apiKey: "k", http: srv.Client()}
	m := newNexusModel("auto", client)

	req := &model.LLMRequest{
		Contents: []*genai.Content{
			genai.NewContentFromText("fix the store", "user"),
		},
		Config: &genai.GenerateContentConfig{
			SystemInstruction: genai.NewContentFromText("you are heal", "user"),
			MaxOutputTokens:   2048,
			Tools: []*genai.Tool{{
				FunctionDeclarations: []*genai.FunctionDeclaration{{
					Name:        "replay",
					Description: "replay a schedule",
					ParametersJsonSchema: map[string]any{
						"type":       "object",
						"properties": map[string]any{"schedule": map[string]any{"type": "string"}},
					},
				}},
			}},
		},
	}

	var res *model.LLMResponse
	for r, err := range m.GenerateContent(context.Background(), req, false) {
		if err != nil {
			t.Fatalf("GenerateContent: %v", err)
		}
		res = r
	}
	if res == nil {
		t.Fatal("no response")
	}
	// Response: one function call with id/name/args, served model logged.
	fc := res.FunctionCalls()
	var calls []*genai.FunctionCall
	for c := range fc {
		calls = append(calls, c)
	}
	if len(calls) != 1 || calls[0].Name != "replay" || calls[0].ID != "call_1" {
		t.Fatalf("function calls = %+v", calls)
	}
	if calls[0].Args["schedule"] != "seed-001.json" {
		t.Fatalf("args = %+v", calls[0].Args)
	}
	if res.ModelVersion != "fake-model-heal" {
		t.Fatalf("model version = %q", res.ModelVersion)
	}
	if res.UsageMetadata == nil || res.UsageMetadata.PromptTokenCount != 11 {
		t.Fatalf("usage = %+v", res.UsageMetadata)
	}
	if res.CustomMetadata["costUsd"] == nil {
		t.Fatalf("missing cost metadata: %+v", res.CustomMetadata)
	}

	// Request conversion: system + user messages, tool definition, max_tokens.
	msgs, _ := gotReq["messages"].([]any)
	if len(msgs) != 2 {
		t.Fatalf("messages = %+v", msgs)
	}
	m0, _ := msgs[0].(map[string]any)
	m1, _ := msgs[1].(map[string]any)
	if m0["role"] != "system" || m0["content"] != "you are heal" {
		t.Fatalf("system message = %+v", m0)
	}
	if m1["role"] != "user" || m1["content"] != "fix the store" {
		t.Fatalf("user message = %+v", m1)
	}
	tools, _ := gotReq["tools"].([]any)
	if len(tools) != 1 {
		t.Fatalf("tools = %+v", tools)
	}
	t0, _ := tools[0].(map[string]any)
	fn, _ := t0["function"].(map[string]any)
	if fn["name"] != "replay" {
		t.Fatalf("tool function = %+v", fn)
	}
	if gotReq["model"] != "auto" {
		t.Fatalf("model = %v", gotReq["model"])
	}
}

func TestChatRetriesTransientHTTPErrors(t *testing.T) {
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if calls < 3 {
			http.Error(w, "upstream unavailable", http.StatusServiceUnavailable)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(fakeContentResponse("m", "hello"))
	}))
	defer srv.Close()

	client := &nexusClient{baseURL: srv.URL, apiKey: "k", http: srv.Client(), retryBase: time.Millisecond, maxAttempts: 3}
	res, err := client.Chat(context.Background(), []chatMessage{{Role: "user", Content: "hi"}}, nil, 100, -1)
	if err != nil {
		t.Fatalf("Chat: %v", err)
	}
	if res.Content != "hello" || res.Attempts != 3 {
		t.Fatalf("res = %+v", res)
	}
}

func TestChatDoesNotRetry4xx(t *testing.T) {
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		http.Error(w, "bad request", http.StatusBadRequest)
	}))
	defer srv.Close()

	client := &nexusClient{baseURL: srv.URL, apiKey: "k", http: srv.Client(), retryBase: time.Millisecond, maxAttempts: 3}
	if _, err := client.Chat(context.Background(), []chatMessage{{Role: "user", Content: "hi"}}, nil, 100, -1); err == nil {
		t.Fatal("expected error")
	}
	if calls != 1 {
		t.Fatalf("calls = %d, want 1 (4xx must not retry)", calls)
	}
}
