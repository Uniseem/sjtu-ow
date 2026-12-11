package storage

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
)

type memTransport map[string][]byte

func (m memTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	if !strings.HasPrefix(r.Header.Get("Authorization"), "AWS4-HMAC-SHA256 ") {
		return &http.Response{StatusCode: 403, Body: io.NopCloser(strings.NewReader("<Error><Code>AccessDenied</Code></Error>"))}, nil
	}
	switch r.Method {
	case http.MethodPut:
		b, _ := io.ReadAll(r.Body)
		m[r.URL.Path] = b
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(""))}, nil
	case http.MethodGet:
		return &http.Response{StatusCode: 200, Body: io.NopCloser(bytes.NewReader(m[r.URL.Path]))}, nil
	case http.MethodDelete:
		delete(m, r.URL.Path)
		return &http.Response{StatusCode: 204, Body: io.NopCloser(strings.NewReader(""))}, nil
	}
	return &http.Response{StatusCode: 405, Body: io.NopCloser(strings.NewReader(""))}, nil
}

func TestStorageValidationAndProbe(t *testing.T) {
	if _, err := New(Config{Endpoint: "http://insecure.example.com", Bucket: "b", AccessKeyID: "a", SecretAccessKey: "s"}, nil); err == nil {
		t.Fatal("expected http endpoint rejection")
	}
	store := memTransport{}
	c, err := New(Config{Endpoint: "https://s3.example.com", Bucket: "backups", AccessKeyID: "ak", SecretAccessKey: "sk", Prefix: "sjtuow"}, store)
	if err != nil {
		t.Fatal(err)
	}
	if err := c.Probe(context.Background()); err != nil || len(store) != 0 {
		t.Fatalf("probe err=%v left=%d", err, len(store))
	}
}
