package provider

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/artdaw/terraform-provider-aihub/internal/backend"
)

var (
	_ resource.ResourceWithConfigure      = &agentResource{}
	_ resource.ResourceWithValidateConfig = &agentResource{}
	_ resource.ResourceWithModifyPlan     = &agentResource{}
)

// toolNameRe is the OpenAI function name rule.
var toolNameRe = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,64}$`)

// NewAgentResource returns the aihub_agent resource.
func NewAgentResource() resource.Resource {
	return &agentResource{}
}

type agentResource struct {
	client *Client
}

type agentModel struct {
	ID            types.String  `tfsdk:"id"`
	Name          types.String  `tfsdk:"name"`
	Model         types.String  `tfsdk:"model"`
	SystemPrompt  types.String  `tfsdk:"system_prompt"`
	Temperature   types.Float64 `tfsdk:"temperature"`
	MaxTokens     types.Int64   `tfsdk:"max_tokens"`
	Tools         types.List    `tfsdk:"tools"`
	ValidateModel types.Bool    `tfsdk:"validate_model"`
	BaseURL       types.String  `tfsdk:"base_url"`
	SpecJSON      types.String  `tfsdk:"spec_json"`
}

type agentToolModel struct {
	Name        types.String `tfsdk:"name"`
	Description types.String `tfsdk:"description"`
	Parameters  types.String `tfsdk:"parameters"`
}

func (r *agentResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_agent"
}

func (r *agentResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "A portable agent (model, system prompt, tools) kept in Terraform state. " +
			"It is checked against the provider's endpoint and rendered as a chat-completions request template.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{Computed: true, Description: "Same as name."},
			"name": schema.StringAttribute{Required: true, Description: "Agent name.",
				PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace()}},
			"model":         schema.StringAttribute{Required: true, Description: "Model ID on the endpoint."},
			"system_prompt": schema.StringAttribute{Optional: true, Description: "System message."},
			"temperature":   schema.Float64Attribute{Optional: true, Description: "Sampling temperature, 0-2."},
			"max_tokens":    schema.Int64Attribute{Optional: true, Description: "Output token limit, 1 or more."},
			"tools": schema.ListNestedAttribute{
				Optional:    true,
				Description: "Function tools the agent can call.",
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						"name":        schema.StringAttribute{Required: true, Description: "Function name: 1-64 of a-z A-Z 0-9 _ -."},
						"description": schema.StringAttribute{Optional: true, Description: "What the function does."},
						"parameters": schema.StringAttribute{Optional: true,
							Description: "JSON Schema of the arguments, as a JSON object string (use jsonencode)."},
					},
				},
			},
			"validate_model": schema.BoolAttribute{Optional: true, Computed: true, Default: booldefault.StaticBool(true),
				Description: "Check at apply time that the endpoint serves the model. Default true."},
			"base_url": schema.StringAttribute{Computed: true, Description: "The provider's base_url."},
			"spec_json": schema.StringAttribute{Computed: true,
				Description: "Chat-completions request template: model, messages, tools, temperature, max_tokens."},
		},
	}
}

func (r *agentResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.client = clientFrom(req.ProviderData, &resp.Diagnostics)
}

func (r *agentResource) ValidateConfig(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	var cfg agentModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &cfg)...)
	if resp.Diagnostics.HasError() {
		return
	}
	for name, v := range map[string]types.String{"name": cfg.Name, "model": cfg.Model} {
		if !v.IsUnknown() && strings.TrimSpace(v.ValueString()) == "" {
			resp.Diagnostics.AddAttributeError(path.Root(name), "Empty "+name, name+" must not be empty.")
		}
	}
	if v := cfg.Temperature; !v.IsNull() && !v.IsUnknown() && (v.ValueFloat64() < 0 || v.ValueFloat64() > 2) {
		resp.Diagnostics.AddAttributeError(path.Root("temperature"), "Invalid temperature", "temperature must be between 0 and 2.")
	}
	if v := cfg.MaxTokens; !v.IsNull() && !v.IsUnknown() && v.ValueInt64() < 1 {
		resp.Diagnostics.AddAttributeError(path.Root("max_tokens"), "Invalid max_tokens", "max_tokens must be 1 or more.")
	}
	if cfg.Tools.IsNull() || cfg.Tools.IsUnknown() {
		return
	}
	var tools []agentToolModel
	resp.Diagnostics.Append(cfg.Tools.ElementsAs(ctx, &tools, false)...)
	seen := map[string]bool{}
	for i, t := range tools {
		p := path.Root("tools").AtListIndex(i)
		if !t.Name.IsUnknown() {
			n := t.Name.ValueString()
			if !toolNameRe.MatchString(n) {
				resp.Diagnostics.AddAttributeError(p.AtName("name"), "Invalid tool name",
					fmt.Sprintf("%q must be 1-64 characters from a-z A-Z 0-9 _ -.", n))
			}
			if seen[n] {
				resp.Diagnostics.AddAttributeError(p.AtName("name"), "Duplicate tool name", fmt.Sprintf("%q is used more than once.", n))
			}
			seen[n] = true
		}
		if !t.Parameters.IsNull() && !t.Parameters.IsUnknown() {
			if _, err := jsonObject(t.Parameters.ValueString()); err != nil {
				resp.Diagnostics.AddAttributeError(p.AtName("parameters"), "Invalid tool parameters", err.Error())
			}
		}
	}
}

// jsonObject returns s compacted, or an error if s is not a JSON object.
func jsonObject(s string) (json.RawMessage, error) {
	var m map[string]any
	if err := json.Unmarshal([]byte(s), &m); err != nil || m == nil {
		return nil, fmt.Errorf("must be a JSON object, for example jsonencode({ type = \"object\" })")
	}
	var buf bytes.Buffer
	if err := json.Compact(&buf, []byte(s)); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// buildSpec renders spec_json. ok is false while any input is unknown.
func buildSpec(ctx context.Context, m agentModel) (spec string, ok bool, diags diag.Diagnostics) {
	if m.Model.IsUnknown() || m.SystemPrompt.IsUnknown() || m.Temperature.IsUnknown() ||
		m.MaxTokens.IsUnknown() || m.Tools.IsUnknown() {
		return "", false, nil
	}

	type message struct {
		Role    string `json:"role"`
		Content string `json:"content"`
	}
	type function struct {
		Name        string          `json:"name"`
		Description string          `json:"description,omitempty"`
		Parameters  json.RawMessage `json:"parameters,omitempty"`
	}
	type tool struct {
		Type     string   `json:"type"`
		Function function `json:"function"`
	}
	out := struct {
		Model       string    `json:"model"`
		Messages    []message `json:"messages,omitempty"`
		Tools       []tool    `json:"tools,omitempty"`
		Temperature *float64  `json:"temperature,omitempty"`
		MaxTokens   *int64    `json:"max_tokens,omitempty"`
	}{Model: m.Model.ValueString()}

	if !m.SystemPrompt.IsNull() {
		out.Messages = []message{{Role: "system", Content: m.SystemPrompt.ValueString()}}
	}
	if !m.Temperature.IsNull() {
		v := m.Temperature.ValueFloat64()
		out.Temperature = &v
	}
	if !m.MaxTokens.IsNull() {
		v := m.MaxTokens.ValueInt64()
		out.MaxTokens = &v
	}
	if !m.Tools.IsNull() {
		var tools []agentToolModel
		diags.Append(m.Tools.ElementsAs(ctx, &tools, false)...)
		if diags.HasError() {
			return "", false, diags
		}
		for _, t := range tools {
			if t.Name.IsUnknown() || t.Description.IsUnknown() || t.Parameters.IsUnknown() {
				return "", false, diags
			}
			f := function{Name: t.Name.ValueString(), Description: t.Description.ValueString()}
			if !t.Parameters.IsNull() {
				raw, err := jsonObject(t.Parameters.ValueString())
				if err != nil {
					diags.AddError("Invalid tool parameters", err.Error())
					return "", false, diags
				}
				f.Parameters = raw
			}
			out.Tools = append(out.Tools, tool{Type: "function", Function: f})
		}
	}

	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false) // prompts often contain < > &
	if err := enc.Encode(out); err != nil {
		diags.AddError("Cannot render spec_json", err.Error())
		return "", false, diags
	}
	return strings.TrimSuffix(buf.String(), "\n"), true, diags
}

func (r *agentResource) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	if req.Plan.Raw.IsNull() || r.client == nil {
		return // destroy, or provider not configured yet
	}
	var plan agentModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	plan.ID = plan.Name
	plan.BaseURL = types.StringValue(r.client.OpenAI.BaseURL)
	spec, ok, diags := buildSpec(ctx, plan)
	resp.Diagnostics.Append(diags...)
	if ok {
		plan.SpecJSON = types.StringValue(spec)
	}
	resp.Diagnostics.Append(resp.Plan.Set(ctx, &plan)...)
}

// apply checks the model and stores the plan with computed values.
func (r *agentResource) apply(ctx context.Context, plan agentModel, state *tfsdk.State, diags *diag.Diagnostics) {
	if plan.ValidateModel.ValueBool() {
		if err := r.checkModel(ctx, plan.Model.ValueString()); err != nil {
			diags.AddAttributeError(path.Root("model"), "Model not available", err.Error())
			return
		}
	}
	spec, ok, d := buildSpec(ctx, plan)
	diags.Append(d...)
	if diags.HasError() {
		return
	}
	if !ok {
		diags.AddError("Unknown agent arguments", "All agent arguments must be known at apply time.")
		return
	}
	plan.ID = plan.Name
	plan.BaseURL = types.StringValue(r.client.OpenAI.BaseURL)
	plan.SpecJSON = types.StringValue(spec)
	diags.Append(state.Set(ctx, &plan)...)
}

func (r *agentResource) checkModel(ctx context.Context, model string) error {
	models, err := r.client.OpenAI.ListModels(ctx)
	if err != nil {
		return fmt.Errorf("cannot list models to check %q (set validate_model = false to skip): %w", model, err)
	}
	want := backend.NormalizeModelName(model)
	for _, m := range models {
		if backend.NormalizeModelName(m.ID) == want {
			return nil
		}
	}
	return fmt.Errorf("%s does not serve model %q (%d models listed). Create it first, or set validate_model = false",
		r.client.OpenAI.BaseURL, model, len(models))
}

func (r *agentResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan agentModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	r.apply(ctx, plan, &resp.State, &resp.Diagnostics)
}

func (r *agentResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan agentModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	r.apply(ctx, plan, &resp.State, &resp.Diagnostics)
}

// Read makes no remote call: the agent exists only in state.
func (r *agentResource) Read(context.Context, resource.ReadRequest, *resource.ReadResponse) {}

// Delete makes no remote call: removing the state removes the agent.
func (r *agentResource) Delete(context.Context, resource.DeleteRequest, *resource.DeleteResponse) {}
