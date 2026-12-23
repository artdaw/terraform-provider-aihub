package backend

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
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

func TestListModelsPricing(t *testing.T) {
	str := func(s string) *string { return &s }
	tests := []struct {
		name, pricing string
		want          *Pricing
	}{
		{"strings keep every digit", `{"prompt":"0.00000200","completion":"0.000010000000000000000001"}`, &Pricing{str("0.00000200"), str("0.000010000000000000000001")}},
		{"numbers keep their text", `{"prompt":0.0000020,"completion":1e-05}`, &Pricing{str("0.0000020"), str("1e-05")}},
		{"free is not null", `{"prompt":"0","completion":0}`, &Pricing{str("0"), str("0")}},
		{"one price", `{"prompt":"0.1","completion":null}`, &Pricing{str("0.1"), nil}},
		{"null", `null`, nil},
		{"empty", `{}`, nil},
		{"other keys and units", `{"hourly":0,"input":0.3,"output":0.3}`, nil},
		{"not an object", `"free"`, nil},
		{"unusable values", `{"prompt":"","completion":[1]}`, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				fmt.Fprintf(w, `{"data":[{"id":"m","pricing":%s}]}`, tt.pricing)
			}))
			defer srv.Close()
			models, err := (&OpenAI{BaseURL: srv.URL, HTTP: srv.Client()}).ListModels(context.Background())
			if err != nil || len(models) != 1 {
				t.Fatalf("got %v, %v", models, err)
			}
			if got := models[0].Pricing; !reflect.DeepEqual(got, tt.want) {
				t.Errorf("Pricing = %+v, want %+v", got, tt.want)
			}
		})
	}
}
