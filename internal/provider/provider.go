package provider

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/provider"
	"github.com/hashicorp/terraform-plugin-framework/provider/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/artdaw/terraform-provider-aihub/internal/backend"
)

const defaultBaseURL = "https://api.openai.com/v1"

var _ provider.Provider = &aihubProvider{}

type aihubProvider struct {
	version string
}

type aihubProviderModel struct {
	BaseURL    types.String `tfsdk:"base_url"`
	APIKey     types.String `tfsdk:"api_key"`
	OllamaURL  types.String `tfsdk:"ollama_url"`
	DockerHost types.String `tfsdk:"docker_host"`
}

// Client holds the configured backends shared with data sources and resources.
type Client struct {
	OpenAI *backend.OpenAI
	Ollama *backend.Ollama
	// DockerHost is parsed only when a Docker-backed resource is used.
	DockerHost string
}

// New returns a provider factory for the given version.
func New(version string) func() provider.Provider {
	return func() provider.Provider {
		return &aihubProvider{version: version}
	}
}

func (p *aihubProvider) Metadata(_ context.Context, _ provider.MetadataRequest, resp *provider.MetadataResponse) {
	resp.TypeName = "aihub"
	resp.Version = p.version
}

func (p *aihubProvider) Schema(_ context.Context, _ provider.SchemaRequest, resp *provider.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Manages AI models and agent resources on any OpenAI-compatible endpoint.",
		Attributes: map[string]schema.Attribute{
			"base_url": schema.StringAttribute{
				Description: "Base URL of the OpenAI-compatible API, including any /v1 suffix. " +
					"Defaults to $AIHUB_BASE_URL, then " + defaultBaseURL + ".",
				Optional: true,
			},
			"api_key": schema.StringAttribute{
				Description: "Bearer token. Defaults to $OPENAI_API_KEY. Local servers can omit it.",
				Optional:    true,
				Sensitive:   true,
			},
			"ollama_url": schema.StringAttribute{
				Description: "Native Ollama API URL (/api/*), used by aihub_ollama_model. " +
					"Defaults to base_url without a trailing /v1.",
				Optional: true,
			},
			"docker_host": schema.StringAttribute{
				Description: "Docker Engine API, used by aihub_vllm_deployment: unix:///path or tcp://host:port " +
					"(plain HTTP). Defaults to $DOCKER_HOST, then " + backend.DefaultDockerHost + ".",
				Optional: true,
			},
		},
	}
}

func (p *aihubProvider) Configure(ctx context.Context, req provider.ConfigureRequest, resp *provider.ConfigureResponse) {
	var cfg aihubProviderModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &cfg)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if cfg.BaseURL.IsUnknown() {
		resp.Diagnostics.AddAttributeError(path.Root("base_url"), "Unknown base_url",
			"base_url must be known at plan time. Set it to a static value or use $AIHUB_BASE_URL.")
	}
	if cfg.APIKey.IsUnknown() {
		resp.Diagnostics.AddAttributeError(path.Root("api_key"), "Unknown api_key",
			"api_key must be known at plan time. Set it to a static value or use $OPENAI_API_KEY.")
	}
	for _, a := range []struct {
		name string
		v    types.String
	}{{"ollama_url", cfg.OllamaURL}, {"docker_host", cfg.DockerHost}} {
		if a.v.IsUnknown() {
			resp.Diagnostics.AddAttributeError(path.Root(a.name), "Unknown "+a.name, a.name+" must be known at plan time.")
		}
	}
	if resp.Diagnostics.HasError() {
		return
	}

	baseURL, apiKey, err := resolveEndpoint(cfg.BaseURL.ValueString(), cfg.APIKey.ValueString())
	if err != nil {
		resp.Diagnostics.AddAttributeError(path.Root("base_url"), "Invalid base_url", err.Error())
		return
	}

	ollamaURL, err := resolveOllamaURL(cfg.OllamaURL.ValueString(), baseURL)
	if err != nil {
		resp.Diagnostics.AddAttributeError(path.Root("ollama_url"), "Invalid ollama_url", err.Error())
		return
	}

	client := &Client{
		OpenAI:     &backend.OpenAI{BaseURL: baseURL, APIKey: apiKey, HTTP: &http.Client{Timeout: 60 * time.Second}},
		Ollama:     &backend.Ollama{BaseURL: ollamaURL, HTTP: &http.Client{}},
		DockerHost: resolveDockerHost(cfg.DockerHost.ValueString()),
	}
	resp.DataSourceData = client
	resp.ResourceData = client
}

// resolveEndpoint applies env fallbacks and validates the base URL.
// Empty config values fall back to $AIHUB_BASE_URL / $OPENAI_API_KEY.
func resolveEndpoint(cfgBaseURL, cfgAPIKey string) (string, string, error) {
	baseURL := cfgBaseURL
	if baseURL == "" {
		baseURL = os.Getenv("AIHUB_BASE_URL")
	}
	if baseURL == "" {
		baseURL = defaultBaseURL
	}
	apiKey := cfgAPIKey
	if apiKey == "" {
		apiKey = os.Getenv("OPENAI_API_KEY")
	}

	baseURL, err := checkHTTPURL(baseURL)
	if err != nil {
		return "", "", err
	}
	return baseURL, apiKey, nil
}

// resolveOllamaURL defaults to baseURL (already validated) without its /v1 suffix.
func resolveOllamaURL(cfgOllamaURL, baseURL string) (string, error) {
	if cfgOllamaURL == "" {
		return strings.TrimSuffix(baseURL, "/v1"), nil
	}
	return checkHTTPURL(cfgOllamaURL)
}

func resolveDockerHost(cfgDockerHost string) string {
	if cfgDockerHost != "" {
		return cfgDockerHost
	}
	if h := os.Getenv("DOCKER_HOST"); h != "" {
		return h
	}
	return backend.DefaultDockerHost
}

// checkHTTPURL validates an absolute http(s) URL and trims trailing slashes.
func checkHTTPURL(raw string) (string, error) {
	u, err := url.Parse(raw)
	if err != nil {
		return "", fmt.Errorf("cannot parse %q: %w", raw, err)
	}
	if (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return "", fmt.Errorf("%q must be an absolute http:// or https:// URL", raw)
	}
	return strings.TrimRight(raw, "/"), nil
}

func (p *aihubProvider) DataSources(_ context.Context) []func() datasource.DataSource {
	return []func() datasource.DataSource{
		NewModelsDataSource,
	}
}

func (p *aihubProvider) Resources(_ context.Context) []func() resource.Resource {
	return []func() resource.Resource{
		NewOllamaModelResource,
		NewVLLMDeploymentResource,
		NewAgentResource,
		NewFineTuningJobResource,
	}
}

// clientFrom converts provider data passed to Configure. It returns nil
// before the provider is configured (for example during validation).
func clientFrom(data any, diags *diag.Diagnostics) *Client {
	if data == nil {
		return nil
	}
	c, ok := data.(*Client)
	if !ok {
		diags.AddError("Unexpected provider data", fmt.Sprintf("expected *Client, got %T", data))
	}
	return c
}
