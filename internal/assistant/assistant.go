package assistant

import (
	"context"
	"errors"
	"strings"

	"google.golang.org/genai"
)

var ErrUnavailable = errors.New("assistant is not configured")

type Service interface {
	Ask(context.Context, string) (string, error)
	Model() string
}

type Gemini struct {
	client *genai.Client
	model  string
}

func NewGemini(ctx context.Context, apiKey, model string) (*Gemini, error) {
	if apiKey == "" {
		return nil, ErrUnavailable
	}
	client, err := genai.NewClient(ctx, &genai.ClientConfig{APIKey: apiKey, Backend: genai.BackendGeminiAPI})
	if err != nil {
		return nil, err
	}
	return &Gemini{client: client, model: model}, nil
}

func (g *Gemini) Model() string { return g.model }

func (g *Gemini) Ask(ctx context.Context, question string) (string, error) {
	result, err := g.client.Models.GenerateContent(ctx, g.model, genai.Text(question), &genai.GenerateContentConfig{
		SystemInstruction: genai.NewContentFromText("You are SkyVisor, a concise travel assistant. Never invent live flight status. Clearly distinguish general guidance from provider data.", genai.RoleUser),
		Temperature:       ptr(float32(0.3)),
	})
	if err != nil {
		return "", err
	}
	answer := strings.TrimSpace(result.Text())
	if answer == "" {
		return "", errors.New("assistant returned an empty response")
	}
	return answer, nil
}

func ptr[T any](value T) *T { return &value }
