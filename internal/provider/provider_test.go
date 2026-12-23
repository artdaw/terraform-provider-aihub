package provider

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"regexp"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/providerserver"
	"github.com/hashicorp/terraform-plugin-go/tfprotov6"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

var testAccProtoV6ProviderFactories = map[string]func() (tfprotov6.ProviderServer, error){
	"aihub": providerserver.NewProtocol6WithError(New("test")()),
}

func TestResolveEndpoint(t *testing.T) {
	t.Setenv("AIHUB_BASE_URL", "")
	t.Setenv("OPENAI_API_KEY", "")

	u, k, err := resolveEndpoint("", "")
	if err != nil || u != defaultBaseURL || k != "" {
		t.Fatalf("defaults: got %q %q %v", u, k, err)
	}

	t.Setenv("AIHUB_BASE_URL", "http://localhost:11434/v1/")
	t.Setenv("OPENAI_API_KEY", "env-key")
	u, k, err = resolveEndpoint("", "")
	if err != nil || u != "http://localhost:11434/v1" || k != "env-key" {
		t.Fatalf("env fallback: got %q %q %v", u, k, err)
	}

	u, k, err = resolveEndpoint("https://example.test/v1", "cfg-key")
	if err != nil || u != "https://example.test/v1" || k != "cfg-key" {
		t.Fatalf("config wins: got %q %q %v", u, k, err)
	}

	for _, bad := range []string{"localhost:11434", "ftp://x/v1", "/v1", "http://"} {
		if _, _, err := resolveEndpoint(bad, ""); err == nil {
			t.Errorf("expected error for %q", bad)
		}
	}
}

// mockServer serves GET /v1/models and requires the given bearer key.
func mockServer(t *testing.T, key string) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/models" {
			http.NotFound(w, r)
			return
		}
		if r.Header.Get("Authorization") != "Bearer "+key {
			w.WriteHeader(http.StatusUnauthorized)
			fmt.Fprint(w, `{"error":{"message":"invalid api key"}}`)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		// Unsorted on purpose; llama.cpp-style entry without owned_by/created.
		fmt.Fprint(w, `{"object":"list","data":[
			{"id":"zeta","object":"model","created":1700000000,"owned_by":"org"},
			{"id":"alpha","object":"model"}
		]}`)
	}))
	t.Cleanup(srv.Close)
	return srv
}

func testAccConfig(baseURL, key string) string {
	return fmt.Sprintf(`
provider "aihub" {
  base_url = %q
  api_key  = %q
}

data "aihub_models" "test" {}
`, baseURL, key)
}

func TestAccModelsDataSource(t *testing.T) {
	srv := mockServer(t, "test-key")
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{{
			Config: testAccConfig(srv.URL+"/v1", "test-key"),
			Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckResourceAttr("data.aihub_models.test", "id", srv.URL+"/v1"),
				resource.TestCheckResourceAttr("data.aihub_models.test", "models.#", "2"),
				resource.TestCheckResourceAttr("data.aihub_models.test", "models.0.id", "alpha"),
				resource.TestCheckResourceAttr("data.aihub_models.test", "models.0.owned_by", ""),
				resource.TestCheckResourceAttr("data.aihub_models.test", "models.1.id", "zeta"),
				resource.TestCheckResourceAttr("data.aihub_models.test", "models.1.owned_by", "org"),
				resource.TestCheckResourceAttr("data.aihub_models.test", "models.1.created", "1700000000"),
			),
		}},
	})
}

func TestAccModelsDataSource_badKey(t *testing.T) {
	srv := mockServer(t, "test-key")
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{{
			Config:      testAccConfig(srv.URL+"/v1", "wrong-key"),
			ExpectError: regexp.MustCompile(`HTTP 401`),
		}},
	})
}

// OpenRouter reports prices as strings; a model without prices gets a null pricing.
func TestAccModelsDataSource_pricing(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprint(w, `{"data":[
			{"id":"free","owned_by":"org"},
			{"id":"paid","pricing":{"prompt":"0.00000200","completion":"0.000010","request":"0"}}
		]}`)
	}))
	t.Cleanup(srv.Close)
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{{
			Config: testAccConfig(srv.URL+"/v1", "") + `
locals {
  prices = { for m in data.aihub_models.test.models : m.id => m.pricing }
}

output "free_is_null" {
  value = local.prices["free"] == null
}

output "max_call_usd" {
  value = 3000 * tonumber(local.prices["paid"].completion)
}
`,
			Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckNoResourceAttr("data.aihub_models.test", "models.0.pricing.prompt"),
				resource.TestCheckResourceAttr("data.aihub_models.test", "models.1.pricing.prompt", "0.00000200"),
				resource.TestCheckResourceAttr("data.aihub_models.test", "models.1.pricing.completion", "0.000010"),
				resource.TestCheckOutput("free_is_null", "true"),
				resource.TestCheckOutput("max_call_usd", "0.03"),
			),
		}},
	})
}
