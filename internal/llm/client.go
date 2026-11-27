package llm

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const maxResponseBytes = 1 << 20

type Config struct {
	BaseURL string
	Model   string
	Key     string
}

type UpstreamError struct {
	StatusCode int
	Body       string
}

func (e *UpstreamError) Error() string {
	return fmt.Sprintf("LLM upstream returned HTTP %d", e.StatusCode)
}

func FromHeaders(headers http.Header) (Config, error) {
	baseURL := strings.TrimSpace(headers.Get("X-LLM-Base-URL"))
	model := strings.TrimSpace(headers.Get("X-LLM-Model"))
	key := strings.TrimSpace(headers.Get("X-LLM-Key"))
	if baseURL == "" && model == "" && key == "" {
		return Config{}, nil
	}
	if baseURL == "" || model == "" || key == "" {
		return Config{}, errors.New("X-LLM-Base-URL, X-LLM-Model, and X-LLM-Key are required together")
	}
	parsed, err := url.Parse(baseURL)
	if err != nil || parsed.User != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		return Config{}, errors.New("X-LLM-Base-URL must be an HTTP(S) URL with a host")
	}
	if len(model) > 256 || len(key) > 4096 {
		return Config{}, errors.New("LLM model or key is too long")
	}
	return Config{BaseURL: strings.TrimRight(baseURL, "/"), Model: model, Key: key}, nil
}

type Client struct {
	httpClient *http.Client
}

func NewClient(httpClient *http.Client) *Client {
	if httpClient == nil {
		httpClient = &http.Client{Timeout: 10 * time.Second}
	} else if httpClient.Timeout == 0 {
		copy := *httpClient
		copy.Timeout = 10 * time.Second
		httpClient = &copy
	}
	return &Client{httpClient: httpClient}
}

func (c *Client) Complete(ctx context.Context, config Config, prompt string) (string, error) {
	payload := struct {
		Model    string `json:"model"`
		Messages []struct {
			Role    string `json:"role"`
			Content string `json:"content"`
		} `json:"messages"`
		Temperature float64 `json:"temperature"`
	}{Model: config.Model, Temperature: 0}
	payload.Messages = []struct {
		Role    string `json:"role"`
		Content string `json:"content"`
	}{{Role: "user", Content: prompt}}
	body, err := json.Marshal(payload)
	if err != nil {
		return "", fmt.Errorf("encode LLM request: %w", err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, config.BaseURL+"/chat/completions", bytes.NewReader(body))
	if err != nil {
		return "", fmt.Errorf("create LLM request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+config.Key)
	response, err := c.httpClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("call LLM provider: %w", err)
	}
	defer response.Body.Close()
	limited := io.LimitReader(response.Body, maxResponseBytes+1)
	responseBody, err := io.ReadAll(limited)
	if err != nil {
		return "", fmt.Errorf("read LLM response: %w", err)
	}
	if len(responseBody) > maxResponseBytes {
		return "", errors.New("LLM response exceeds 1 MiB")
	}
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return "", &UpstreamError{StatusCode: response.StatusCode, Body: string(responseBody)}
	}
	var result struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
	}
	if err := json.Unmarshal(responseBody, &result); err != nil || len(result.Choices) == 0 {
		return "", errors.New("invalid LLM response")
	}
	return result.Choices[0].Message.Content, nil
}
