package crypto

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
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
