VERSION := $(shell git describe --tags --always --dirty)
LDFLAGS := -ldflags "-X main.version=$(VERSION)"

.PHONY: build install
build:
	go build $(LDFLAGS) -o lexicon ./cmd/lexicon
install:
	go install $(LDFLAGS) ./cmd/lexicon
