package provider

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"regexp"
	"sync"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"

	"github.com/artdaw/terraform-provider-aihub/internal/backend"
)

// fakeOllama is an in-memory Ollama native API.
type fakeOllama struct {
	mu         sync.Mutex
	models     map[string]bool // normalized name
	lastCreate map[string]any
	srv        *httptest.Server
}

func newFakeOllama(t *testing.T) *fakeOllama {
	t.Helper()
	f := &fakeOllama{models: map[string]bool{}}
	f.srv = httptest.NewServer(http.HandlerFunc(f.serve))
	t.Cleanup(f.srv.Close)
	return f
}

func (f *fakeOllama) has(name string) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.models[backend.NormalizeModelName(name)]
}

func (f *fakeOllama) remove(name string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	delete(f.models, backend.NormalizeModelName(name))
}

func (f *fakeOllama) serve(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var body map[string]any
	_ = json.NewDecoder(r.Body).Decode(&body)
	name, _ := body["model"].(string)

	switch r.Method + " " + r.URL.Path {
	case "POST /api/pull":
		if name == "missing-model" {
			fmt.Fprintln(w, `{"status":"pulling manifest"}`)
			fmt.Fprintln(w, `{"error":"pull model manifest: file does not exist"}`)
			return
		}
		fmt.Fprintln(w, `{"status":"pulling manifest"}`)
		f.models[backend.NormalizeModelName(name)] = true
		fmt.Fprintln(w, `{"status":"success"}`)
	case "POST /api/create":
		from, _ := body["from"].(string)
		if !f.models[backend.NormalizeModelName(from)] {
			fmt.Fprintf(w, `{"error":"model %q not found"}`+"\n", from)
			return
		}
		f.lastCreate = body
		f.models[backend.NormalizeModelName(name)] = true
		fmt.Fprintln(w, `{"status":"success"}`)
	case "GET /api/tags":
		var list []map[string]any
		for m := range f.models {
			list = append(list, map[string]any{"name": m, "digest": "sha256:" + m, "size": 100})
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"models": list})
	case "DELETE /api/delete":
		if !f.models[backend.NormalizeModelName(name)] {
			http.Error(w, `{"error":"model not found"}`, http.StatusNotFound)
			return
		}
		delete(f.models, backend.NormalizeModelName(name))
	default:
		http.NotFound(w, r)
	}
}

func ollamaConfig(url, body string) string {
	return fmt.Sprintf(`
provider "aihub" {
  base_url   = "http://unused.invalid/v1"
  ollama_url = %q
}
%s`, url, body)
}

const ollamaModels = `
resource "aihub_ollama_model" "base" {
  name = "llama3.2"
}

resource "aihub_ollama_model" "custom" {
  name       = "reviewer"
  from       = aihub_ollama_model.base.name
  system     = "You review Terraform code."
  parameters = jsonencode({ temperature = 0.2, stop = ["END"] })
}
`

func TestAccOllamaModel_pullCreateImportDrift(t *testing.T) {
	f := newFakeOllama(t)
	cfg := ollamaConfig(f.srv.URL, ollamaModels)
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy: func(*terraform.State) error {
			if f.has("llama3.2") || f.has("reviewer") {
				return fmt.Errorf("models still exist after destroy")
			}
			return nil
		},
		Steps: []resource.TestStep{
			{
				Config: cfg,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("aihub_ollama_model.base", "id", "llama3.2"),
					resource.TestCheckResourceAttr("aihub_ollama_model.base", "digest", "sha256:llama3.2:latest"),
					resource.TestCheckResourceAttr("aihub_ollama_model.base", "size", "100"),
					resource.TestCheckResourceAttr("aihub_ollama_model.custom", "digest", "sha256:reviewer:latest"),
					func(*terraform.State) error {
						f.mu.Lock()
						defer f.mu.Unlock()
						params, _ := f.lastCreate["parameters"].(map[string]any)
						if f.lastCreate["system"] != "You review Terraform code." || params["temperature"] != 0.2 {
							return fmt.Errorf("unexpected create request: %v", f.lastCreate)
						}
						return nil
					},
				),
			},
			{
				ResourceName:      "aihub_ollama_model.base",
				ImportState:       true,
				ImportStateId:     "llama3.2",
				ImportStateVerify: true,
			},
			{
				// A model removed outside Terraform is re-created.
				PreConfig: func() { f.remove("reviewer") },
				Config:    cfg,
				Check: func(*terraform.State) error {
					if !f.has("reviewer") {
						return fmt.Errorf("reviewer was not re-created")
					}
					return nil
				},
			},
		},
	})
}

func TestAccOllamaModel_streamError(t *testing.T) {
	f := newFakeOllama(t)
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{{
			Config:      ollamaConfig(f.srv.URL, `resource "aihub_ollama_model" "x" { name = "missing-model" }`),
			ExpectError: regexp.MustCompile(`file does not\s+exist`),
		}},
	})
}

func TestAccOllamaModel_systemRequiresFrom(t *testing.T) {
	f := newFakeOllama(t)
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{{
			Config: ollamaConfig(f.srv.URL, `
resource "aihub_ollama_model" "x" {
  name   = "x"
  system = "no base model"
}`),
			PlanOnly:    true,
			ExpectError: regexp.MustCompile(`Requires from`),
		}},
	})
}
