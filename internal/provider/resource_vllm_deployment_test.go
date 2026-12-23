package provider

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/hashicorp/terraform-plugin-go/tfprotov6"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

type fakeContainer struct {
	running  bool
	exitCode int
}

// fakeDocker is an in-memory subset of the Docker Engine API.
type fakeDocker struct {
	mu          sync.Mutex
	pulled      map[string]bool
	containers  map[string]*fakeContainer
	lastCreate  map[string]any
	exitOnStart bool
	srv         *httptest.Server
}

func newFakeDocker(t *testing.T) *fakeDocker {
	t.Helper()
	f := &fakeDocker{pulled: map[string]bool{}, containers: map[string]*fakeContainer{}}
	f.srv = httptest.NewServer(http.HandlerFunc(f.serve))
	t.Cleanup(f.srv.Close)
	return f
}

func (f *fakeDocker) count() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.containers)
}

func (f *fakeDocker) serve(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	p := r.URL.Path
	switch {
	case r.Method == http.MethodGet && strings.HasPrefix(p, "/images/") && strings.HasSuffix(p, "/json"):
		if !f.pulled[strings.TrimSuffix(strings.TrimPrefix(p, "/images/"), "/json")] {
			http.Error(w, `{"message":"No such image"}`, http.StatusNotFound)
			return
		}
		fmt.Fprint(w, `{}`)
	case r.Method == http.MethodPost && p == "/images/create":
		f.pulled[r.URL.Query().Get("fromImage")] = true
		fmt.Fprintln(w, `{"status":"Pulling from vllm/vllm-openai"}`)
		fmt.Fprintln(w, `{"status":"Status: Downloaded newer image"}`)
	case r.Method == http.MethodPost && p == "/containers/create":
		_ = json.NewDecoder(r.Body).Decode(&f.lastCreate)
		if !f.pulled[f.lastCreate["Image"].(string)] {
			http.Error(w, `{"message":"No such image"}`, http.StatusNotFound)
			return
		}
		id := fmt.Sprintf("c%d", len(f.containers)+1)
		f.containers[id] = &fakeContainer{}
		fmt.Fprintf(w, `{"Id":%q}`, id)
	case r.Method == http.MethodPost && strings.HasSuffix(p, "/start"):
		c := f.containers[strings.TrimSuffix(strings.TrimPrefix(p, "/containers/"), "/start")]
		if c == nil {
			http.Error(w, `{"message":"No such container"}`, http.StatusNotFound)
			return
		}
		c.running = !f.exitOnStart
		if f.exitOnStart {
			c.exitCode = 1
		}
		w.WriteHeader(http.StatusNoContent)
	case r.Method == http.MethodGet && strings.HasSuffix(p, "/json"):
		id := strings.TrimSuffix(strings.TrimPrefix(p, "/containers/"), "/json")
		c := f.containers[id]
		if c == nil {
			http.Error(w, `{"message":"No such container"}`, http.StatusNotFound)
			return
		}
		status := "running"
		if !c.running {
			status = "exited"
		}
		fmt.Fprintf(w, `{"Id":%q,"State":{"Running":%t,"Status":%q,"ExitCode":%d}}`, id, c.running, status, c.exitCode)
	case r.Method == http.MethodDelete && strings.HasPrefix(p, "/containers/"):
		id := strings.TrimPrefix(p, "/containers/")
		if f.containers[id] == nil {
			http.Error(w, `{"message":"No such container"}`, http.StatusNotFound)
			return
		}
		delete(f.containers, id)
		w.WriteHeader(http.StatusNoContent)
	default:
		http.NotFound(w, r)
	}
}

// fakeVLLM serves GET /v1/models, standing in for the started container.
func fakeVLLM(t *testing.T) string {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"data":[{"id":"Qwen/Qwen2.5-0.5B-Instruct"}]}`)
	}))
	t.Cleanup(srv.Close)
	u, _ := url.Parse(srv.URL)
	return u.Port()
}

func vllmConfig(dockerURL, port string) string {
	return fmt.Sprintf(`
provider "aihub" {
  base_url    = "http://unused.invalid/v1"
  docker_host = %q
}

resource "aihub_vllm_deployment" "qwen" {
  name                  = "qwen"
  model                 = "Qwen/Qwen2.5-0.5B-Instruct"
  port                  = %s
  gpu_count             = 0
  args                  = ["--max-model-len", "4096"]
  env                   = { HF_TOKEN = "secret" }
  ready_timeout_seconds = 5
}
`, strings.Replace(dockerURL, "http://", "tcp://", 1), port)
}

func fastPolling(t *testing.T) {
	old := readyPollInterval
	readyPollInterval = 10 * time.Millisecond
	t.Cleanup(func() { readyPollInterval = old })
}

func TestAccVLLMDeployment_createWaitDestroy(t *testing.T) {
	fastPolling(t)
	f := newFakeDocker(t)
	port := fakeVLLM(t)
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy: func(*terraform.State) error {
			if n := f.count(); n != 0 {
				return fmt.Errorf("%d containers remain after destroy", n)
			}
			return nil
		},
		Steps: []resource.TestStep{{
			Config: vllmConfig(f.srv.URL, port),
			Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckResourceAttr("aihub_vllm_deployment.qwen", "id", "c1"),
				resource.TestCheckResourceAttr("aihub_vllm_deployment.qwen", "image", "vllm/vllm-openai:latest"),
				resource.TestCheckResourceAttr("aihub_vllm_deployment.qwen", "base_url", "http://127.0.0.1:"+port+"/v1"),
				resource.TestCheckResourceAttr("aihub_vllm_deployment.qwen", "metrics_url", "http://127.0.0.1:"+port+"/metrics"),
				func(*terraform.State) error {
					f.mu.Lock()
					defer f.mu.Unlock()
					var cmd, env []string
					for _, v := range f.lastCreate["Cmd"].([]any) {
						cmd = append(cmd, v.(string))
					}
					for _, v := range f.lastCreate["Env"].([]any) {
						env = append(env, v.(string))
					}
					want := []string{"--model", "Qwen/Qwen2.5-0.5B-Instruct", "--port", "8000", "--max-model-len", "4096"}
					if !slices.Equal(cmd, want) {
						return fmt.Errorf("Cmd = %v, want %v", cmd, want)
					}
					if !slices.Equal(env, []string{"HF_TOKEN=secret"}) {
						return fmt.Errorf("Env = %v", env)
					}
					hc := f.lastCreate["HostConfig"].(map[string]any)
					if _, ok := hc["DeviceRequests"]; ok {
						return fmt.Errorf("gpu_count = 0 must not request GPUs: %v", hc)
					}
					if !f.containers["c1"].running {
						return fmt.Errorf("container c1 is not running")
					}
					return nil
				},
			),
		}},
	})
}

func TestAccVLLMDeployment_containerExitsDuringWait(t *testing.T) {
	fastPolling(t)
	f := newFakeDocker(t)
	f.exitOnStart = true
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{{
			Config:      vllmConfig(f.srv.URL, fakeVLLM(t)),
			ExpectError: regexp.MustCompile(`stopped \(status exited, exit code 1\)`),
		}},
	})
}

// noMetricsURLServer writes state as provider 0.1.0 did: without metrics_url.
type noMetricsURLServer struct {
	tfprotov6.ProviderServer
}

func (s noMetricsURLServer) ApplyResourceChange(ctx context.Context, req *tfprotov6.ApplyResourceChangeRequest) (*tfprotov6.ApplyResourceChangeResponse, error) {
	resp, err := s.ProviderServer.ApplyResourceChange(ctx, req)
	if err == nil {
		resp.NewState, err = dropMetricsURL(ctx, s, resp.NewState)
	}
	return resp, err
}

func (s noMetricsURLServer) ReadResource(ctx context.Context, req *tfprotov6.ReadResourceRequest) (*tfprotov6.ReadResourceResponse, error) {
	resp, err := s.ProviderServer.ReadResource(ctx, req)
	if err == nil {
		resp.NewState, err = dropMetricsURL(ctx, s, resp.NewState)
	}
	return resp, err
}

func dropMetricsURL(ctx context.Context, s tfprotov6.ProviderServer, state *tfprotov6.DynamicValue) (*tfprotov6.DynamicValue, error) {
	schemas, err := s.GetProviderSchema(ctx, &tfprotov6.GetProviderSchemaRequest{})
	if err != nil {
		return nil, err
	}
	typ := schemas.ResourceSchemas["aihub_vllm_deployment"].ValueType()
	val, err := state.Unmarshal(typ)
	if err != nil || val.IsNull() {
		return state, err
	}
	attrs := map[string]tftypes.Value{}
	if err := val.As(&attrs); err != nil {
		return nil, err
	}
	attrs["metrics_url"] = tftypes.NewValue(tftypes.String, nil)
	dv, err := tfprotov6.NewDynamicValue(typ, tftypes.NewValue(typ, attrs))
	return &dv, err
}

// State from 0.1.0 has no metrics_url. An upgrade fills it on refresh and plans no change.
func TestAccVLLMDeployment_upgradeAddsMetricsURL(t *testing.T) {
	fastPolling(t)
	f := newFakeDocker(t)
	port := fakeVLLM(t)
	config := vllmConfig(f.srv.URL, port)
	old := map[string]func() (tfprotov6.ProviderServer, error){
		"aihub": func() (tfprotov6.ProviderServer, error) {
			s, err := testAccProtoV6ProviderFactories["aihub"]()
			return noMetricsURLServer{s}, err
		},
	}
	resource.Test(t, resource.TestCase{
		Steps: []resource.TestStep{
			{
				ProtoV6ProviderFactories: old,
				Config:                   config,
				Check:                    resource.TestCheckNoResourceAttr("aihub_vllm_deployment.qwen", "metrics_url"),
			},
			{
				ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
				Config:                   config,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
				},
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("aihub_vllm_deployment.qwen", "id", "c1"),
					resource.TestCheckResourceAttr("aihub_vllm_deployment.qwen", "metrics_url", "http://127.0.0.1:"+port+"/metrics"),
				),
			},
		},
	})
}
