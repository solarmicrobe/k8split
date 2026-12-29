package main

import (
	"io"
	"path/filepath"
	"strings"
	"testing"
)

func FuzzManifestFilename(f *testing.F) {
	f.Add("Service", "demo")
	f.Add("../kind", "name")
	f.Add("Secret", "a\\b")
	f.Add("ConfigMap", "")
	f.Fuzz(func(t *testing.T, kind, name string) {
		data := map[string]any{"kind": kind, "metadata": map[string]any{"name": name}}
		names := make(map[string]int)
		first, err := manifestFilename(data, names)
		if err != nil {
			return
		}
		if filepath.Base(first) != first || strings.ContainsAny(first, "/\\:\x00") || !strings.HasSuffix(first, ".yaml") {
			t.Fatalf("unsafe filename %q", first)
		}
		second, err := manifestFilename(data, names)
		if err != nil || second == first {
			t.Fatalf("duplicate filename %q, %q: %v", first, second, err)
		}
	})
}

func FuzzSplit(f *testing.F) {
	f.Add(service)
	f.Add(service + "---\n" + service)
	f.Add("kind: [")
	f.Add("a: &ref [*ref]")
	f.Fuzz(func(t *testing.T, input string) {
		if len(input) > 4096 {
			t.Skip()
		}
		// Invalid documents may return errors. No input should panic.
		_ = split(strings.NewReader(input), t.TempDir(), io.Discard)
	})
}
