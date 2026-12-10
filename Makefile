#!/usr/bin/make -f

# This fork is a library: it builds no binary. These targets are the gates CI
# runs (.github/workflows), so `make check` reproduces a CI run locally.

export GO111MODULE = on

all: check

check: build vet tidy-check test vulncheck

build:
	@echo "--> Building every package"
	go build ./...

vet:
	@echo "--> Running go vet"
	go vet ./...

tidy-check:
	@echo "--> Checking go.mod and go.sum are tidy"
	go mod tidy -diff

test:
	@echo "--> Running tests"
	go test -count=1 ./...

test-race:
	@echo "--> Running tests with the race detector"
	go test -count=1 -race ./...

.PHONY: all check build vet tidy-check test test-race

##################
###  Protobuf  ###
##################

DOCKER := $(shell which docker)
protoVer=0.14.0
protoImageName=ghcr.io/cosmos/proto-builder:$(protoVer)
protoImage=$(DOCKER) run --rm -v $(CURDIR):/workspace --workdir /workspace $(protoImageName)

proto-all: proto-format proto-lint proto-gen

proto-gen:
	@echo "Generating protobuf files..."
	@$(protoImage) sh ./scripts/protocgen.sh
	@go mod tidy

proto-format:
	@$(protoImage) find ./ -name "*.proto" -exec clang-format -i {} \;

proto-lint:
	@$(protoImage) buf lint proto/ --error-format=json

.PHONY: proto-all proto-gen proto-format proto-lint

#################
###  Linting  ###
#################

golangci_lint_cmd=golangci-lint
golangci_version=v1.59.1

lint:
	@echo "--> Running linter"
	@go install github.com/golangci/golangci-lint/cmd/golangci-lint@$(golangci_version)
	@$(golangci_lint_cmd) run ./... --timeout 15m

lint-fix:
	@echo "--> Running linter and fixing issues"
	@go install github.com/golangci/golangci-lint/cmd/golangci-lint@$(golangci_version)
	@$(golangci_lint_cmd) run ./... --fix --timeout 15m

.PHONY: lint lint-fix

##################
###  Security  ###
##################

# Same scanner version, gate script and toolchain pinning as xion
# (make/vulncheck.mk there). Standard library findings depend on the Go
# version doing the scan, so it runs under the go directive's toolchain.
GOVULNCHECK_VERSION ?= v1.7.0
GOVULNCHECK_ALLOWLIST ?= .github/govulncheck-allowlist.txt
GOVULNCHECK_TOOLCHAIN := go$(shell sed -En 's/^go (.*)$$/\1/p' go.mod)
GOVULNCHECK_GATE := GOTOOLCHAIN=$(GOVULNCHECK_TOOLCHAIN) PATH="$(shell go env GOPATH)/bin:$$PATH" scripts/govulncheck-gate.sh

vulncheck-tools:
	go install golang.org/x/vuln/cmd/govulncheck@$(GOVULNCHECK_VERSION)

# Fail on reachable advisories that are not in the allowlist.
vulncheck: vulncheck-tools
	@$(GOVULNCHECK_GATE) --name tokenfactory --allowlist $(GOVULNCHECK_ALLOWLIST)

# Same scan, never fails. Use it to regenerate the allowlist after a
# dependency or toolchain change.
vulncheck-report: vulncheck-tools
	@$(GOVULNCHECK_GATE) --name tokenfactory --allowlist $(GOVULNCHECK_ALLOWLIST) --report-only

govulncheck: vulncheck

.PHONY: vulncheck vulncheck-report vulncheck-tools govulncheck
