package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os/exec"
	"strings"
	"time"
)

// Provider layer for AI summaries. One provider and one model per user. No
// hidden switch to another provider on failure.

type aiUsage struct {
	PromptTokens     int
	CompletionTokens int
}

const aiMaxResponseBytes = 2 * 1024 * 1024

func aiTrim(s string) string {
	s = strings.TrimSpace(s)
	if len(s) > 300 {
		return s[:300]
	}
	return s
}

func aiHTTPPost(ctx context.Context, url string, headers map[string]string, body any) ([]byte, int, error) {
	data, err := json.Marshal(body)
	if err != nil {
		return nil, 0, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(data))
	if err != nil {
		return nil, 0, err
	}
	req.Header.Set("Content-Type", "application/json")
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	client := &http.Client{Timeout: 60 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return nil, 0, fmt.Errorf("provider request failed: %v", err)
	}
	defer resp.Body.Close()
	out, err := io.ReadAll(io.LimitReader(resp.Body, aiMaxResponseBytes))
	if err != nil {
		return nil, resp.StatusCode, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return out, resp.StatusCode, fmt.Errorf("provider returned HTTP %d: %s", resp.StatusCode, aiTrim(scrubAISecrets(string(out))))
	}
	return out, resp.StatusCode, nil
}

// aiComplete sends one prompt to the configured provider and returns its text
// answer. This is the only function that talks to a provider.
func (a *app) aiComplete(ctx context.Context, cfg aiConfig, job, system, user string) (string, aiUsage, error) {
	prompt := system + "\n\n" + user
	switch cfg.Provider {
	case "command":
		if strings.TrimSpace(cfg.Command) == "" {
			return "", aiUsage{}, errText("provider command is empty")
		}
		return a.aiCompleteExec(ctx, cfg.Command, cfg.Args, prompt)
	case "claude-code":
		args := []string{"-p"}
		if cfg.Model != "" {
			args = append(args, "--model", cfg.Model)
		}
		return a.aiCompleteExec(ctx, "claude", args, prompt)
	case "codex":
		args := []string{"exec", "--skip-git-repo-check"}
		if cfg.Model != "" {
			args = append(args, "-m", cfg.Model)
		}
		args = append(args, "-")
		return a.aiCompleteExec(ctx, "codex", args, prompt)
	case "anthropic":
		return a.aiCompleteAnthropic(ctx, cfg, system, user)
	case "openai":
		return a.aiCompleteOpenAI(ctx, cfg, system, user)
	case "google":
		return a.aiCompleteGoogle(ctx, cfg, system, user)
	}
	return "", aiUsage{}, errText("unknown provider: " + cfg.Provider)
}

func (a *app) aiCompleteExec(ctx context.Context, program string, args []string, prompt string) (string, aiUsage, error) {
	path := program
	if a.lookPath != nil {
		if p, err := a.lookPath(program); err == nil && p != "" {
			path = p
		}
	}
	cmd := exec.CommandContext(ctx, path, args...)
	cmd.Stdin = strings.NewReader(prompt)
	var out, errOut bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &errOut
	if err := cmd.Run(); err != nil {
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			return "", aiUsage{}, errText("provider timed out after 60 seconds")
		}
		msg := strings.TrimSpace(errOut.String())
		if msg == "" {
			msg = err.Error()
		}
		return "", aiUsage{}, errText("provider failed: " + aiTrim(scrubAISecrets(msg)))
	}
	text := strings.TrimSpace(out.String())
	if text == "" {
		return "", aiUsage{}, errText("provider returned an empty answer")
	}
	return text, aiUsage{}, nil
}

func (a *app) aiCompleteAnthropic(ctx context.Context, cfg aiConfig, system, user string) (string, aiUsage, error) {
	key := a.getenv(aiKeyEnv("anthropic"))
	if key == "" {
		return "", aiUsage{}, errText("ANTHROPIC_API_KEY is missing")
	}
	base := a.getenv("ANTHROPIC_BASE_URL")
	if strings.TrimSpace(base) == "" {
		base = "https://api.anthropic.com"
	}
	body := map[string]any{
		"model":      cfg.Model,
		"max_tokens": 2000,
		"system":     system,
		"messages":   []map[string]any{{"role": "user", "content": user}},
	}
	data, _, err := aiHTTPPost(ctx, strings.TrimRight(base, "/")+"/v1/messages", map[string]string{
		"x-api-key": key, "anthropic-version": "2023-06-01",
	}, body)
	if err != nil {
		return "", aiUsage{}, err
	}
	var parsed struct {
		Content []struct {
			Type string `json:"type"`
			Text string `json:"text"`
		} `json:"content"`
		Usage struct {
			InputTokens  int `json:"input_tokens"`
			OutputTokens int `json:"output_tokens"`
		} `json:"usage"`
	}
	if err := json.Unmarshal(data, &parsed); err != nil {
		return "", aiUsage{}, errText("provider returned invalid JSON")
	}
	var b strings.Builder
	for _, c := range parsed.Content {
		if c.Type == "text" {
			b.WriteString(c.Text)
		}
	}
	out := strings.TrimSpace(b.String())
	if out == "" {
		return "", aiUsage{}, errText("provider returned an empty answer")
	}
	return out, aiUsage{PromptTokens: parsed.Usage.InputTokens, CompletionTokens: parsed.Usage.OutputTokens}, nil
}

func (a *app) aiCompleteOpenAI(ctx context.Context, cfg aiConfig, system, user string) (string, aiUsage, error) {
	key := a.getenv(aiKeyEnv("openai"))
	if key == "" {
		return "", aiUsage{}, errText("OPENAI_API_KEY is missing")
	}
	base := a.getenv("OPENAI_BASE_URL")
	if strings.TrimSpace(base) == "" {
		base = "https://api.openai.com"
	}
	body := map[string]any{
		"model":           cfg.Model,
		"max_tokens":      2000,
		"response_format": map[string]any{"type": "json_object"},
		"messages":        []map[string]any{{"role": "system", "content": system}, {"role": "user", "content": user}},
	}
	data, _, err := aiHTTPPost(ctx, strings.TrimRight(base, "/")+"/v1/chat/completions", map[string]string{
		"Authorization": "Bearer " + key,
	}, body)
	if err != nil {
		return "", aiUsage{}, err
	}
	var parsed struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
		Usage struct {
			PromptTokens     int `json:"prompt_tokens"`
			CompletionTokens int `json:"completion_tokens"`
		} `json:"usage"`
	}
	if err := json.Unmarshal(data, &parsed); err != nil {
		return "", aiUsage{}, errText("provider returned invalid JSON")
	}
	if len(parsed.Choices) == 0 || strings.TrimSpace(parsed.Choices[0].Message.Content) == "" {
		return "", aiUsage{}, errText("provider returned an empty answer")
	}
	return parsed.Choices[0].Message.Content, aiUsage{PromptTokens: parsed.Usage.PromptTokens, CompletionTokens: parsed.Usage.CompletionTokens}, nil
}

func (a *app) aiCompleteGoogle(ctx context.Context, cfg aiConfig, system, user string) (string, aiUsage, error) {
	key := a.getenv(aiKeyEnv("google"))
	if key == "" {
		return "", aiUsage{}, errText("GEMINI_API_KEY is missing")
	}
	base := a.getenv("GEMINI_BASE_URL")
	if strings.TrimSpace(base) == "" {
		base = "https://generativelanguage.googleapis.com"
	}
	body := map[string]any{
		"system_instruction": map[string]any{"parts": []map[string]any{{"text": system}}},
		"contents":           []map[string]any{{"role": "user", "parts": []map[string]any{{"text": user}}}},
		"generationConfig":   map[string]any{"maxOutputTokens": 2000, "responseMimeType": "application/json"},
	}
	url := fmt.Sprintf("%s/v1beta/models/%s:generateContent?key=%s", strings.TrimRight(base, "/"), cfg.Model, key)
	data, _, err := aiHTTPPost(ctx, url, nil, body)
	if err != nil {
		return "", aiUsage{}, err
	}
	var parsed struct {
		Candidates []struct {
			Content struct {
				Parts []struct {
					Text string `json:"text"`
				} `json:"parts"`
			} `json:"content"`
		} `json:"candidates"`
		Usage struct {
			PromptTokens     int `json:"promptTokenCount"`
			CandidatesTokens int `json:"candidatesTokenCount"`
		} `json:"usageMetadata"`
	}
	if err := json.Unmarshal(data, &parsed); err != nil {
		return "", aiUsage{}, errText("provider returned invalid JSON")
	}
	var b strings.Builder
	for _, c := range parsed.Candidates {
		for _, p := range c.Content.Parts {
			b.WriteString(p.Text)
		}
	}
	out := strings.TrimSpace(b.String())
	if out == "" {
		return "", aiUsage{}, errText("provider returned an empty answer")
	}
	return out, aiUsage{PromptTokens: parsed.Usage.PromptTokens, CompletionTokens: parsed.Usage.CandidatesTokens}, nil
}

// aiFixedTestPrompt is the only message sent by icm ai test.
const aiFixedTestPrompt = "This is a connection test. Reply with the single word OK and nothing else."
