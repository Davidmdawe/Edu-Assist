package ai

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"
)

// Claude calls the Anthropic Messages API directly to keep deps minimal.
type Claude struct {
	APIKey string
	Model  string
}

func (c *Claude) Name() string { return "claude" }

type claudeMsg struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type claudeReq struct {
	Model     string      `json:"model"`
	System    string      `json:"system,omitempty"`
	Messages  []claudeMsg `json:"messages"`
	MaxTokens int         `json:"max_tokens"`
}

type claudeResp struct {
	Content []struct {
		Type string `json:"type"`
		Text string `json:"text"`
	} `json:"content"`
	Error *struct {
		Type    string `json:"type"`
		Message string `json:"message"`
	} `json:"error,omitempty"`
}

func (c *Claude) Reply(ctx context.Context, systemPrompt string, history []ChatTurn, userMessage string) (string, error) {
	msgs := make([]claudeMsg, 0, len(history)+1)
	for _, h := range history {
		msgs = append(msgs, claudeMsg{Role: h.Role, Content: h.Content})
	}
	msgs = append(msgs, claudeMsg{Role: "user", Content: userMessage})

	body, _ := json.Marshal(claudeReq{
		Model:     c.Model,
		System:    systemPrompt,
		Messages:  msgs,
		MaxTokens: 1024,
	})

	req, err := http.NewRequestWithContext(ctx, "POST", "https://api.anthropic.com/v1/messages", bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("x-api-key", c.APIKey)
	req.Header.Set("anthropic-version", "2023-06-01")

	client := &http.Client{Timeout: 60 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)

	if resp.StatusCode >= 400 {
		return "", fmt.Errorf("claude API %d: %s", resp.StatusCode, string(raw))
	}
	var out claudeResp
	if err := json.Unmarshal(raw, &out); err != nil {
		return "", err
	}
	if out.Error != nil {
		return "", errors.New(out.Error.Message)
	}
	var sb bytes.Buffer
	for _, blk := range out.Content {
		if blk.Type == "text" {
			sb.WriteString(blk.Text)
		}
	}
	return sb.String(), nil
}
