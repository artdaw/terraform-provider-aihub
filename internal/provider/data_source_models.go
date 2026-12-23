package provider

import (
	"context"
	"fmt"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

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
	ID      types.String  `tfsdk:"id"`
	OwnedBy types.String  `tfsdk:"owned_by"`
	Created types.Int64   `tfsdk:"created"`
	Pricing *modelPricing `tfsdk:"pricing"`
}

type modelPricing struct {
	Prompt     types.String `tfsdk:"prompt"`
	Completion types.String `tfsdk:"completion"`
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
						"pricing": schema.SingleNestedAttribute{
							Computed:    true,
							Description: "Token prices. Null if the endpoint does not report them.",
							Attributes: map[string]schema.Attribute{
								"prompt":     schema.StringAttribute{Computed: true, Description: "USD per input token, as the endpoint reports it."},
								"completion": schema.StringAttribute{Computed: true, Description: "USD per output token, as the endpoint reports it."},
							},
						},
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
	models, err := d.client.OpenAI.ListModels(ctx)
	if err != nil {
		resp.Diagnostics.AddError("Cannot list models", err.Error())
		return
	}

	state := modelsDataSourceModel{
		ID:     types.StringValue(d.client.OpenAI.BaseURL),
		Models: make([]modelModel, 0, len(models)),
	}
	for _, m := range models {
		var pricing *modelPricing
		if m.Pricing != nil {
			pricing = &modelPricing{
				Prompt:     types.StringPointerValue(m.Pricing.Prompt),
				Completion: types.StringPointerValue(m.Pricing.Completion),
			}
		}
		state.Models = append(state.Models, modelModel{
			ID:      types.StringValue(m.ID),
			OwnedBy: types.StringValue(m.OwnedBy),
			Created: types.Int64Value(m.Created),
			Pricing: pricing,
		})
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}
