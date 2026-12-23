package backend

import (
	"bytes"
	"context"
	"encoding/json"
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
	// Pricing is nil when the endpoint reports no per-token prices.
	Pricing *Pricing `json:"pricing"`
}

// Pricing holds USD prices per token, with the digits the endpoint sent.
// A nil field was not reported.
type Pricing struct {
	Prompt     *string
	Completion *string
}

// UnmarshalJSON never fails: pricing is not part of the OpenAI API, so a
// shape this client does not know must not break the model list.
func (p *Pricing) UnmarshalJSON(b []byte) error {
	var raw struct {
		Prompt     json.RawMessage `json:"prompt"`
		Completion json.RawMessage `json:"completion"`
	}
	if json.Unmarshal(b, &raw) != nil {
		return nil
	}
	p.Prompt, p.Completion = price(raw.Prompt), price(raw.Completion)
	return nil
}

// price returns a JSON string's value or a JSON number's literal text.
// It does not go through a float, which could change the digits.
func price(raw json.RawMessage) *string {
	var s string
	if json.Unmarshal(raw, &s) == nil && s != "" {
		return &s
	}
	var n json.Number
	if !bytes.HasPrefix(raw, []byte(`"`)) && json.Unmarshal(raw, &n) == nil && n != "" {
		s = n.String()
		return &s
	}
	return nil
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
	// Together, for example, sends pricing with other keys and units.
	for i := range payload.Data {
		if p := payload.Data[i].Pricing; p != nil && p.Prompt == nil && p.Completion == nil {
			payload.Data[i].Pricing = nil
		}
	}
	// Endpoints do not guarantee order; sort so plans stay stable.
	sort.Slice(payload.Data, func(i, j int) bool { return payload.Data[i].ID < payload.Data[j].ID })
	return payload.Data, nil
}
