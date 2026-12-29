FUZZTIME ?= 10s

.PHONY: build release-build release-archives test coverage test-race test-cli fuzz

build:
	go build -o bin/k8split .

release-build:
	@version=$$(go list -m -f '{{.Version}}' go@latest) && \
		GOTOOLCHAIN=go$$version go build -trimpath -o bin/k8split .
	go version bin/k8split

release-archives:
	sh scripts/release-archives.sh

test:
	go test ./...

coverage:
	@mkdir -p bin
	go test -coverprofile=bin/coverage.out ./...
	go tool cover -func=bin/coverage.out
	@awk 'NR > 1 { total += $$2; if ($$3 > 0) covered += $$2 } END { if (!total || covered * 100 < total * 90) { print "Coverage below 90%"; exit 1 } }' bin/coverage.out

test-race:
	go test -race ./...

test-cli: build
	sh test-cli.sh

fuzz:
	go test -run='^$$' -fuzz='^FuzzManifestFilename$$' -fuzztime=$(FUZZTIME) .
	go test -run='^$$' -fuzz='^FuzzSplit$$' -fuzztime=$(FUZZTIME) .
