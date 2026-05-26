package ai

import (
	"context"
	"errors"
)

// ChatTurn is one round of a conversation. Role is "user" or "assistant".
type ChatTurn struct {
	Role    string
	Content string
}

// Provider answers a student's question given a system prompt and prior history.
type Provider interface {
	Name() string
	Reply(ctx context.Context, systemPrompt string, history []ChatTurn, userMessage string) (string, error)
}

// Build returns the right provider for a school.
func Build(providerName, model, apiKey, defaultClaude, defaultOpenAI string) (Provider, error) {
	if apiKey == "" {
		return nil, errors.New("ai: school has no API key configured")
	}
	switch providerName {
	case "claude", "":
		m := model
		if m == "" {
			m = defaultClaude
		}
		return &Claude{APIKey: apiKey, Model: m}, nil
	case "openai":
		m := model
		if m == "" {
			m = defaultOpenAI
		}
		return &OpenAI{APIKey: apiKey, Model: m}, nil
	default:
		return nil, errors.New("ai: unknown provider " + providerName)
	}
}
