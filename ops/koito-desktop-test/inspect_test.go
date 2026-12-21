package main

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const sample = `[{"ts":"2024-02-01T05:00:00.123456789+01:00","ip_addr":"192.0.2.9","platform":"private","master_metadata_track_name":"Fiction","master_metadata_album_artist_name":"Synthetic","reason_start":"clickrow","reason_end":"trackdone","ms_played":null,"skipped":false,"offline":true,"offline_timestamp":1704067200123},{"ts":"2024-02-01T04:00:00Z","ms_played":0,"episode_name":"Episode","offline_timestamp":0},{"ts":"2024-02-01T04:00:00Z","offline_timestamp":1.00e+2},{"ts":"2024-02-01T04:00:00Z","offline_timestamp":null}]`

func TestPrivacyAndIdentity(t *testing.T) {
	src := filepath.Join(t.TempDir(), "history.json")
	if err := os.WriteFile(src, []byte(sample), 0600); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	a, err := inspect(src, dir)
	if err != nil {
		t.Fatal(err)
	}
	report, _ := json.Marshal(a)
	if !a.Extra || !a.Offline || !a.Review || a.records != 4 || bytes.Contains(report, []byte("Fiction")) || bytes.Contains(report, []byte("192.0.2")) || bytes.Contains(report, []byte(digest([]byte(sample)))) {
		t.Fatal("report contract")
	}
	key := a.manifest[digest([]byte(sample))]
	data, err := os.ReadFile(filepath.Join(dir, key+".json"))
	if err != nil || digest(data) != key {
		t.Fatal("private manifest mismatch")
	}
	for _, field := range []string{"ip_addr", "192.0.2.9", "platform", "private"} {
		if bytes.Contains(data, []byte(field)) {
			t.Fatal("unexpected personal field")
		}
	}
	for _, field := range []string{"123456789+01:00", "1.00e+2", `"ms_played":null`, `"ms_played":0`, `"offline_timestamp":null`, "episode_name", "1704067200123", `"skipped":false`} {
		if !bytes.Contains(data, []byte(field)) {
			t.Fatal("lost evidence")
		}
	}
	original, _ := os.ReadFile(src)
	if string(original) != sample {
		t.Fatal("original changed")
	}
	again, err := inspect(src, t.TempDir())
	if err != nil || again.manifest[digest(original)] != key {
		t.Fatal("unstable output")
	}
}

func TestRejectAmbiguity(t *testing.T) {
	for _, raw := range []string{`[{"ts":"a","ts":"b"}]`, `[{"TS":"a"}]`, `[{"ts":"a","offline_timestamp":{"ip":"discard"}}]`, `[{"endTime":"unsupported"}]`, sample + "!", strings.Repeat(" ", 17<<20)} {
		path := filepath.Join(t.TempDir(), "input.json")
		if err := os.WriteFile(path, []byte(raw), 0600); err != nil {
			t.Fatal(err)
		}
		if _, err := inspect(path, ""); err == nil {
			t.Fatal("unsafe input accepted")
		}
	}
}

func TestZIP(t *testing.T) {
	for _, other := range []string{sample, strings.Replace(sample, "192.0.2.9", "192.0.2.8", 1)} {
		var buf bytes.Buffer
		z := zip.NewWriter(&buf)
		for name, data := range map[string]string{"a/Streaming_History_Audio_0.json": sample, "a/Streaming_History_Audio_1.json": other, "other.json": "ignored"} {
			w, err := z.Create(name)
			if err != nil {
				t.Fatal(err)
			}
			if _, err = w.Write([]byte(data)); err != nil {
				t.Fatal(err)
			}
		}
		if err := z.Close(); err != nil {
			t.Fatal(err)
		}
		path := filepath.Join(t.TempDir(), "input.zip")
		if err := os.WriteFile(path, buf.Bytes(), 0600); err != nil {
			t.Fatal(err)
		}
		a, err := inspect(path, "")
		if other == sample {
			if err != nil || !a.Repeated || a.records != 4 {
				t.Fatal("exact repeat")
			}
		} else if err != collision {
			t.Fatal("distinct originals collapsed")
		}
	}
}
