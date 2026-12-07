package provider

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

type fakeJob struct {
	status string
	steps  []string // statuses returned by later GETs, in order
}

type upload struct{ purpose, filename, content string }

// fakeFineTuning is an in-memory subset of the OpenAI files and fine-tuning API.
type fakeFineTuning struct {
	mu           sync.Mutex
	mode         string // succeed, fail, or stuck
	files        map[string]bool
	uploads      []upload
	deletedFiles []string
	jobs         map[string]*fakeJob
	jobBodies    []map[string]any
	cancels      int
	modelDeletes int
	failNextGet  bool // answer the next job GET with 502
	srv          *httptest.Server
}

func newFakeFineTuning(t *testing.T, mode string) *fakeFineTuning {
	t.Helper()
	old := jobPollInterval
	jobPollInterval = 10 * time.Millisecond
	t.Cleanup(func() { jobPollInterval = old })

	f := &fakeFineTuning{mode: mode, files: map[string]bool{}, jobs: map[string]*fakeJob{}}
	f.srv = httptest.NewServer(http.HandlerFunc(f.serve))
	t.Cleanup(f.srv.Close)
	return f
}

func (f *fakeFineTuning) serve(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if r.Header.Get("Authorization") != "Bearer k" {
		http.Error(w, `{"error":{"message":"bad key"}}`, http.StatusUnauthorized)
		return
	}
	p := strings.TrimPrefix(r.URL.Path, "/v1")
	switch {
	case r.Method == http.MethodPost && p == "/files":
		if r.ContentLength <= 0 { // some servers reject chunked uploads
			http.Error(w, `{"error":{"message":"length required"}}`, http.StatusLengthRequired)
			return
		}
		file, hdr, err := r.FormFile("file")
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		b, _ := io.ReadAll(file)
		id := fmt.Sprintf("file-%d", len(f.uploads)+1)
		f.uploads = append(f.uploads, upload{r.FormValue("purpose"), hdr.Filename, string(b)})
		f.files[id] = true
		fmt.Fprintf(w, `{"id":%q,"object":"file"}`, id)
	case r.Method == http.MethodDelete && strings.HasPrefix(p, "/files/"):
		id := strings.TrimPrefix(p, "/files/")
		if !f.files[id] {
			http.Error(w, `{"error":{"message":"no such file"}}`, http.StatusNotFound)
			return
		}
		delete(f.files, id)
		f.deletedFiles = append(f.deletedFiles, id)
		fmt.Fprintf(w, `{"id":%q,"deleted":true}`, id)
	case r.Method == http.MethodPost && p == "/fine_tuning/jobs":
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		f.jobBodies = append(f.jobBodies, body)
		id := fmt.Sprintf("ftjob-%d", len(f.jobBodies))
		j := &fakeJob{status: "validating_files"}
		switch f.mode {
		case "succeed":
			j.steps = []string{"running", "succeeded"}
		case "fail":
			j.steps = []string{"running", "failed"}
		case "stuck":
			j.steps = []string{"running"}
		}
		f.jobs[id] = j
		f.writeJob(w, id, j)
	case r.Method == http.MethodGet && strings.HasPrefix(p, "/fine_tuning/jobs/"):
		id := strings.TrimPrefix(p, "/fine_tuning/jobs/")
		j := f.jobs[id]
		if j == nil {
			http.Error(w, `{"error":{"message":"no such job"}}`, http.StatusNotFound)
			return
		}
		if f.failNextGet {
			f.failNextGet = false
			http.Error(w, `{"error":{"message":"bad gateway"}}`, http.StatusBadGateway)
			return
		}
		if len(j.steps) > 0 && j.status != "cancelled" {
			j.status, j.steps = j.steps[0], j.steps[1:]
		}
		f.writeJob(w, id, j)
	case r.Method == http.MethodPost && strings.HasSuffix(p, "/cancel"):
		id := strings.TrimSuffix(strings.TrimPrefix(p, "/fine_tuning/jobs/"), "/cancel")
		f.jobs[id].status = "cancelled"
		f.cancels++
		f.writeJob(w, id, f.jobs[id])
	case r.Method == http.MethodDelete && strings.HasPrefix(p, "/models/"):
		f.modelDeletes++
		fmt.Fprint(w, `{"deleted":true}`)
	default:
		http.NotFound(w, r)
	}
}

func (f *fakeFineTuning) writeJob(w http.ResponseWriter, id string, j *fakeJob) {
	out := map[string]any{"id": id, "status": j.status, "fine_tuned_model": nil, "trained_tokens": nil, "error": nil}
	switch j.status {
	case "succeeded":
		out["fine_tuned_model"] = "ft:gpt-4o-mini:org:review:" + id
		out["trained_tokens"] = 1234
	case "failed":
		out["error"] = map[string]string{"code": "invalid_training_file", "message": "line 2 is not valid JSON"}
	}
	_ = json.NewEncoder(w).Encode(out)
}

func (f *fakeFineTuning) snapshot() (uploads []upload, deleted []string, cancels, modelDeletes, jobs int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]upload(nil), f.uploads...), append([]string(nil), f.deletedFiles...), f.cancels, f.modelDeletes, len(f.jobBodies)
}

func trainingFile(t *testing.T, content string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "train.jsonl")
	if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

func ftConfig(url, file, extra string) string {
	return fmt.Sprintf(`
provider "aihub" {
  base_url = "%s/v1"
  api_key  = "k"
}

resource "aihub_fine_tuning_job" "j" {
  model         = "gpt-4o-mini-2024-07-18"
  training_file = %q
%s
}
`, url, file, extra)
}

const trainData = `{"messages":[{"role":"user","content":"hi"},{"role":"assistant","content":"hello"}]}` + "\n"

func TestAccFineTuningJob_succeedsAndKeepsModelOnDestroy(t *testing.T) {
	f := newFakeFineTuning(t, "succeed")
	file := trainingFile(t, trainData)
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy: func(*terraform.State) error {
			_, deleted, cancels, modelDeletes, _ := f.snapshot()
			if len(deleted) != 1 || deleted[0] != "file-1" || cancels != 0 || modelDeletes != 0 {
				return fmt.Errorf("destroy: deleted files %v, cancels %d, model deletes %d; want [file-1], 0, 0",
					deleted, cancels, modelDeletes)
			}
			return nil
		},
		Steps: []resource.TestStep{{
			Config: ftConfig(f.srv.URL, file, `
  suffix   = "review"
  seed     = 7
  n_epochs = 3`),
			Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckResourceAttr("aihub_fine_tuning_job.j", "id", "ftjob-1"),
				resource.TestCheckResourceAttr("aihub_fine_tuning_job.j", "status", "succeeded"),
				resource.TestCheckResourceAttr("aihub_fine_tuning_job.j", "fine_tuned_model", "ft:gpt-4o-mini:org:review:ftjob-1"),
				resource.TestCheckResourceAttr("aihub_fine_tuning_job.j", "trained_tokens", "1234"),
				resource.TestCheckResourceAttr("aihub_fine_tuning_job.j", "training_file_id", "file-1"),
				resource.TestCheckResourceAttr("aihub_fine_tuning_job.j", "validation_file_id", ""),
				func(*terraform.State) error {
					uploads, _, _, _, _ := f.snapshot()
					if len(uploads) != 1 || uploads[0] != (upload{"fine-tune", "train.jsonl", trainData}) {
						return fmt.Errorf("uploads = %+v", uploads)
					}
					f.mu.Lock()
					defer f.mu.Unlock()
					b, _ := json.Marshal(f.jobBodies[0])
					want := `{"method":{"supervised":{"hyperparameters":{"n_epochs":3}},"type":"supervised"},` +
						`"model":"gpt-4o-mini-2024-07-18","seed":7,"suffix":"review","training_file":"file-1"}`
					if string(b) != want {
						return fmt.Errorf("job body = %s, want %s", b, want)
					}
					return nil
				},
			),
		}},
	})
}

func TestAccFineTuningJob_failedJobFailsApply(t *testing.T) {
	f := newFakeFineTuning(t, "fail")
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{{
			Config:      ftConfig(f.srv.URL, trainingFile(t, trainData), ""),
			ExpectError: regexp.MustCompile(`(?s)Fine-tuning job failed.*line 2 is not\s+valid JSON`),
		}},
	})
}

func TestAccFineTuningJob_noWaitThenDestroyCancels(t *testing.T) {
	f := newFakeFineTuning(t, "stuck")
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy: func(*terraform.State) error {
			if _, _, cancels, _, _ := f.snapshot(); cancels != 1 {
				return fmt.Errorf("cancels = %d, want 1", cancels)
			}
			return nil
		},
		Steps: []resource.TestStep{{
			Config: ftConfig(f.srv.URL, trainingFile(t, trainData), `  wait_timeout_seconds = 0`),
			Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckResourceAttr("aihub_fine_tuning_job.j", "fine_tuned_model", ""),
				// The apply returned at once, with the status of the new job.
				resource.TestCheckResourceAttr("aihub_fine_tuning_job.j", "status", "validating_files"),
			),
		}},
	})
}

func TestAccFineTuningJob_timeoutWarnsAndKeepsJob(t *testing.T) {
	f := newFakeFineTuning(t, "stuck")
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{{
			Config: ftConfig(f.srv.URL, trainingFile(t, trainData), `  wait_timeout_seconds = 1`),
			Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckResourceAttr("aihub_fine_tuning_job.j", "status", "running"),
				resource.TestCheckResourceAttr("aihub_fine_tuning_job.j", "fine_tuned_model", ""),
				func(*terraform.State) error {
					if _, _, _, _, jobs := f.snapshot(); jobs != 1 {
						return fmt.Errorf("jobs created = %d, want 1", jobs)
					}
					return nil
				},
			),
		}},
	})
}

func TestAccFineTuningJob_changedFileContentReplaces(t *testing.T) {
	f := newFakeFineTuning(t, "succeed")
	file := trainingFile(t, trainData)
	cfg := ftConfig(f.srv.URL, file, "")
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{Config: cfg},
			{
				PreConfig: func() {
					if err := os.WriteFile(file, []byte(trainData+trainData), 0o600); err != nil {
						t.Fatal(err)
					}
				},
				Config: cfg,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("aihub_fine_tuning_job.j", plancheck.ResourceActionDestroyBeforeCreate),
					},
				},
				Check: resource.TestCheckResourceAttr("aihub_fine_tuning_job.j", "id", "ftjob-2"),
			},
		},
	})
}

func TestAccFineTuningJob_missingFileFailsPlan(t *testing.T) {
	f := newFakeFineTuning(t, "succeed")
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{{
			Config:      ftConfig(f.srv.URL, filepath.Join(t.TempDir(), "missing.jsonl"), ""),
			PlanOnly:    true,
			ExpectError: regexp.MustCompile(`Cannot read training data`),
		}, {
			Config: ftConfig(f.srv.URL, trainingFile(t, trainData),
				fmt.Sprintf("  validation_file = %q", filepath.Join(t.TempDir(), "missing.jsonl"))),
			PlanOnly:    true,
			ExpectError: regexp.MustCompile(`Cannot read validation data`),
		}},
	})
}

// A poll error after the job exists must not fail the apply: a failed apply
// taints the resource, and the next apply would start a second paid job.
func TestAccFineTuningJob_pollErrorWarnsAndKeepsJob(t *testing.T) {
	f := newFakeFineTuning(t, "succeed")
	f.failNextGet = true
	cfg := ftConfig(f.srv.URL, trainingFile(t, trainData), "")
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: cfg,
				Check:  resource.TestCheckResourceAttr("aihub_fine_tuning_job.j", "status", "validating_files"),
			},
			{
				// The refresh catches up; the plan is empty: no new job.
				Config:   cfg,
				PlanOnly: true,
			},
			{
				Config: cfg,
				Check: func(*terraform.State) error {
					if _, _, cancels, _, jobs := f.snapshot(); jobs != 1 || cancels != 0 {
						return fmt.Errorf("jobs = %d, cancels = %d; want 1, 0", jobs, cancels)
					}
					return nil
				},
			},
		},
	})
}

// Moving data between the training and validation files is a content change.
func TestHashFilesSeparatesFiles(t *testing.T) {
	dir := t.TempDir()
	write := func(name, content string) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		return p
	}
	hash := func(train, valid string) string {
		var diags diag.Diagnostics
		sum, ok := planHash(fineTuningJobModel{TrainingFile: types.StringValue(train), ValidationFile: types.StringValue(valid)}, &diags)
		if !ok {
			t.Fatal(diags)
		}
		return sum
	}
	a := hash(write("t1", "ab"), write("v1", "c"))
	b := hash(write("t2", "a"), write("v2", "bc"))
	if a == b {
		t.Fatalf("hash is the same after moving data between files: %s", a)
	}
}
