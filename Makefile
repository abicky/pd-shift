NAME := pd-shift
SRCS := $(shell find . -type f -name '*.go' -not -name '*_test.go')
BUILD_FLAGS := -trimpath -ldflags "-s -w -X github.com/abicky/pd-shift/cmd.revision=$(shell git rev-parse --short HEAD)"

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

.PHONY: vet
vet:
	go vet ./...

.PHONY: mock
mock:
	go generate ./...
