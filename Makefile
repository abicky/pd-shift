NAME := pd-shift
SRCS := $(shell find . -type f -name '*.go' -not -name '*_test.go')
BUILD_FLAGS = -trimpath -ldflags "-s -X github.com/abicky/pd-shift/cmd.revision=$(shell git rev-parse --short HEAD)"
# Keep the version in sync with .github/workflows/main.yaml
GOLANGCI_LINT_IMAGE := golangci/golangci-lint:v2.16.0@sha256:8e228091f8898f4c47250baee41ec2a45efe3a4e8d34872a3d041b05ce86ff93
SOURCE_MOUNT_MODE := ro
GOLANGCI_LINT_CACHE := $(HOME)/.cache/golangci-lint
# cf. https://golangci-lint.run/docs/welcome/install/local/
GOLANGCI_LINT = docker run --rm -v "$(CURDIR):/app:$(SOURCE_MOUNT_MODE)" -w /app \
	--user "$$(id -u):$$(id -g)" \
	-v "$$(go env GOCACHE):/.cache/go-build" -e GOCACHE=/.cache/go-build \
	-v "$$(go env GOMODCACHE):/.cache/mod" -e GOMODCACHE=/.cache/mod \
	-v "$(GOLANGCI_LINT_CACHE):/.cache/golangci-lint" -e GOLANGCI_LINT_CACHE=/.cache/golangci-lint \
	$(GOLANGCI_LINT_IMAGE) golangci-lint

all: bin/$(NAME)

bin/$(NAME): $(SRCS)
	go build -o $@ $(BUILD_FLAGS)

.PHONY: clean
clean:
	rm -rf bin/$(NAME)

.PHONY: install
install:
	go install $(BUILD_FLAGS)

.PHONY: test
test:
	go test -v ./...

# Open the calendar rendered from the test data in a browser (macOS only)
.PHONY: preview
preview:
	rm -rf bin/preview
	mkdir -p bin/preview
	go test ./cmd -run 'Test_runCount_html$$' -count=1 -artifacts -outputdir bin/preview
	open bin/preview/_artifacts/cmd/*/*/calendar.html

# Docker on Linux creates missing mount directories as root, so create them as the current user first
.PHONY: lint-cache-dirs
lint-cache-dirs:
	@mkdir -p "$$(go env GOCACHE)" "$$(go env GOMODCACHE)" "$(GOLANGCI_LINT_CACHE)"

.PHONY: fmt
fmt: SOURCE_MOUNT_MODE := rw
fmt: lint-cache-dirs
	$(GOLANGCI_LINT) fmt ./...

.PHONY: lint
lint: lint-cache-dirs
	$(GOLANGCI_LINT) run ./...

.PHONY: mock
mock:
	go generate ./...
