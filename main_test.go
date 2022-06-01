package main

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const service = "kind: Service\nmetadata: {name: demo}\n"

func run(input, dir string, args ...string) error {
	cmd := newCommand()
	cmd.SetIn(strings.NewReader(input))
	cmd.SetOut(io.Discard)
	cmd.SetErr(io.Discard)
	cmd.SetArgs(append([]string{"-o", dir}, args...))
	return cmd.Execute()
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestInputSources(t *testing.T) {
	root := t.TempDir()
	file := filepath.Join(root, "in.yaml")
	if err := os.WriteFile(file, []byte(service), 0600); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		source string
		input  string
		args   []string
	}{
		{"stdin", service, nil},
		{"dash", service, []string{"-"}},
		{"file", "invalid: [", []string{file}},
	} {
		t.Run(tc.source, func(t *testing.T) {
			dir := filepath.Join(root, tc.source, "nested")
			if err := run(tc.input, dir, tc.args...); err != nil {
				t.Fatal(err)
			}
			got := readFile(t, filepath.Join(dir, "service-demo.yaml"))
			if !strings.Contains(got, "name: demo") || !strings.Contains(got, "kind: Service") {
				t.Fatalf("unexpected manifest: %s", got)
			}
		})
	}
}

func TestMultipleDocuments(t *testing.T) {
	dir := t.TempDir()
	input := "---\n---\n" + service + "---\n" + strings.ToLower(service) + "---\n" + service + "---\n"
	if err := run(input, dir); err != nil {
		t.Fatal(err)
	}
	files, err := os.ReadDir(dir)
	if err != nil || len(files) != 3 {
		t.Fatalf("expected three files, got %v, %v", files, err)
	}
	for _, suffix := range []string{"", "_1", "_2"} {
		readFile(t, filepath.Join(dir, "service-demo"+suffix+".yaml"))
	}
}

func TestErrors(t *testing.T) {
	dir := t.TempDir()
	for _, tc := range []struct{ input, want string }{
		{"metadata: {name: demo}", "kind"},
		{"kind: Service", "metadata.name"},
		{"kind: Service\nmetadata: {name: ''}", "metadata.name"},
		{"kind: ../Service\nmetadata: {name: demo}", "unsafe"},
		{"kind: Service\nmetadata: {name: 'a\\b'}", "unsafe"},
		{service + "---\n---\ninvalid: [", "document 3"},
	} {
		if err := run(tc.input, dir); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("for %q expected %q, got %v", tc.input, tc.want, err)
		}
	}
	path := filepath.Join(dir, "service-demo.yaml")
	readFile(t, path) // A later parse error leaves earlier output intact.
	if run(service, path) == nil {
		t.Error("accepted a regular file as output directory")
	}
	if run(service, dir, path, path) == nil {
		t.Error("accepted multiple input files")
	}
	if run(service, dir, filepath.Join(dir, "missing")) == nil {
		t.Error("accepted missing input file")
	}
}

func TestReplaceOutput(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "target")
	if err := os.WriteFile(target, []byte("original"), 0600); err != nil {
		t.Fatal(err)
	}
	output := filepath.Join(dir, "service-demo.yaml")
	if err := os.Symlink(target, output); err != nil {
		t.Skip(err)
	}
	for _, input := range []string{service, service + "extra: updated\n"} {
		if err := run(input, dir); err != nil {
			t.Fatal(err)
		}
	}
	if readFile(t, target) != "original" || !strings.Contains(readFile(t, output), "extra: updated") {
		t.Fatal("expected replacement of output only")
	}
}
