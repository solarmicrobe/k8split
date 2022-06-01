package main

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"
	"go.yaml.in/yaml/v3"
)

func newCommand() *cobra.Command {
	var outDir string
	cmd := &cobra.Command{
		Use:   "k8split [file|-]",
		Short: "Split Kubernetes YAML from a file or stdin into separate files",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			input := cmd.InOrStdin()
			if len(args) == 0 && input == os.Stdin {
				info, err := os.Stdin.Stat()
				if err != nil {
					return fmt.Errorf("checking stdin: %w", err)
				}
				if info.Mode()&os.ModeCharDevice != 0 {
					return fmt.Errorf("provide a file, pipe YAML, or use - to read stdin")
				}
			}

			cmd.SilenceUsage = true
			if len(args) == 1 && args[0] != "-" {
				file, err := os.Open(args[0])
				if err != nil {
					return err
				}
				defer file.Close()
				input = file
			}

			if err := os.MkdirAll(outDir, 0755); err != nil {
				return fmt.Errorf("creating output directory: %w", err)
			}
			return split(input, outDir, cmd.ErrOrStderr())
		},
	}
	cmd.Flags().StringVarP(&outDir, "outdir", "o", ".", "Directory for split manifests")
	return cmd
}

func split(input io.Reader, outDir string, progress io.Writer) error {
	dec := yaml.NewDecoder(input)
	names := make(map[string]int)
	for i := 1; ; i++ {
		var data map[string]interface{}
		if err := dec.Decode(&data); err == io.EOF {
			return nil
		} else if err != nil {
			return fmt.Errorf("reading document %d: %w", i, err)
		}
		if len(data) == 0 {
			continue
		}

		kind, _ := data["kind"].(string)
		metadata, _ := data["metadata"].(map[string]interface{})
		name, _ := metadata["name"].(string)
		if strings.TrimSpace(kind) == "" {
			return fmt.Errorf("document %d: missing or invalid kind", i)
		}
		if strings.TrimSpace(name) == "" {
			return fmt.Errorf("document %d: missing or invalid metadata.name", i)
		}
		base := strings.ToLower(kind + "-" + name)
		if strings.ContainsAny(base, "/\\:\x00") {
			return fmt.Errorf("document %d: unsafe filename in kind or metadata.name", i)
		}

		stem := base
		for names[stem] > 0 {
			stem = fmt.Sprintf("%s_%d", base, names[base])
			names[base]++
		}
		names[stem] = 1
		path := filepath.Join(outDir, stem+".yaml")
		p, err := yaml.Marshal(data)
		if err != nil {
			return fmt.Errorf("encoding document %d: %w", i, err)
		}
		if err := writeManifest(path, p); err != nil {
			return fmt.Errorf("writing document %d to %s: %w", i, path, err)
		}
		fmt.Fprintln(progress, "Wrote", path)
	}
}

// Replace the directory entry without following an existing output symlink.
func writeManifest(path string, data []byte) error {
	file, err := os.CreateTemp(filepath.Dir(path), ".k8split-*")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	_, writeErr := file.Write(data)
	closeErr := file.Close()
	if writeErr != nil {
		return writeErr
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(file.Name(), path)
}

func main() {
	if err := newCommand().Execute(); err != nil {
		os.Exit(1)
	}
}
