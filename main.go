package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/spf13/pflag"
	"go.yaml.in/yaml/v4"
)

func main() {
	if err := runCLI(os.Args[1:], os.Stdin, os.Stdout, os.Stderr); err != nil {
		fmt.Fprintln(os.Stderr, "Error:", err)
		os.Exit(1)
	}
}

func runCLI(args []string, stdin io.Reader, stdout, stderr io.Writer) error {
	flags := pflag.NewFlagSet("k8split", pflag.ContinueOnError)
	outDir := flags.StringP("outdir", "o", ".", "Directory for split manifests")
	help := flags.BoolP("help", "h", false, "Show help")
	if err := flags.Parse(args); err != nil {
		return err
	}
	const usage = "Usage: k8split [flags] [file|-]"
	if *help {
		fmt.Fprintln(stdout, "Split Kubernetes YAML from a file or stdin into separate files.")
		fmt.Fprintln(stdout, usage)
		flags.SetOutput(stdout)
		flags.PrintDefaults()
		return nil
	}
	if flags.NArg() > 1 {
		return fmt.Errorf("expected at most one input file\n%s", usage)
	}

	input := stdin
	if flags.NArg() == 0 {
		if file, ok := stdin.(*os.File); ok {
			info, err := file.Stat()
			if err != nil {
				return fmt.Errorf("checking stdin: %w", err)
			}
			if info.Mode()&os.ModeCharDevice != 0 {
				return fmt.Errorf("provide a file, pipe YAML, or use - to read stdin\n%s", usage)
			}
		}
	} else if flags.Arg(0) != "-" {
		file, err := os.Open(flags.Arg(0))
		if err != nil {
			return err
		}
		defer file.Close()
		input = file
	}

	if err := os.MkdirAll(*outDir, 0755); err != nil {
		return fmt.Errorf("creating output directory: %w", err)
	}
	return split(input, *outDir, stderr)
}

func split(input io.Reader, outDir string, progress io.Writer) error {
	loader, err := yaml.NewLoader(input)
	if err != nil {
		return err
	}
	names := make(map[string]int)
	for i := 1; ; i++ {
		var doc yaml.Node
		if err := loader.Load(&doc); errors.Is(err, io.EOF) {
			return nil
		} else if err != nil {
			return fmt.Errorf("reading document %d: %w", i, err)
		}

		// Decode the entire mapping to catch duplicate keys even outside metadata.
		// Write the original node to preserve comments, ordering and aliases.
		var data map[string]any
		if err := doc.Decode(&data); err != nil {
			return fmt.Errorf("decoding document %d: %w", i, err)
		}
		if len(data) == 0 {
			continue
		}

		filename, err := manifestFilename(data, names)
		if err != nil {
			return fmt.Errorf("document %d: %w", i, err)
		}
		path := filepath.Join(outDir, filename)
		if err := writeManifest(path, &doc); err != nil {
			return fmt.Errorf("writing document %d to %s: %w", i, path, err)
		}
		fmt.Fprintln(progress, "Wrote", path)
	}
}

func manifestFilename(data map[string]any, names map[string]int) (string, error) {
	kind, _ := data["kind"].(string)
	metadata, _ := data["metadata"].(map[string]any)
	name, _ := metadata["name"].(string)
	if strings.TrimSpace(kind) == "" {
		return "", errors.New("missing or invalid kind")
	}
	if strings.TrimSpace(name) == "" {
		return "", errors.New("missing or invalid metadata.name")
	}
	base := strings.ToLower(kind + "-" + name)
	if strings.ContainsAny(base, "/\\:\x00") {
		return "", errors.New("unsafe filename in kind or metadata.name")
	}

	stem := base
	for names[stem] > 0 {
		stem = fmt.Sprintf("%s_%d", base, names[base])
		names[base]++
	}
	names[stem] = 1
	return stem + ".yaml", nil
}

// Replace the directory entry only after the YAML stream and file close cleanly.
func writeManifest(path string, doc *yaml.Node) error {
	file, err := os.CreateTemp(filepath.Dir(path), ".k8split-*")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	dumpErr := dumpManifest(file, doc)
	closeErr := file.Close()
	if dumpErr != nil {
		return dumpErr
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(file.Name(), path)
}

func dumpManifest(w io.Writer, doc *yaml.Node) error {
	dumper, err := yaml.NewDumper(w, yaml.WithLineWidth(-1))
	if err != nil {
		return err
	}
	if err := dumper.Dump(doc); err != nil {
		return err
	}
	return dumper.Close()
}
