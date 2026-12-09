BINARY := rexctl
INSTALL_DIR ?= $(HOME)/.local/bin

.PHONY: build test install build-template validate-e2e

build:
	go build -o bin/$(BINARY) ./cmd/rexctl

test:
	go test -count=1 ./...

install: build
	mkdir -p $(INSTALL_DIR)
	cp bin/$(BINARY) $(INSTALL_DIR)/$(BINARY)

build-template:
	./templates/sbx-rex-pi/build.sh

validate-e2e: build
	REXCTL_BIN="$(CURDIR)/bin/$(BINARY)" ./scripts/validate-e2e.sh
