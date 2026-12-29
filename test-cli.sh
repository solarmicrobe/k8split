#!/bin/sh
set -eu

dir=$(mktemp -d)
trap 'rm -rf "$dir"' EXIT

printf 'kind: Service\nmetadata: {name: demo}\n' > "$dir/input"
cat "$dir/input" | bin/k8split -o "$dir/pipe" > "$dir/stdout" 2> "$dir/stderr"
test ! -s "$dir/stdout"
grep -q service-demo.yaml "$dir/stderr"
bin/k8split "$dir/input" --outdir "$dir/file" < /dev/null
cmp "$dir/file/service-demo.yaml" "$dir/pipe/service-demo.yaml"

if printf 'kind: [\n' | bin/k8split -o "$dir/bad" - > "$dir/stdout" 2> "$dir/stderr"; then
    echo "Invalid YAML succeeded" >&2
    exit 1
fi
test ! -s "$dir/stdout"
grep -q 'document 1' "$dir/stderr"
