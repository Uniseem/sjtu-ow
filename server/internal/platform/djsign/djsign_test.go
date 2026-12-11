package djsign

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestDjsignGoldenAndRoundtrip(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("testdata", "golden.json"))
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
