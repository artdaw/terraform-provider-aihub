package backend

import (
	"context"
	"fmt"
	"net/http"
	"strings"
)

// Ollama is a client for the native Ollama API (/api/*).
type Ollama struct {
	BaseURL string
	// HTTP must have no overall timeout: pulls can take many minutes.
	// Cancellation comes from the context.
	HTTP *http.Client
}

// OllamaModel is one entry of GET /api/tags.
type OllamaModel struct {
	Name   string `json:"name"`
	Digest string `json:"digest"`
	Size   int64  `json:"size"`
}

// OllamaCreate is the body of POST /api/create.
type OllamaCreate struct {
	Model      string         `json:"model"`
	From       string         `json:"from"`
	System     string         `json:"system,omitempty"`
	Template   string         `json:"template,omitempty"`
	Parameters map[string]any `json:"parameters,omitempty"`
}

// NormalizeModelName adds the implicit ":latest" tag.
func NormalizeModelName(name string) string {
	return withLatestTag(name)
}

// withLatestTag adds ":latest" when the last path segment has no tag or
// digest. A ":" before the last "/" is a registry port, not a tag.
func withLatestTag(ref string) string {
	if strings.Contains(ref[strings.LastIndex(ref, "/")+1:], ":") {
		return ref
	}
	return ref + ":latest"
}

// Pull downloads a model.
func (c *Ollama) Pull(ctx context.Context, name string) error {
	return c.stream(ctx, "/api/pull", map[string]any{"model": name, "stream": true})
}

// Create builds a model from a base model.
func (c *Ollama) Create(ctx context.Context, req OllamaCreate) error {
	body := map[string]any{"model": req.Model, "from": req.From, "stream": true}
	if req.System != "" {
		body["system"] = req.System
	}
	if req.Template != "" {
		body["template"] = req.Template
	}
	if len(req.Parameters) > 0 {
		body["parameters"] = req.Parameters
	}
	return c.stream(ctx, "/api/create", body)
}

func (c *Ollama) stream(ctx context.Context, path string, body any) error {
	last, err := doStream(ctx, c.HTTP, http.MethodPost, c.BaseURL+path, body)
	if err != nil {
		return err
	}
	if last != "success" {
		return fmt.Errorf("POST %s%s: stream ended with status %q, want \"success\"", c.BaseURL, path, last)
	}
	return nil
}

// Get returns the local model with this name, or nil if it does not exist.
func (c *Ollama) Get(ctx context.Context, name string) (*OllamaModel, error) {
	var payload struct {
		Models []OllamaModel `json:"models"`
	}
	if err := doJSON(ctx, c.HTTP, http.MethodGet, c.BaseURL+"/api/tags", nil, nil, &payload); err != nil {
		return nil, err
	}
	want := NormalizeModelName(name)
	for i := range payload.Models {
		if NormalizeModelName(payload.Models[i].Name) == want {
			return &payload.Models[i], nil
		}
	}
	return nil, nil
}

// Delete removes a model. A missing model is not an error.
func (c *Ollama) Delete(ctx context.Context, name string) error {
	err := doJSON(ctx, c.HTTP, http.MethodDelete, c.BaseURL+"/api/delete", nil, map[string]string{"model": name}, nil)
	if IsNotFound(err) {
		return nil
	}
	return err
}
