package infra

import (
	"context"
	"encoding/json"
	"fmt"
	"iter"
	"strings"

	"google.golang.org/adk/v2/model"
	"google.golang.org/genai"
)

// nexusModel adapts our Fireworks Nexus OpenAI-compatible client to the
// ADK model.LLM interface. It keeps exact telemetry (served model,
// tokens, cost, latency, retries) in LLMResponse.CustomMetadata and lets
// the ADK agent loop drive tool calling.
type nexusModel struct {
	name   string // "auto"
	client *nexusClient
}

func newNexusModel(name string, client *nexusClient) *nexusModel {
	return &nexusModel{name: name, client: client}
}

func (m *nexusModel) Name() string { return m.name }

func (m *nexusModel) Capabilities() model.Capabilities {
	return model.Capabilities{AcceptsOutputSchemaAndTools: false}
}

// GenerateContent converts the ADK request to OpenAI chat completions,
// calls Nexus, and converts the response back. Streaming is not used; a
// single complete response is yielded.
func (m *nexusModel) GenerateContent(ctx context.Context, req *model.LLMRequest, stream bool) iter.Seq2[*model.LLMResponse, error] {
	return func(yield func(*model.LLMResponse, error) bool) {
		msgs, tools, maxTokens, temperature := toOpenAIChat(req)
		res, err := m.client.Chat(ctx, msgs, tools, maxTokens, temperature)
		if err != nil {
			yield(nil, err)
			return
		}
		yield(toADKResponse(res), nil)
	}
}

// toOpenAIChat converts an ADK LLMRequest into OpenAI chat messages,
// tool definitions, max tokens and temperature.
func toOpenAIChat(req *model.LLMRequest) ([]chatMessage, []toolDef, int, float64) {
	var out []chatMessage
	cfg := req.Config

	if cfg != nil && cfg.SystemInstruction != nil {
		var sys []string
		for _, p := range cfg.SystemInstruction.Parts {
			if p != nil && p.Text != "" {
				sys = append(sys, p.Text)
			}
		}
		if len(sys) > 0 {
			out = append(out, chatMessage{Role: "system", Content: strings.Join(sys, "\n")})
		}
	}

	for _, c := range req.Contents {
		if c == nil {
			continue
		}
		var texts []string
		var calls []*genai.FunctionCall
		var responses []*genai.FunctionResponse
		for _, p := range c.Parts {
			if p == nil {
				continue
			}
			if p.Text != "" {
				texts = append(texts, p.Text)
			}
			if p.FunctionCall != nil {
				calls = append(calls, p.FunctionCall)
			}
			if p.FunctionResponse != nil {
				responses = append(responses, p.FunctionResponse)
			}
		}

		if len(responses) > 0 {
			for _, fr := range responses {
				payload := fr.Response
				if payload == nil {
					payload = map[string]any{}
				}
				raw, _ := json.Marshal(payload)
				out = append(out, chatMessage{
					Role: "tool", ToolCallID: fr.ID, Name: fr.Name, Content: string(raw),
				})
			}
			continue
		}

		if len(calls) > 0 {
			msg := chatMessage{Role: "assistant", Content: strings.Join(texts, "\n")}
			for i, fc := range calls {
				args := fc.Args
				if args == nil {
					args = map[string]any{}
				}
				raw, _ := json.Marshal(args)
				id := fc.ID
				if id == "" {
					id = fmt.Sprintf("call_%d", i+1)
				}
				msg.ToolCalls = append(msg.ToolCalls, toolCall{
					ID: id, Type: "function",
					Function: toolCallFunction{Name: fc.Name, Arguments: string(raw)},
				})
			}
			out = append(out, msg)
			continue
		}

		if len(texts) > 0 {
			role := "user"
			if c.Role == "model" {
				role = "assistant"
			}
			out = append(out, chatMessage{Role: role, Content: strings.Join(texts, "\n")})
		}
	}

	var tools []toolDef
	if cfg != nil {
		for _, t := range cfg.Tools {
			if t == nil {
				continue
			}
			for _, fd := range t.FunctionDeclarations {
				if fd == nil {
					continue
				}
				params := map[string]any{"type": "object", "properties": map[string]any{}}
				if fd.ParametersJsonSchema != nil {
					switch v := fd.ParametersJsonSchema.(type) {
					case map[string]any:
						params = v
					default:
						if raw, err := json.Marshal(v); err == nil {
							var mm map[string]any
							if json.Unmarshal(raw, &mm) == nil {
								params = mm
							}
						}
					}
				}
				tools = append(tools, toolDef{
					Type: "function",
					Function: toolFunctionDef{
						Name: fd.Name, Description: fd.Description, Parameters: params,
					},
				})
			}
		}
	}

	maxTokens := 0
	temp := -1.0
	if cfg != nil {
		if cfg.MaxOutputTokens > 0 {
			maxTokens = int(cfg.MaxOutputTokens)
		}
		if cfg.Temperature != nil {
			temp = float64(*cfg.Temperature)
		}
	}
	return out, tools, maxTokens, temp
}

// toADKResponse converts a Nexus chat result into an ADK LLMResponse.
func toADKResponse(res chatResult) *model.LLMResponse {
	content := &genai.Content{Role: "model"}
	if res.Content != "" {
		content.Parts = append(content.Parts, &genai.Part{Text: res.Content})
	}
	for i, tc := range res.ToolCalls {
		args := map[string]any{}
		if tc.Function.Arguments != "" {
			if err := json.Unmarshal([]byte(tc.Function.Arguments), &args); err != nil {
				args = map[string]any{"_raw": tc.Function.Arguments}
			}
		}
		id := tc.ID
		if id == "" {
			id = fmt.Sprintf("call_%d", i+1)
		}
		content.Parts = append(content.Parts, &genai.Part{
			FunctionCall: &genai.FunctionCall{ID: id, Name: tc.Function.Name, Args: args},
		})
	}

	finish := genai.FinishReasonStop
	if res.FinishReason == "length" {
		finish = genai.FinishReasonMaxTokens
	}
	return &model.LLMResponse{
		Content: &genai.Content{Role: "model", Parts: content.Parts},
		UsageMetadata: &genai.GenerateContentResponseUsageMetadata{
			PromptTokenCount:     int32(res.PromptTokens),
			CandidatesTokenCount: int32(res.CompletionTokens),
			TotalTokenCount:      int32(res.PromptTokens + res.CompletionTokens),
		},
		ModelVersion: res.Model,
		FinishReason: finish,
		TurnComplete: true,
		CustomMetadata: map[string]any{
			"costUsd":      res.CostUSD,
			"latencyMs":    res.LatencyMs,
			"lengthRetry":  res.LengthRetried,
			"attempts":     res.Attempts,
			"finishReason": res.FinishReason,
		},
	}
}
