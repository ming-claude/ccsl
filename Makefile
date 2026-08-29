BINARY := ccsl

# Stamped into main.version so a locally built binary reports something
# truthful. Overridable: `make VERSION=1.2.3 build`.
VERSION := $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)

# Must stay in sync with .goreleaser.yml, so a `make build` binary and a
# released one differ only in the version string.
BUILDFLAGS := -trimpath -ldflags '-s -w -X main.version=$(VERSION)'

.PHONY: build check fmt fmt-check vet lint test test-integration install i clean

build:
	go build $(BUILDFLAGS) -o $(BINARY) .

# Pre-commit gate, same steps as the CI job.
check: fmt-check vet lint test

fmt:
	gofmt -l -w .

# Reports and fails rather than rewriting, so unformatted code cannot pass
# the gate unnoticed.
fmt-check:
	@files="$$(gofmt -l .)"; \
	if [ -n "$$files" ]; then \
		echo "gofmt required:"; \
		echo "$$files"; \
		exit 1; \
	fi

vet:
	go vet ./...

lint:
	golangci-lint run

test:
	go test -race ./...

# End-to-end: builds the binary and runs it against a real payload. Kept out
# of `check` because it inherits the caller's HOME, so it reads the developer's
# own config and reaches the npm registry.
test-integration:
	go test -tags integration -race .

install:
	go install $(BUILDFLAGS) .
	@echo "Installed ccsl to GOPATH/bin"
	@echo 'Add to ~/.claude/settings.json:'
	@echo '  "statusLine": { "type": "command", "command": "ccsl" }'
i: install

clean:
	rm -f $(BINARY)
