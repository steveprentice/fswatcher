BIN := fswatcher
PKG := ./cmd/fswatcher
BUILD_DIR := bin
OUT := $(BUILD_DIR)/$(BIN)

GOBIN ?= $(shell go env GOBIN)
ifeq ($(strip $(GOBIN)),)
GOBIN := $(shell go env GOPATH)/bin
endif

.PHONY: build test install clean help

build:
	@mkdir -p $(BUILD_DIR)
	go build -o $(OUT) $(PKG)
	@echo "Built $(OUT)"

test:
	go test ./...

install:
	@mkdir -p $(GOBIN)
	GOBIN=$(GOBIN) go install $(PKG)
	@echo "Installed $(BIN) to $(GOBIN)/$(BIN)"

clean:
	rm -rf $(BUILD_DIR)

help:
	@echo "Targets:"
	@echo "  make build    Build $(BIN) into $(OUT)"
	@echo "  make test     Run unit tests"
	@echo "  make install  Install $(BIN) to GOBIN (default: $(GOBIN))"
	@echo "  make clean    Remove build artifacts"
