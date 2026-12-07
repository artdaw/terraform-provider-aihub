// Package backend holds one client per backend API: OpenAI-compatible,
// Ollama native, and Docker Engine.
package backend

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
)

const maxResponseBytes = 10 << 20

// StatusError is a non-2xx HTTP response.
type StatusError struct {
	Method, URL string
	Code        int
	Body        string
}

func (e *StatusError) Error() string {
	return fmt.Sprintf("%s %s: HTTP %d: %s", e.Method, e.URL, e.Code, e.Body)
}

// IsNotFound reports whether err is an HTTP 404 response.
func IsNotFound(err error) bool {
	var se *StatusError
	return errors.As(err, &se) && se.Code == http.StatusNotFound
}

// send performs the request and returns the response for 2xx codes.
// The caller must close the body. Other codes return a *StatusError.
func send(ctx context.Context, hc *http.Client, method, url string, hdr http.Header, in any) (*http.Response, error) {
	if in == nil {
		return sendBody(ctx, hc, method, url, hdr, nil, "")
	}
	b, err := json.Marshal(in)
	if err != nil {
		return nil, err
	}
	return sendBody(ctx, hc, method, url, hdr, bytes.NewReader(b), "application/json")
}

// sendBody is send with a raw body and content type (empty for no body).
func sendBody(ctx context.Context, hc *http.Client, method, url string, hdr http.Header, body io.Reader, contentType string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, method, url, body)
	if err != nil {
		return nil, err
	}
	if s, ok := body.(sizedReader); ok {
		req.ContentLength = s.n
	}
	for k, v := range hdr {
		req.Header[k] = v
	}
	req.Header.Set("Accept", "application/json")
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}

	res, err := hc.Do(req)
	if err != nil {
		return nil, fmt.Errorf("%s %s: %w", method, url, err)
	}
	if res.StatusCode >= 200 && res.StatusCode <= 299 {
		return res, nil
	}
	defer res.Body.Close()
	snippet, _ := io.ReadAll(io.LimitReader(res.Body, 512))
	return nil, &StatusError{Method: method, URL: url, Code: res.StatusCode, Body: string(snippet)}
}

// sizedReader is a body with a known length, sent as Content-Length.
type sizedReader struct {
	io.Reader
	n int64
}

// doJSON sends the request and decodes a JSON response into out (if not nil).
func doJSON(ctx context.Context, hc *http.Client, method, url string, hdr http.Header, in, out any) error {
	res, err := send(ctx, hc, method, url, hdr, in)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if out == nil {
		_, _ = io.Copy(io.Discard, io.LimitReader(res.Body, maxResponseBytes))
		return nil
	}
	if err := json.NewDecoder(io.LimitReader(res.Body, maxResponseBytes)).Decode(out); err != nil {
		return fmt.Errorf("%s %s: decoding response: %w", method, url, err)
	}
	return nil
}

// streamLine is one line of an Ollama or Docker progress stream.
type streamLine struct {
	Status string `json:"status"`
	Error  string `json:"error"`
}

// doStream sends the request, reads a newline-delimited JSON progress stream,
// and returns the last status. A line with "error" fails the call.
func doStream(ctx context.Context, hc *http.Client, method, url string, in any) (string, error) {
	res, err := send(ctx, hc, method, url, nil, in)
	if err != nil {
		return "", err
	}
	defer res.Body.Close()

	var last string
	sc := bufio.NewScanner(res.Body)
	sc.Buffer(make([]byte, 64<<10), 1<<20)
	for sc.Scan() {
		if len(bytes.TrimSpace(sc.Bytes())) == 0 {
			continue
		}
		var l streamLine
		if err := json.Unmarshal(sc.Bytes(), &l); err != nil {
			return "", fmt.Errorf("%s %s: decoding stream: %w", method, url, err)
		}
		if l.Error != "" {
			return "", fmt.Errorf("%s %s: %s", method, url, l.Error)
		}
		if l.Status != "" {
			last = l.Status
		}
	}
	if err := sc.Err(); err != nil {
		return "", fmt.Errorf("%s %s: reading stream: %w", method, url, err)
	}
	return last, nil
}

// decodeLimited decodes a JSON response body, read up to maxResponseBytes.
func decodeLimited(res *http.Response, out any) error {
	return json.NewDecoder(io.LimitReader(res.Body, maxResponseBytes)).Decode(out)
}
