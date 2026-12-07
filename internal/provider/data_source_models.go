package provider

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"sort"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

const maxResponseBytes = 10 << 20

var (
	_ datasource.DataSource              = &modelsDataSource{}
	_ datasource.DataSourceWithConfigure = &modelsDataSource{}
)

// NewModelsDataSource returns the aihub_models data source.
func NewModelsDataSource() datasource.DataSource {
	return &modelsDataSource{}
}

type modelsDataSource struct {
	client *Client
}

type modelsDataSourceModel struct {
	ID     types.String `tfsdk:"id"`
	Models []modelModel `tfsdk:"models"`
}

type modelModel struct {
	ID      types.String `tfsdk:"id"`
	OwnedBy types.String `tfsdk:"owned_by"`
	Created types.Int64  `tfsdk:"created"`
}

// apiModel mirrors one entry of the OpenAI GET /models response.
type apiModel struct {
	ID      string `json:"id"`
	OwnedBy string `json:"owned_by"`
	Created int64  `json:"created"`
}

func (d *modelsDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_models"
}

func (d *modelsDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Lists the models served by the endpoint (GET /models), sorted by id.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Description: "The endpoint base URL.",
				Computed:    true,
			},
			"models": schema.ListNestedAttribute{
				Description: "Models the endpoint reports.",
				Computed:    true,
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						"id":       schema.StringAttribute{Computed: true, Description: "Model identifier."},
						"owned_by": schema.StringAttribute{Computed: true, Description: "Owner, if the endpoint reports one."},
						"created":  schema.Int64Attribute{Computed: true, Description: "Unix creation time, if the endpoint reports one."},
					},
				},
			},
		},
	}
}

func (d *modelsDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	if req.ProviderData == nil {
		return
	}
	client, ok := req.ProviderData.(*Client)
	if !ok {
		resp.Diagnostics.AddError("Unexpected provider data", fmt.Sprintf("expected *Client, got %T", req.ProviderData))
		return
	}
	d.client = client
}

func (d *modelsDataSource) Read(ctx context.Context, _ datasource.ReadRequest, resp *datasource.ReadResponse) {
	models, err := listModels(ctx, d.client)
	if err != nil {
		resp.Diagnostics.AddError("Cannot list models", err.Error())
		return
	}

	state := modelsDataSourceModel{
		ID:     types.StringValue(d.client.BaseURL),
		Models: make([]modelModel, 0, len(models)),
	}
	for _, m := range models {
		state.Models = append(state.Models, modelModel{
			ID:      types.StringValue(m.ID),
			OwnedBy: types.StringValue(m.OwnedBy),
			Created: types.Int64Value(m.Created),
		})
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func listModels(ctx context.Context, c *Client) ([]apiModel, error) {
	url := c.BaseURL + "/models"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	if c.APIKey != "" {
		req.Header.Set("Authorization", "Bearer "+c.APIKey)
	}

	res, err := c.HTTP.Do(req)
	if err != nil {
		return nil, fmt.Errorf("GET %s: %w", url, err)
	}
	defer res.Body.Close()

	body, err := io.ReadAll(io.LimitReader(res.Body, maxResponseBytes))
	if err != nil {
		return nil, fmt.Errorf("GET %s: reading body: %w", url, err)
	}
	if res.StatusCode < 200 || res.StatusCode > 299 {
		snippet := body
		if len(snippet) > 512 {
			snippet = snippet[:512]
		}
		return nil, fmt.Errorf("GET %s: HTTP %d: %s", url, res.StatusCode, snippet)
	}

	var payload struct {
		Data []apiModel `json:"data"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		return nil, fmt.Errorf("GET %s: decoding response: %w", url, err)
	}
	// Endpoints do not guarantee order; sort so plans stay stable.
	sort.Slice(payload.Data, func(i, j int) bool { return payload.Data[i].ID < payload.Data[j].ID })
	return payload.Data, nil
}
