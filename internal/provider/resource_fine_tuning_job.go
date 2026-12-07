package provider

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"time"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/float64planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64default"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/artdaw/terraform-provider-aihub/internal/backend"
)

// jobPollInterval is a variable so tests can shorten it.
var jobPollInterval = 30 * time.Second

var (
	_ resource.ResourceWithConfigure      = &fineTuningJobResource{}
	_ resource.ResourceWithValidateConfig = &fineTuningJobResource{}
	_ resource.ResourceWithModifyPlan     = &fineTuningJobResource{}
)

// NewFineTuningJobResource returns the aihub_fine_tuning_job resource.
func NewFineTuningJobResource() resource.Resource {
	return &fineTuningJobResource{}
}

type fineTuningJobResource struct {
	client *Client
}

type fineTuningJobModel struct {
	ID                     types.String  `tfsdk:"id"`
	Model                  types.String  `tfsdk:"model"`
	TrainingFile           types.String  `tfsdk:"training_file"`
	ValidationFile         types.String  `tfsdk:"validation_file"`
	Suffix                 types.String  `tfsdk:"suffix"`
	Seed                   types.Int64   `tfsdk:"seed"`
	NEpochs                types.Int64   `tfsdk:"n_epochs"`
	BatchSize              types.Int64   `tfsdk:"batch_size"`
	LearningRateMultiplier types.Float64 `tfsdk:"learning_rate_multiplier"`
	WaitTimeoutSeconds     types.Int64   `tfsdk:"wait_timeout_seconds"`
	Status                 types.String  `tfsdk:"status"`
	FineTunedModel         types.String  `tfsdk:"fine_tuned_model"`
	TrainedTokens          types.Int64   `tfsdk:"trained_tokens"`
	TrainingFileID         types.String  `tfsdk:"training_file_id"`
	ValidationFileID       types.String  `tfsdk:"validation_file_id"`
	ContentSHA256          types.String  `tfsdk:"content_sha256"`
}

func (r *fineTuningJobResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_fine_tuning_job"
}

func (r *fineTuningJobResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	replaceS := []planmodifier.String{stringplanmodifier.RequiresReplace()}
	replaceI := []planmodifier.Int64{int64planmodifier.RequiresReplace()}
	keepS := []planmodifier.String{stringplanmodifier.UseStateForUnknown()}
	keepI := []planmodifier.Int64{int64planmodifier.UseStateForUnknown()}
	resp.Schema = schema.Schema{
		Description: "A supervised fine-tuning job on the OpenAI fine-tuning API. The fine-tuned model is kept on destroy.",
		Attributes: map[string]schema.Attribute{
			"id":              schema.StringAttribute{Computed: true, PlanModifiers: keepS, Description: "Job ID."},
			"model":           schema.StringAttribute{Required: true, PlanModifiers: replaceS, Description: "Base model to fine-tune."},
			"training_file":   schema.StringAttribute{Required: true, PlanModifiers: replaceS, Description: "Local path of the training JSONL file."},
			"validation_file": schema.StringAttribute{Optional: true, PlanModifiers: replaceS, Description: "Local path of the validation JSONL file."},
			"suffix":          schema.StringAttribute{Optional: true, PlanModifiers: replaceS, Description: "Text added to the fine-tuned model name."},
			"seed":            schema.Int64Attribute{Optional: true, PlanModifiers: replaceI, Description: "Job seed."},
			"n_epochs":        schema.Int64Attribute{Optional: true, PlanModifiers: replaceI, Description: "Training epochs, 1 or more. Server default when not set."},
			"batch_size":      schema.Int64Attribute{Optional: true, PlanModifiers: replaceI, Description: "Batch size, 1 or more. Server default when not set."},
			"learning_rate_multiplier": schema.Float64Attribute{Optional: true,
				PlanModifiers: []planmodifier.Float64{float64planmodifier.RequiresReplace()},
				Description:   "Learning rate multiplier, more than 0. Server default when not set."},
			"wait_timeout_seconds": schema.Int64Attribute{Optional: true, Computed: true, Default: int64default.StaticInt64(10800),
				Description: "Seconds the apply waits for the job. 0 does not wait. At the timeout the apply succeeds with a warning. Default 10800."},
			"status":             schema.StringAttribute{Computed: true, PlanModifiers: keepS, Description: "Job status."},
			"fine_tuned_model":   schema.StringAttribute{Computed: true, PlanModifiers: keepS, Description: "Fine-tuned model ID; empty until the job succeeds."},
			"trained_tokens":     schema.Int64Attribute{Computed: true, PlanModifiers: keepI, Description: "Billable tokens trained."},
			"training_file_id":   schema.StringAttribute{Computed: true, PlanModifiers: keepS, Description: "Uploaded training file ID."},
			"validation_file_id": schema.StringAttribute{Computed: true, PlanModifiers: keepS, Description: "Uploaded validation file ID; empty if none."},
			"content_sha256": schema.StringAttribute{Computed: true,
				Description: "Combined SHA-256 of the training and validation file contents. A change starts a new job."},
		},
	}
}

func (r *fineTuningJobResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.client = clientFrom(req.ProviderData, &resp.Diagnostics)
}

func (r *fineTuningJobResource) ValidateConfig(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	var cfg fineTuningJobModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &cfg)...)
	if resp.Diagnostics.HasError() {
		return
	}
	for name, v := range map[string]types.Int64{"n_epochs": cfg.NEpochs, "batch_size": cfg.BatchSize} {
		if !v.IsNull() && !v.IsUnknown() && v.ValueInt64() < 1 {
			resp.Diagnostics.AddAttributeError(path.Root(name), "Invalid "+name, name+" must be 1 or more.")
		}
	}
	if v := cfg.LearningRateMultiplier; !v.IsNull() && !v.IsUnknown() && v.ValueFloat64() <= 0 {
		resp.Diagnostics.AddAttributeError(path.Root("learning_rate_multiplier"), "Invalid learning_rate_multiplier",
			"learning_rate_multiplier must be more than 0.")
	}
	if v := cfg.WaitTimeoutSeconds; !v.IsNull() && !v.IsUnknown() && v.ValueInt64() < 0 {
		resp.Diagnostics.AddAttributeError(path.Root("wait_timeout_seconds"), "Invalid wait_timeout_seconds",
			"wait_timeout_seconds must be 0 or more.")
	}
}

// ModifyPlan hashes the local files so a content change plans a new job.
func (r *fineTuningJobResource) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	if req.Plan.Raw.IsNull() {
		return // destroy
	}
	var plan fineTuningJobModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() || plan.TrainingFile.IsUnknown() || plan.ValidationFile.IsUnknown() {
		return
	}
	sum, ok := planHash(plan, &resp.Diagnostics)
	if !ok {
		return
	}
	plan.ContentSHA256 = types.StringValue(sum)
	resp.Diagnostics.Append(resp.Plan.Set(ctx, &plan)...)

	if req.State.Raw.IsNull() {
		return
	}
	var state fineTuningJobModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if !state.ContentSHA256.Equal(plan.ContentSHA256) {
		resp.RequiresReplace = append(resp.RequiresReplace, path.Root("content_sha256"))
	}
}

// planHash hashes the training and validation files, and reports a read
// error on the attribute of the file that failed.
func planHash(m fineTuningJobModel, diags *diag.Diagnostics) (string, bool) {
	train, err := hashFile(m.TrainingFile.ValueString())
	if err != nil {
		diags.AddAttributeError(path.Root("training_file"), "Cannot read training data", err.Error())
		return "", false
	}
	var valid string
	if !m.ValidationFile.IsNull() {
		if valid, err = hashFile(m.ValidationFile.ValueString()); err != nil {
			diags.AddAttributeError(path.Root("validation_file"), "Cannot read validation data", err.Error())
			return "", false
		}
	}
	return combineHashes(train, valid), true
}

// combineHashes hashes the per-file hashes, so data moved between the
// files changes the result.
func combineHashes(train, valid string) string {
	sum := sha256.Sum256([]byte("training:" + train + "\nvalidation:" + valid + "\n"))
	return hex.EncodeToString(sum[:])
}

func hashFile(p string) (string, error) {
	f, err := os.Open(p)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", fmt.Errorf("reading %s: %w", p, err)
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func (r *fineTuningJobResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan fineTuningJobModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	api := r.client.OpenAI
	if plan.ContentSHA256.IsUnknown() { // file paths were unknown at plan time
		sum, ok := planHash(plan, &resp.Diagnostics)
		if !ok {
			return
		}
		plan.ContentSHA256 = types.StringValue(sum)
	}

	trainID, err := api.UploadFile(ctx, plan.TrainingFile.ValueString(), "fine-tune")
	if err != nil {
		resp.Diagnostics.AddError("Cannot upload training file", err.Error())
		return
	}
	var validID string
	if !plan.ValidationFile.IsNull() {
		if validID, err = api.UploadFile(ctx, plan.ValidationFile.ValueString(), "fine-tune"); err != nil {
			r.deleteFiles(ctx, trainID)
			resp.Diagnostics.AddError("Cannot upload validation file", err.Error())
			return
		}
	}

	jr := backend.FineTuningRequest{
		Model:            plan.Model.ValueString(),
		TrainingFileID:   trainID,
		ValidationFileID: validID,
		Suffix:           plan.Suffix.ValueString(),
		Hyperparameters: backend.Hyperparameters{
			NEpochs:                plan.NEpochs.ValueInt64(),
			BatchSize:              plan.BatchSize.ValueInt64(),
			LearningRateMultiplier: plan.LearningRateMultiplier.ValueFloat64(),
		},
	}
	if !plan.Seed.IsNull() {
		seed := plan.Seed.ValueInt64()
		jr.Seed = &seed
	}
	job, err := api.CreateFineTuningJob(ctx, jr)
	if err != nil {
		r.deleteFiles(ctx, trainID, validID)
		resp.Diagnostics.AddError("Cannot create fine-tuning job", err.Error())
		return
	}

	// Save state at once: the job exists and may cost money from now on.
	plan.ID = types.StringValue(job.ID)
	plan.TrainingFileID = types.StringValue(trainID)
	plan.ValidationFileID = types.StringValue(validID)
	setJobFields(&plan, job)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	timeout := time.Duration(plan.WaitTimeoutSeconds.ValueInt64()) * time.Second
	if timeout == 0 || job.Terminal() {
		r.reportFailure(job, resp)
		return
	}
	job, timedOut, err := waitJob(ctx, api, job.ID, timeout)
	if err != nil {
		// Not an error: a failed apply taints the resource, and the next
		// apply would cancel this job and start a second paid one.
		resp.Diagnostics.AddWarning("Stopped waiting for fine-tuning job "+plan.ID.ValueString(),
			"The job keeps running. A later refresh (terraform apply -refresh-only) reads its result. Cause: "+err.Error())
		return
	}
	setJobFields(&plan, job)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
	if timedOut {
		resp.Diagnostics.AddWarning("Fine-tuning job still running",
			fmt.Sprintf("Job %s has status %q after %s. It keeps running; fine_tuned_model is set by a later refresh "+
				"(terraform apply -refresh-only).", job.ID, job.Status, timeout))
		return
	}
	r.reportFailure(job, resp)
}

func (r *fineTuningJobResource) reportFailure(job *backend.FineTuningJob, resp *resource.CreateResponse) {
	if job.Status == "failed" || job.Status == "cancelled" {
		resp.Diagnostics.AddError("Fine-tuning job "+job.Status,
			fmt.Sprintf("Job %s ended with status %q: %s", job.ID, job.Status, job.ErrorMessage()))
	}
}

// waitJob polls until the job is terminal or the timeout passes.
func waitJob(ctx context.Context, api *backend.OpenAI, id string, timeout time.Duration) (*backend.FineTuningJob, bool, error) {
	deadline := time.Now().Add(timeout)
	tick := time.NewTicker(jobPollInterval)
	defer tick.Stop()
	for {
		job, err := api.GetFineTuningJob(ctx, id)
		if err != nil {
			return nil, false, err
		}
		if job == nil {
			return nil, false, fmt.Errorf("job %s no longer exists", id)
		}
		if job.Terminal() {
			return job, false, nil
		}
		if time.Now().After(deadline) {
			return job, true, nil
		}
		select {
		case <-ctx.Done():
			return nil, false, ctx.Err()
		case <-tick.C:
		}
	}
}

func setJobFields(m *fineTuningJobModel, job *backend.FineTuningJob) {
	m.Status = types.StringValue(job.Status)
	m.FineTunedModel = types.StringValue(job.FineTunedModel)
	m.TrainedTokens = types.Int64Value(job.TrainedTokens)
}

func (r *fineTuningJobResource) deleteFiles(ctx context.Context, ids ...string) {
	for _, id := range ids {
		if id != "" {
			_ = r.client.OpenAI.DeleteFile(ctx, id) // best-effort cleanup after a failed create
		}
	}
}

func (r *fineTuningJobResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state fineTuningJobModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	job, err := r.client.OpenAI.GetFineTuningJob(ctx, state.ID.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Cannot read fine-tuning job "+state.ID.ValueString(), err.Error())
		return
	}
	if job == nil {
		resp.State.RemoveResource(ctx)
		return
	}
	setJobFields(&state, job)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

// Update only changes wait_timeout_seconds; every other argument forces a new job.
func (r *fineTuningJobResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan fineTuningJobModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

// Delete cancels a running job and deletes the uploaded files.
// It never deletes the fine-tuned model.
func (r *fineTuningJobResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state fineTuningJobModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	api := r.client.OpenAI
	job, err := api.GetFineTuningJob(ctx, state.ID.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Cannot read fine-tuning job "+state.ID.ValueString(), err.Error())
		return
	}
	if job != nil && !job.Terminal() {
		if err := api.CancelFineTuningJob(ctx, job.ID); err != nil {
			resp.Diagnostics.AddError("Cannot cancel fine-tuning job "+job.ID, err.Error())
			return
		}
	}
	for _, id := range []string{state.TrainingFileID.ValueString(), state.ValidationFileID.ValueString()} {
		if id == "" {
			continue
		}
		if err := api.DeleteFile(ctx, id); err != nil {
			resp.Diagnostics.AddError("Cannot delete uploaded file "+id, err.Error())
		}
	}
}
