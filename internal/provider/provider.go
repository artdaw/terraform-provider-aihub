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
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/provider"
	"github.com/hashicorp/terraform-plugin-framework/provider/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

const defaultBaseURL = "https://api.openai.com/v1"

var _ provider.Provider = &aihubProvider{}

type aihubProvider struct {
	version string
}

type aihubProviderModel struct {
	BaseURL types.String `tfsdk:"base_url"`
	APIKey  types.String `tfsdk:"api_key"`
}

// Client is the configured endpoint shared with data sources and resources.
type Client struct {
	BaseURL string
	APIKey  string
	HTTP    *http.Client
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
	if resp.Diagnostics.HasError() {
		return
	}

	baseURL, apiKey, err := resolveEndpoint(cfg.BaseURL.ValueString(), cfg.APIKey.ValueString())
	if err != nil {
		resp.Diagnostics.AddAttributeError(path.Root("base_url"), "Invalid base_url", err.Error())
		return
	}

	client := &Client{
		BaseURL: baseURL,
		APIKey:  apiKey,
		HTTP:    &http.Client{Timeout: 60 * time.Second},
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

	u, err := url.Parse(baseURL)
	if err != nil {
		return "", "", fmt.Errorf("cannot parse %q: %w", baseURL, err)
	}
	if (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return "", "", fmt.Errorf("%q must be an absolute http:// or https:// URL", baseURL)
	}
	return strings.TrimRight(baseURL, "/"), apiKey, nil
}

func (p *aihubProvider) DataSources(_ context.Context) []func() datasource.DataSource {
	return []func() datasource.DataSource{
		NewModelsDataSource,
	}
}

func (p *aihubProvider) Resources(_ context.Context) []func() resource.Resource {
	return nil
}
