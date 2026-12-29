package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
	"testing/iotest"

	"go.yaml.in/yaml/v4"
)

func TestDefaultOutputDirectory(t *testing.T) {
	t.Chdir(t.TempDir())
	if err := runCLI(nil, strings.NewReader(service), io.Discard, io.Discard); err != nil {
		t.Fatal(err)
	}
	if got := readFile(t, "service-demo.yaml"); !strings.Contains(got, "name: demo") {
		t.Fatalf("unexpected manifest in working directory: %s", got)
	}
}

func TestPipe(t *testing.T) {
	dir := t.TempDir()
	reader, writer, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	defer writer.Close()
	if _, err := io.WriteString(writer, service+"---\ninvalid: ["); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	err = runCLI([]string{"-o", dir}, reader, io.Discard, io.Discard)
	if err == nil || !strings.Contains(err.Error(), "document 2") {
		t.Fatalf("expected error on second document, got %v", err)
	}
	info, err := os.Stat(filepath.Join(dir, "service-demo.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" && info.Mode().Perm()&0077 != 0 {
		t.Errorf("expected owner-only output, got %v", info.Mode())
	}
}

func TestInputFailures(t *testing.T) {
	dir := t.TempDir()
	file, err := os.CreateTemp(dir, "input")
	if err != nil {
		t.Fatal(err)
	}
	file.Close()
	if err := runCLI([]string{"-o", dir}, file, io.Discard, io.Discard); !errors.Is(err, os.ErrClosed) {
		t.Fatalf("expected closed stdin error, got %v", err)
	}
	input := io.MultiReader(strings.NewReader(service), iotest.ErrReader(errors.New("interrupted input")))
	if err := split(input, dir, io.Discard); err == nil || !strings.Contains(err.Error(), "interrupted input") {
		t.Fatalf("expected read failure, got %v", err)
	}
}

func TestMissingTempDirectory(t *testing.T) {
	path := filepath.Join(t.TempDir(), "missing", "out.yaml")
	if err := writeManifest(path, &yaml.Node{}); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("expected missing directory error, got %v", err)
	}
}

func TestEmptyStream(t *testing.T) {
	for _, input := range []string{"", "# comment only\n", "---\n# empty\n---\n"} {
		dir := t.TempDir()
		if err := run(input, dir); err != nil {
			t.Fatal(err)
		}
		if files, err := os.ReadDir(dir); err != nil || len(files) != 0 {
			t.Fatalf("expected no output, got %v, %v", files, err)
		}
	}
}

func TestRoundTrip(t *testing.T) {
	const input = `apiVersion: v1
kind: ConfigMap
metadata:
  name: example
  labels: &labels
    build: "001"
  annotations:
    <<: *labels
    enabled: "true"
data:
  config.yaml: |
    retries: 3
    ---
    enabled: false
`
	dir := t.TempDir()
	if err := run(strings.ReplaceAll(input, "\n", "\r\n"), dir); err != nil {
		t.Fatal(err)
	}
	output := readFile(t, filepath.Join(dir, "configmap-example.yaml"))
	var before, after map[string]any
	if err := yaml.Load([]byte(input), &before); err != nil {
		t.Fatal(err)
	}
	if err := yaml.Load([]byte(output), &after); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(before, after) {
		t.Fatalf("changed manifest: before=%#v after=%#v", before, after)
	}
}

func TestManyNamespaces(t *testing.T) {
	dir := t.TempDir()
	var input strings.Builder
	const count = 128
	for i := 0; i < count; i++ {
		fmt.Fprintf(&input, "---\nkind: Service\nmetadata: {name: demo, namespace: ns-%d}\n", i)
	}
	if err := run(input.String(), dir); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < count; i++ {
		name := "service-demo.yaml"
		if i > 0 {
			name = fmt.Sprintf("service-demo_%d.yaml", i)
		}
		got := readFile(t, filepath.Join(dir, name))
		var resource struct {
			Metadata struct{ Namespace string }
		}
		if err := yaml.Load([]byte(got), &resource); err != nil {
			t.Fatal(err)
		}
		if resource.Metadata.Namespace != fmt.Sprintf("ns-%d", i) {
			t.Fatalf("wrong namespace in %s: %s", name, got)
		}
	}
}
