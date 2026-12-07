package backend

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
)

func TestNormalizeModelName(t *testing.T) {
	for in, want := range map[string]string{
		"llama3.2":                    "llama3.2:latest",
		"llama3.2:1b":                 "llama3.2:1b",
		"registry.local:5000/m":       "registry.local:5000/m:latest",
		"registry.local:5000/m:v1":    "registry.local:5000/m:v1",
		"hf.co/org/model-GGUF:Q4_K_M": "hf.co/org/model-GGUF:Q4_K_M",
	} {
		if got := NormalizeModelName(in); got != want {
			t.Errorf("NormalizeModelName(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestNewDocker(t *testing.T) {
	tests := []struct {
		host        string
		wantErr     bool
		publishHost string
	}{
		{"unix:///var/run/docker.sock", false, "localhost"},
		{"tcp://10.0.0.5:2375", false, "10.0.0.5"},
		{"tcp://10.0.0.5", true, ""},
		{"unix://", true, ""},
		{"ssh://user@host", true, ""},
		{"npipe:////./pipe/docker_engine", true, ""},
	}
	for _, tt := range tests {
		t.Run(tt.host, func(t *testing.T) {
			d, err := NewDocker(tt.host)
			if (err != nil) != tt.wantErr {
				t.Fatalf("err = %v, wantErr %v", err, tt.wantErr)
			}
			if err == nil && d.PublishHost != tt.publishHost {
				t.Errorf("PublishHost = %q, want %q", d.PublishHost, tt.publishHost)
			}
		})
	}
}

// An untagged image must be pulled as :latest; an empty tag pulls every tag.
func TestEnsureImagePullsOneTag(t *testing.T) {
	var pulled []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			http.NotFound(w, r)
			return
		}
		pulled = append(pulled, r.URL.Query().Get("fromImage")+"|tag="+r.URL.Query().Get("tag"))
		fmt.Fprintln(w, `{"status":"done"}`)
	}))
	defer srv.Close()
	d, err := NewDocker(strings.Replace(srv.URL, "http://", "tcp://", 1))
	if err != nil {
		t.Fatal(err)
	}
	for _, img := range []string{"vllm/vllm-openai", "vllm/vllm-openai:v0.9.0", "localhost:5000/vllm", "vllm/vllm-openai@sha256:abc"} {
		if err := d.EnsureImage(context.Background(), img); err != nil {
			t.Fatal(err)
		}
	}
	want := []string{
		"vllm/vllm-openai:latest|tag=",
		"vllm/vllm-openai:v0.9.0|tag=",
		"localhost:5000/vllm:latest|tag=",
		"vllm/vllm-openai@sha256:abc|tag=",
	}
	if !slices.Equal(pulled, want) {
		t.Errorf("pulled %v, want %v", pulled, want)
	}
}
