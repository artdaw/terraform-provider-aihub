package backend

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
)

// FineTuningJob is the subset of an OpenAI fine-tuning job this provider reads.
type FineTuningJob struct {
	ID             string `json:"id"`
	Status         string `json:"status"`
	FineTunedModel string `json:"fine_tuned_model"`
	TrainedTokens  int64  `json:"trained_tokens"`
	Error          *struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
}

// Terminal reports whether the job will not change any more.
func (j *FineTuningJob) Terminal() bool {
	return j.Status == "succeeded" || j.Status == "failed" || j.Status == "cancelled"
}

// ErrorMessage returns the job error, or "" if there is none.
func (j *FineTuningJob) ErrorMessage() string {
	if j.Error == nil {
		return ""
	}
	return j.Error.Message
}

// Hyperparameters for supervised fine-tuning. Zero values are not sent.
type Hyperparameters struct {
	NEpochs                int64   `json:"n_epochs,omitempty"`
	BatchSize              int64   `json:"batch_size,omitempty"`
	LearningRateMultiplier float64 `json:"learning_rate_multiplier,omitempty"`
}

// FineTuningRequest is the body of POST /fine_tuning/jobs.
type FineTuningRequest struct {
	Model            string
	TrainingFileID   string
	ValidationFileID string
	Suffix           string
	Seed             *int64
	Hyperparameters  Hyperparameters
}

// UploadFile streams a local file to POST /files and returns the file ID.
func (c *OpenAI) UploadFile(ctx context.Context, path, purpose string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return "", err
	}

	// Build the multipart head and tail in memory and stream the file
	// between them, so the request has an exact Content-Length.
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	if err := mw.WriteField("purpose", purpose); err != nil {
		return "", err
	}
	if _, err := mw.CreateFormFile("file", filepath.Base(path)); err != nil {
		return "", err
	}
	head := bytes.Clone(buf.Bytes())
	buf.Reset()
	if err := mw.Close(); err != nil {
		return "", err
	}
	tail := buf.Bytes()
	body := sizedReader{
		Reader: io.MultiReader(bytes.NewReader(head), io.LimitReader(f, info.Size()), bytes.NewReader(tail)),
		n:      int64(len(head)) + info.Size() + int64(len(tail)),
	}

	// Uploads can be large: no client timeout; the context cancels.
	hc := *c.HTTP
	hc.Timeout = 0
	res, err := sendBody(ctx, &hc, http.MethodPost, c.BaseURL+"/files", c.header(), body, mw.FormDataContentType())
	if err != nil {
		return "", fmt.Errorf("uploading %s: %w", path, err)
	}
	defer res.Body.Close()
	var out struct {
		ID string `json:"id"`
	}
	if err := decodeLimited(res, &out); err != nil || out.ID == "" {
		return "", fmt.Errorf("uploading %s: no file id in response: %v", path, err)
	}
	return out.ID, nil
}

// DeleteFile deletes an uploaded file. A missing file is not an error.
func (c *OpenAI) DeleteFile(ctx context.Context, id string) error {
	err := doJSON(ctx, c.HTTP, http.MethodDelete, c.BaseURL+"/files/"+url.PathEscape(id), c.header(), nil, nil)
	if IsNotFound(err) {
		return nil
	}
	return err
}

// CreateFineTuningJob starts a supervised fine-tuning job.
func (c *OpenAI) CreateFineTuningJob(ctx context.Context, r FineTuningRequest) (*FineTuningJob, error) {
	body := map[string]any{"model": r.Model, "training_file": r.TrainingFileID}
	if r.ValidationFileID != "" {
		body["validation_file"] = r.ValidationFileID
	}
	if r.Suffix != "" {
		body["suffix"] = r.Suffix
	}
	if r.Seed != nil {
		body["seed"] = *r.Seed
	}
	if r.Hyperparameters != (Hyperparameters{}) {
		body["method"] = map[string]any{
			"type":       "supervised",
			"supervised": map[string]any{"hyperparameters": r.Hyperparameters},
		}
	}
	var job FineTuningJob
	if err := doJSON(ctx, c.HTTP, http.MethodPost, c.BaseURL+"/fine_tuning/jobs", c.header(), body, &job); err != nil {
		return nil, err
	}
	return &job, nil
}

// GetFineTuningJob returns the job, or nil if it does not exist.
func (c *OpenAI) GetFineTuningJob(ctx context.Context, id string) (*FineTuningJob, error) {
	var job FineTuningJob
	err := doJSON(ctx, c.HTTP, http.MethodGet, c.BaseURL+"/fine_tuning/jobs/"+url.PathEscape(id), c.header(), nil, &job)
	if IsNotFound(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &job, nil
}

// CancelFineTuningJob cancels a running job.
func (c *OpenAI) CancelFineTuningJob(ctx context.Context, id string) error {
	return doJSON(ctx, c.HTTP, http.MethodPost, c.BaseURL+"/fine_tuning/jobs/"+url.PathEscape(id)+"/cancel", c.header(), nil, nil)
}
