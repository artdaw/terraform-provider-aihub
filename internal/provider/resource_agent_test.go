package provider

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"regexp"
	"sync/atomic"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"
)

// modelsServer serves GET /v1/models with a fixed list and counts calls.
func modelsServer(t *testing.T, calls *atomic.Int32) string {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		fmt.Fprint(w, `{"data":[{"id":"llama3.2:latest"},{"id":"gpt-4o"}]}`)
	}))
	t.Cleanup(srv.Close)
	return srv.URL + "/v1"
}

func agentConfig(baseURL, body string) string {
	return fmt.Sprintf(`
provider "aihub" {
  base_url = %q
}

resource "aihub_agent" "a" {
  name = "reviewer"
%s
}
`, baseURL, body)
}

const agentBody = `
  model         = "llama3.2"
  system_prompt = %q
  temperature   = 0.2
  max_tokens    = 256
  tools = [{
    name        = "lookup"
    description = "Look up a doc"
    parameters  = jsonencode({ type = "object", properties = { q = { type = "string" } } })
  }]
`

func TestAccAgent_createAndUpdateInPlace(t *testing.T) {
	var calls atomic.Int32
	url := modelsServer(t, &calls)
	wantSpec := `{"model":"llama3.2","messages":[{"role":"system","content":"Review <code> & answer."}],` +
		`"tools":[{"type":"function","function":{"name":"lookup","description":"Look up a doc",` +
		`"parameters":{"properties":{"q":{"type":"string"}},"type":"object"}}}],"temperature":0.2,"max_tokens":256}`

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: agentConfig(url, fmt.Sprintf(agentBody, "Review <code> & answer.")),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("aihub_agent.a", "id", "reviewer"),
					resource.TestCheckResourceAttr("aihub_agent.a", "base_url", url),
					resource.TestCheckResourceAttr("aihub_agent.a", "spec_json", wantSpec),
				),
			},
			{
				Config: agentConfig(url, fmt.Sprintf(agentBody, "Be brief.")),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("aihub_agent.a", plancheck.ResourceActionUpdate),
						// spec_json is known at plan time, so the plan shows the real diff.
						plancheck.ExpectKnownValue("aihub_agent.a", tfjsonpath.New("spec_json"),
							knownvalue.StringExact(`{"model":"llama3.2","messages":[{"role":"system","content":"Be brief."}],`+
								`"tools":[{"type":"function","function":{"name":"lookup","description":"Look up a doc",`+
								`"parameters":{"properties":{"q":{"type":"string"}},"type":"object"}}}],"temperature":0.2,"max_tokens":256}`)),
					},
				},
			},
		},
	})
}

func TestAccAgent_minimalSpec(t *testing.T) {
	var calls atomic.Int32
	url := modelsServer(t, &calls)
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{{
			Config: agentConfig(url, `  model = "gpt-4o"`),
			Check:  resource.TestCheckResourceAttr("aihub_agent.a", "spec_json", `{"model":"gpt-4o"}`),
		}},
	})
}

func TestAccAgent_missingModelFails(t *testing.T) {
	var calls atomic.Int32
	url := modelsServer(t, &calls)
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{{
			Config:      agentConfig(url, `  model = "nope"`),
			ExpectError: regexp.MustCompile(`does not serve\s+model\s+"nope"`),
		}},
	})
}

func TestAccAgent_validateModelFalseSkipsCheck(t *testing.T) {
	var calls atomic.Int32
	url := modelsServer(t, &calls)
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{{
			Config: agentConfig(url, `
  model          = "nope"
  validate_model = false`),
			Check: func(_ *terraform.State) error {
				if n := calls.Load(); n != 0 {
					return fmt.Errorf("GET /models was called %d times, want 0", n)
				}
				return nil
			},
		}},
	})
}

func TestAccAgent_invalidToolsFailAtPlan(t *testing.T) {
	var calls atomic.Int32
	url := modelsServer(t, &calls)
	step := func(tools, want string) resource.TestStep {
		return resource.TestStep{
			Config:      agentConfig(url, `  model = "gpt-4o"`+"\n  tools = "+tools),
			PlanOnly:    true,
			ExpectError: regexp.MustCompile(want),
		}
	}
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			step(`[{ name = "bad name!" }]`, `Invalid tool name`),
			step(`[{ name = "a" }, { name = "a" }]`, `Duplicate tool name`),
			step(`[{ name = "a", parameters = "[1]" }]`, `Invalid tool parameters`),
		},
	})
}
