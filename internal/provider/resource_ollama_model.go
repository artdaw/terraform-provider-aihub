package provider

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/artdaw/terraform-provider-aihub/internal/backend"
)

var (
	_ resource.ResourceWithConfigure      = &ollamaModelResource{}
	_ resource.ResourceWithImportState    = &ollamaModelResource{}
	_ resource.ResourceWithValidateConfig = &ollamaModelResource{}
)

// NewOllamaModelResource returns the aihub_ollama_model resource.
func NewOllamaModelResource() resource.Resource {
	return &ollamaModelResource{}
}

type ollamaModelResource struct {
	client *Client
}

type ollamaModelModel struct {
	ID         types.String `tfsdk:"id"`
	Name       types.String `tfsdk:"name"`
	From       types.String `tfsdk:"from"`
	System     types.String `tfsdk:"system"`
	Template   types.String `tfsdk:"template"`
	Parameters types.String `tfsdk:"parameters"`
	Digest     types.String `tfsdk:"digest"`
	Size       types.Int64  `tfsdk:"size"`
}

func (r *ollamaModelResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_ollama_model"
}

func (r *ollamaModelResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	replace := []planmodifier.String{stringplanmodifier.RequiresReplace()}
	keep := []planmodifier.String{stringplanmodifier.UseStateForUnknown()}
	resp.Schema = schema.Schema{
		Description: "A model on an Ollama server. Without `from` the model is pulled; " +
			"with `from` a custom model is created from that base model.",
		Attributes: map[string]schema.Attribute{
			"id":   schema.StringAttribute{Computed: true, PlanModifiers: keep, Description: "Same as name."},
			"name": schema.StringAttribute{Required: true, PlanModifiers: replace, Description: "Model name, for example llama3.2:1b."},
			"from": schema.StringAttribute{Optional: true, PlanModifiers: replace,
				Description: "Base model. When set, a custom model is created instead of pulled. The base model must exist on the server."},
			"system":   schema.StringAttribute{Optional: true, PlanModifiers: replace, Description: "System prompt. Requires from."},
			"template": schema.StringAttribute{Optional: true, PlanModifiers: replace, Description: "Prompt template. Requires from."},
			"parameters": schema.StringAttribute{Optional: true, PlanModifiers: replace,
				Description: "JSON object of model parameters, for example jsonencode({ temperature = 0.2 }). Requires from."},
			"digest": schema.StringAttribute{Computed: true, PlanModifiers: keep, Description: "Model digest reported by Ollama."},
			"size":   schema.Int64Attribute{Computed: true, Description: "Model size in bytes."},
		},
	}
}

func (r *ollamaModelResource) ValidateConfig(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	var cfg ollamaModelModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &cfg)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if cfg.From.IsNull() {
		for name, v := range map[string]types.String{"system": cfg.System, "template": cfg.Template, "parameters": cfg.Parameters} {
			if !v.IsNull() {
				resp.Diagnostics.AddAttributeError(path.Root(name), "Requires from", name+" applies only to a created model; set from.")
			}
		}
	}
	if !cfg.Parameters.IsNull() && !cfg.Parameters.IsUnknown() {
		if _, err := parseParameters(cfg.Parameters.ValueString()); err != nil {
			resp.Diagnostics.AddAttributeError(path.Root("parameters"), "Invalid parameters", err.Error())
		}
	}
}

func parseParameters(s string) (map[string]any, error) {
	var m map[string]any
	if err := json.Unmarshal([]byte(s), &m); err != nil || m == nil {
		return nil, fmt.Errorf("parameters must be a JSON object, for example jsonencode({ temperature = 0.2 })")
	}
	return m, nil
}

func (r *ollamaModelResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.client = clientFrom(req.ProviderData, &resp.Diagnostics)
}

func (r *ollamaModelResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan ollamaModelModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	name := plan.Name.ValueString()

	var err error
	if plan.From.IsNull() {
		err = r.client.Ollama.Pull(ctx, name)
	} else {
		var params map[string]any
		if !plan.Parameters.IsNull() {
			if params, err = parseParameters(plan.Parameters.ValueString()); err != nil {
				resp.Diagnostics.AddAttributeError(path.Root("parameters"), "Invalid parameters", err.Error())
				return
			}
		}
		err = r.client.Ollama.Create(ctx, backend.OllamaCreate{
			Model:      name,
			From:       plan.From.ValueString(),
			System:     plan.System.ValueString(),
			Template:   plan.Template.ValueString(),
			Parameters: params,
		})
	}
	if err != nil {
		resp.Diagnostics.AddError("Cannot create Ollama model "+name, err.Error())
		return
	}

	m, err := r.client.Ollama.Get(ctx, name)
	if err != nil {
		resp.Diagnostics.AddError("Cannot read Ollama model "+name, err.Error())
		return
	}
	if m == nil {
		resp.Diagnostics.AddError("Ollama model missing after create", name+" is not in /api/tags.")
		return
	}
	plan.ID = plan.Name
	plan.Digest = types.StringValue(m.Digest)
	plan.Size = types.Int64Value(m.Size)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *ollamaModelResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state ollamaModelModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	m, err := r.client.Ollama.Get(ctx, state.Name.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Cannot read Ollama model "+state.Name.ValueString(), err.Error())
		return
	}
	if m == nil {
		resp.State.RemoveResource(ctx)
		return
	}
	state.ID = state.Name
	state.Digest = types.StringValue(m.Digest)
	state.Size = types.Int64Value(m.Size)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

// Update is never called with changes: every argument forces replacement.
func (r *ollamaModelResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan ollamaModelModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *ollamaModelResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state ollamaModelModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if err := r.client.Ollama.Delete(ctx, state.Name.ValueString()); err != nil {
		resp.Diagnostics.AddError("Cannot delete Ollama model "+state.Name.ValueString(), err.Error())
	}
}

func (r *ollamaModelResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), req.ID)...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("name"), req.ID)...)
}
