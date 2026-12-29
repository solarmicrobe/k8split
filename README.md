# k8split

Split a stream of Kubernetes YAML into one file per resource, for example
to prepare manifests for Kustomize.

## Install

From a checkout with Go 1.26.0 or newer, run `make build` to create
`bin/k8split`. To install the command on your Go path, run `go install .`.

We support the two Go release lines maintained by the Go project. CI tests
the latest patch of the minimum line and the latest stable Go release.
When a new Go release line ships, review the minimum in `go.mod`, the CI
matrix, and these installation instructions together.

Use `make release-build` to build `bin/k8split` with the latest stable Go
patch. This target needs network access to resolve the version and download
the toolchain if needed. It does not publish the binary.

For Homebrew packaging, run `make release-archives` with `zip` and `shasum`
installed. This creates macOS and Linux ZIPs for ARM64 and x86-64 under
`bin/release/`. Verify them with `(cd bin/release && shasum -a 256 -c checksums.txt)`.
Use those exact archives and checksums for the GitHub release and tap formula.

## Usage

```sh
k8split manifests.yaml
k8split -o output manifests.yaml
helm template myapp ./chart | k8split -o output
k8split -o output < manifests.yaml
k8split -o output -
```

A filename takes precedence over stdin. Omit the filename to read a pipe
or redirected file. Use `-` to explicitly read stdin, including at a terminal.

Use `-o` or `--outdir` to select an output directory. It defaults to the
current directory. k8split creates missing directories and reports each
written file on stderr.

## Output

The splitter keeps comments, key order, anchors, aliases, and scalar styles
where possible. It re-encodes YAML with two-space indentation, so whitespace
can change. Duplicate mapping keys anywhere in a resource are rejected.

Separate documents with `---`. Empty documents are skipped. Each resource
needs a string `kind` and `metadata.name`. A Service named `demo` becomes
`service-demo.yaml`. Repeated names in the same stream get suffixes such as
`service-demo_1.yaml` and `service-demo_2.yaml`, even across namespaces.

**Existing files with matching names are replaced**, including output symlinks.
Use a dedicated output directory to avoid replacing source files. New files
have owner-only permissions on Unix. Unrelated files and stale output from
earlier runs remain in place.

If a document fails, k8split exits with a nonzero status. Files written
before the failure remain in the output directory.

## Testing

Run `make test` for the regression suite and fuzz seeds. Use `make test-cli`
to check the compiled binary in a shell pipeline and `make test-race` to
run the Go race detector.

`make coverage` writes the full statement profile to `bin/coverage.out` and
fails below 90% overall coverage. Run `make fuzz` to fuzz filename generation
and YAML splitting for 10 seconds each. Override the duration with
`make fuzz FUZZTIME=30s`.
