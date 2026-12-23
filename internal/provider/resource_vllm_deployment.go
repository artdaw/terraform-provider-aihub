package provider

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64default"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/listplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/mapplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringdefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/artdaw/terraform-provider-aihub/internal/backend"
)

const (
	defaultVLLMImage = "vllm/vllm-openai:latest"
	vllmPort         = 8000
)

// readyPollInterval is a variable so tests can shorten it.
var readyPollInterval = 5 * time.Second

var (
	_ resource.ResourceWithConfigure      = &vllmDeploymentResource{}
	_ resource.ResourceWithValidateConfig = &vllmDeploymentResource{}
)

// NewVLLMDeploymentResource returns the aihub_vllm_deployment resource.
func NewVLLMDeploymentResource() resource.Resource {
	return &vllmDeploymentResource{}
}

type vllmDeploymentResource struct {
	client *Client
}

type vllmDeploymentModel struct {
	ID                  types.String `tfsdk:"id"`
	Name                types.String `tfsdk:"name"`
	Model               types.String `tfsdk:"model"`
	Image               types.String `tfsdk:"image"`
	Port                types.Int64  `tfsdk:"port"`
	GPUCount            types.Int64  `tfsdk:"gpu_count"`
	Args                types.List   `tfsdk:"args"`
	Env                 types.Map    `tfsdk:"env"`
	ReadyTimeoutSeconds types.Int64  `tfsdk:"ready_timeout_seconds"`
	BaseURL             types.String `tfsdk:"base_url"`
	MetricsURL          types.String `tfsdk:"metrics_url"`
}

func (r *vllmDeploymentResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_vllm_deployment"
}

func (r *vllmDeploymentResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	replaceS := []planmodifier.String{stringplanmodifier.RequiresReplace()}
	replaceI := []planmodifier.Int64{int64planmodifier.RequiresReplace()}
	keepS := []planmodifier.String{stringplanmodifier.UseStateForUnknown()}
	resp.Schema = schema.Schema{
		Description: "A vLLM OpenAI-compatible server running as a Docker container.",
		Attributes: map[string]schema.Attribute{
			"id":    schema.StringAttribute{Computed: true, PlanModifiers: keepS, Description: "Container ID."},
			"name":  schema.StringAttribute{Required: true, PlanModifiers: replaceS, Description: "Container name."},
			"model": schema.StringAttribute{Required: true, PlanModifiers: replaceS, Description: "Model to serve (passed as --model)."},
			"image": schema.StringAttribute{Optional: true, Computed: true, PlanModifiers: replaceS,
				Default: stringdefault.StaticString(defaultVLLMImage), Description: "Container image. Default " + defaultVLLMImage + "."},
			"port": schema.Int64Attribute{Optional: true, Computed: true, PlanModifiers: replaceI,
				Default: int64default.StaticInt64(vllmPort), Description: "Host port for the API, 1-65535. Default 8000."},
			"gpu_count": schema.Int64Attribute{Optional: true, Computed: true, PlanModifiers: replaceI,
				Default: int64default.StaticInt64(-1), Description: "NVIDIA GPUs: -1 for all (default), 0 for none, or a count."},
			"args": schema.ListAttribute{Optional: true, ElementType: types.StringType,
				PlanModifiers: []planmodifier.List{listplanmodifier.RequiresReplace()}, Description: "Extra vLLM arguments."},
			"env": schema.MapAttribute{Optional: true, Sensitive: true, ElementType: types.StringType,
				PlanModifiers: []planmodifier.Map{mapplanmodifier.RequiresReplace()},
				Description:   "Container environment, for example HF_TOKEN."},
			"ready_timeout_seconds": schema.Int64Attribute{Optional: true, Computed: true,
				Default:     int64default.StaticInt64(1200),
				Description: "Seconds to wait for the API after start. 0 does not wait. Default 1200."},
			"base_url": schema.StringAttribute{Computed: true, PlanModifiers: keepS,
				Description: "OpenAI-compatible base URL of the server, including /v1."},
			"metrics_url": schema.StringAttribute{Computed: true, PlanModifiers: keepS,
				Description: "Prometheus metrics URL of the server. Derived from base_url, not probed."},
		},
	}
}

func (r *vllmDeploymentResource) ValidateConfig(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	var cfg vllmDeploymentModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &cfg)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if v := cfg.Port; !v.IsNull() && !v.IsUnknown() && (v.ValueInt64() < 1 || v.ValueInt64() > 65535) {
		resp.Diagnostics.AddAttributeError(path.Root("port"), "Invalid port", "port must be between 1 and 65535.")
	}
	if v := cfg.GPUCount; !v.IsNull() && !v.IsUnknown() && v.ValueInt64() < -1 {
		resp.Diagnostics.AddAttributeError(path.Root("gpu_count"), "Invalid gpu_count", "gpu_count must be -1 (all), 0 (none), or a positive count.")
	}
	if v := cfg.ReadyTimeoutSeconds; !v.IsNull() && !v.IsUnknown() && v.ValueInt64() < 0 {
		resp.Diagnostics.AddAttributeError(path.Root("ready_timeout_seconds"), "Invalid ready_timeout_seconds", "ready_timeout_seconds must be 0 or more.")
	}
}

func (r *vllmDeploymentResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.client = clientFrom(req.ProviderData, &resp.Diagnostics)
}

func (r *vllmDeploymentResource) docker() (*backend.Docker, error) {
	return backend.NewDocker(r.client.DockerHost)
}

func (r *vllmDeploymentResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan vllmDeploymentModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	d, err := r.docker()
	if err != nil {
		resp.Diagnostics.AddError("Invalid docker_host", err.Error())
		return
	}

	var args []string
	var env map[string]string
	resp.Diagnostics.Append(plan.Args.ElementsAs(ctx, &args, false)...)
	resp.Diagnostics.Append(plan.Env.ElementsAs(ctx, &env, false)...)
	if resp.Diagnostics.HasError() {
		return
	}

	image := plan.Image.ValueString()
	if err := d.EnsureImage(ctx, image); err != nil {
		resp.Diagnostics.AddError("Cannot pull image "+image, err.Error())
		return
	}

	id, err := d.CreateContainer(ctx, backend.ContainerSpec{
		Name:          plan.Name.ValueString(),
		Image:         image,
		Cmd:           append([]string{"--model", plan.Model.ValueString(), "--port", fmt.Sprint(vllmPort)}, args...),
		Env:           env,
		ContainerPort: vllmPort,
		HostPort:      int(plan.Port.ValueInt64()),
		GPUCount:      plan.GPUCount.ValueInt64(),
		Labels:        map[string]string{"managed-by": "terraform-provider-aihub"},
	})
	if err != nil {
		resp.Diagnostics.AddError("Cannot create container "+plan.Name.ValueString(), err.Error())
		return
	}

	// Save state now: if start or the wait fails, Terraform taints the
	// resource and removes the container on the next apply.
	plan.ID = types.StringValue(id)
	plan.BaseURL = types.StringValue(fmt.Sprintf("http://%s:%d/v1", d.HostForURL(), plan.Port.ValueInt64()))
	plan.MetricsURL = metricsURL(plan.BaseURL)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if err := d.StartContainer(ctx, id); err != nil {
		resp.Diagnostics.AddError("Cannot start container "+plan.Name.ValueString(), err.Error())
		return
	}
	if t := plan.ReadyTimeoutSeconds.ValueInt64(); t > 0 {
		if err := waitReady(ctx, d, id, plan.BaseURL.ValueString(), time.Duration(t)*time.Second); err != nil {
			resp.Diagnostics.AddError("vLLM server not ready", err.Error())
		}
	}
}

// metricsURL returns the Prometheus endpoint of the server at baseURL.
// vLLM serves it at the root, not under /v1.
func metricsURL(baseURL types.String) types.String {
	return types.StringValue(strings.TrimSuffix(baseURL.ValueString(), "/v1") + "/metrics")
}

// waitReady polls GET <baseURL>/models until the server answers with a
// status below 500. It fails early if the container stops.
func waitReady(ctx context.Context, d *backend.Docker, id, baseURL string, timeout time.Duration) error {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	hc := &http.Client{Timeout: 5 * time.Second}
	tick := time.NewTicker(readyPollInterval)
	defer tick.Stop()
	for {
		c, err := d.InspectContainer(ctx, id)
		if err != nil {
			return err
		}
		if c == nil {
			return fmt.Errorf("container %s was removed while waiting", id)
		}
		if !c.State.Running {
			return fmt.Errorf("container %s stopped (status %s, exit code %d); see docker logs %s",
				id, c.State.Status, c.State.ExitCode, id)
		}
		if req, err := http.NewRequestWithContext(ctx, http.MethodGet, baseURL+"/models", nil); err == nil {
			if res, err := hc.Do(req); err == nil {
				res.Body.Close()
				if res.StatusCode < 500 {
					return nil
				}
			}
		}
		select {
		case <-ctx.Done():
			return fmt.Errorf("%s/models did not answer within %s: %w", baseURL, timeout, ctx.Err())
		case <-tick.C:
		}
	}
}

func (r *vllmDeploymentResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state vllmDeploymentModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	d, err := r.docker()
	if err != nil {
		resp.Diagnostics.AddError("Invalid docker_host", err.Error())
		return
	}
	c, err := d.InspectContainer(ctx, state.ID.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Cannot inspect container "+state.Name.ValueString(), err.Error())
		return
	}
	if c == nil {
		resp.State.RemoveResource(ctx)
		return
	}
	// State written before metrics_url existed gets the value here.
	state.MetricsURL = metricsURL(state.BaseURL)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

// Update only changes ready_timeout_seconds; every other argument forces replacement.
func (r *vllmDeploymentResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan vllmDeploymentModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *vllmDeploymentResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state vllmDeploymentModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	d, err := r.docker()
	if err != nil {
		resp.Diagnostics.AddError("Invalid docker_host", err.Error())
		return
	}
	if err := d.RemoveContainer(ctx, state.ID.ValueString()); err != nil {
		resp.Diagnostics.AddError("Cannot remove container "+state.Name.ValueString(), err.Error())
	}
}
