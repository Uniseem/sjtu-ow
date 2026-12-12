package crypto

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestFernetStringsGoldenAndFiles(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("testdata", "golden.json"))
	if err != nil {
		t.Fatal(err)
	}
	var c struct {
		Key       string `json:"field_key"`
		Plaintext string `json:"plaintext"`
		Token     string `json:"token"`
	}
	if err := json.Unmarshal(raw, &c); err != nil {
		t.Fatal(err)
	}
	if got, err := Decrypt(c.Key, c.Token); err != nil || got != c.Plaintext {
		t.Fatalf("golden got=%q want=%q err=%v", got, c.Plaintext, err)
	}
	enc, err := Encrypt("secret-key", "hello 交大")
	if err != nil {
		t.Fatal(err)
	}
	if dec, err := Decrypt("secret-key", enc); err != nil || dec != "hello 交大" {
		t.Fatalf("dec=%q err=%v", dec, err)
	}
	dir := t.TempDir()
	src, ef, df := filepath.Join(dir, "a.bin"), filepath.Join(dir, "a.enc"), filepath.Join(dir, "a.dec")
	_ = os.WriteFile(src, []byte("backup payload 1234567890"), 0600)
	if err := EncryptFile(context.Background(), "backup-key", src, ef); err != nil {
		t.Fatal(err)
	}
	if err := DecryptFile(context.Background(), "backup-key", ef, df); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(df); string(b) != "backup payload 1234567890" {
		t.Fatalf("file roundtrip=%q", string(b))
	}
}

func TestDjsignGoldenAndRoundtrip(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("testdata", "djsign_golden.json"))
	if err != nil {
		t.Fatal(err)
	}
	var g struct {
		Key   string `json:"key"`
		Cases []struct {
			Kind   string `json:"kind"`
			Salt   string `json:"salt"`
			Signed string `json:"signed"`
		} `json:"cases"`
	}
	if err := json.Unmarshal(raw, &g); err == nil && g.Key != "" {
		for _, c := range g.Cases {
			var out any
			if c.Kind == "dumps" {
				err = Loads(g.Key, c.Salt, c.Signed, &out)
			} else {
				err = UnsignObject(g.Key, c.Salt, c.Signed, &out)
			}
			if err != nil {
				t.Fatalf("golden %+v err=%v", c, err)
			}
		}
	}
	tok, err := Dumps("k", "s", int64(42))
	if err != nil {
		t.Fatal(err)
	}
	var v int64
	if err := Loads("k", "s", tok, &v); err != nil || v != 42 {
		t.Fatalf("v=%d err=%v", v, err)
	}
}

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
	if _, err := NewStorage(StorageConfig{Endpoint: "http://insecure.example.com", Bucket: "b", AccessKeyID: "a", SecretAccessKey: "s"}, nil); err == nil {
		t.Fatal("expected http endpoint rejection")
	}
	store := memTransport{}
	c, err := NewStorage(StorageConfig{Endpoint: "https://s3.example.com", Bucket: "backups", AccessKeyID: "ak", SecretAccessKey: "sk", Prefix: "sjtuow"}, store)
	if err != nil {
		t.Fatal(err)
	}
	if err := c.Probe(context.Background()); err != nil || len(store) != 0 {
		t.Fatalf("probe err=%v left=%d", err, len(store))
	}
}
