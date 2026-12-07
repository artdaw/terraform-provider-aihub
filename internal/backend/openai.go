package backend

import (
	"context"
	"net/http"
	"sort"
)

// OpenAI is a client for an OpenAI-compatible API (base URL includes /v1).
type OpenAI struct {
	BaseURL string
	APIKey  string
	HTTP    *http.Client
}

// Model is one entry of GET /models.
type Model struct {
	ID      string `json:"id"`
	OwnedBy string `json:"owned_by"`
	Created int64  `json:"created"`
}

func (c *OpenAI) header() http.Header {
	hdr := http.Header{}
	if c.APIKey != "" {
		hdr.Set("Authorization", "Bearer "+c.APIKey)
	}
	return hdr
}

// ListModels returns the models of the endpoint, sorted by ID.
func (c *OpenAI) ListModels(ctx context.Context) ([]Model, error) {
	var payload struct {
		Data []Model `json:"data"`
	}
	if err := doJSON(ctx, c.HTTP, http.MethodGet, c.BaseURL+"/models", c.header(), nil, &payload); err != nil {
		return nil, err
	}
	// Endpoints do not guarantee order; sort so plans stay stable.
	sort.Slice(payload.Data, func(i, j int) bool { return payload.Data[i].ID < payload.Data[j].ID })
	return payload.Data, nil
}
