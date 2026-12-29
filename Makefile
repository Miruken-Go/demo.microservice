# The same targets run locally and in GitHub Actions.
# Needs Go, git, Docker (for images) and the .NET 11 SDK (for GitVersion).
#
# Add MIRUKEN=local to build against ../miruken instead of the published
# version.  It uses the go.work that sits beside the two repositories.

GOLANGCI_LINT := go run github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.16.0

MODULES := adb2c team-api team team-srv

# Lint only what changed since this ref.
BASE ?= origin/main
LINT_FLAGS ?= --max-issues-per-linter=0 --max-same-issues=0

# Each image is a target of the Dockerfile.
IMAGES := team-srv adb2c-auth-srv adb2c-api-connector-srv
IMAGE_PREFIX ?= ghcr.io/miruken-go/demo.microservice

# GitVersion sends usage data unless told not to.
export DO_NOT_TRACK := 1

ifeq ($(MIRUKEN),local)
export GOWORK := $(abspath $(CURDIR)/../go.work)
endif

VERSION ?= v$(shell dotnet tool restore >/dev/null && dotnet gitversion --show-variable MajorMinorPatch)

.DEFAULT_GOAL := ci
.PHONY: ci build vet test lint lint-new images push-images version release release-dry-run update update-miruken major

ci: build vet test

build:
	@set -e; for m in $(MODULES); do echo "==> build $$m"; (cd $$m && go build -o /dev/null ./... ); done

vet:
	@set -e; for m in $(MODULES); do echo "==> vet $$m"; (cd $$m && go vet ./...); done

test:
	@cd scripts && GOWORK=off go test -count=1 major.go major_test.go
	@set -e; for m in $(MODULES); do echo "==> test $$m"; (cd $$m && go test -race -count=1 ./...); done

# Every issue in every module.  golangci-lint otherwise hides repeats and
# stops at 50 per linter.  It fails while any issue remains.
lint:
	@failed=; for m in $(MODULES); do echo "==> lint $$m"; \
		(cd $$m && $(GOLANGCI_LINT) run $(LINT_FLAGS) ./...) || failed="$$failed $$m"; \
	done; if [ -n "$$failed" ]; then echo "lint issues in:$$failed"; exit 1; fi

# Only the issues added since BASE, such as a branch's own.
lint-new:
	@$(MAKE) --no-print-directory lint LINT_FLAGS="--new-from-merge-base=$(BASE)"

images:
	@set -e; v="$(VERSION)"; for name in $(IMAGES); do \
		echo "==> image $$name:$$v"; \
		docker build --target $$name -t $(IMAGE_PREFIX)/$$name:$$v --build-arg app_version=$$v .; \
	done

push-images:
	@set -e; v="$(VERSION)"; for name in $(IMAGES); do docker push $(IMAGE_PREFIX)/$$name:$$v; done

version:
	@echo $(VERSION)

# Libraries are tagged in dependency order, each requiring the ones before it.
LAYERS := . team-api team "adb2c team-srv"

release-dry-run:
	@scripts/release.sh $(LAYERS)

release:
	@PUSH=1 scripts/release.sh $(LAYERS)

# Upgrade every module's dependencies, including test dependencies, to their
# latest minor and patch releases.  Run make afterwards.
update:
	@failed=; for m in $(MODULES); do echo "==> update $$m"; \
		(cd $$m && GOWORK=off go get -u -t ./... && GOWORK=off go mod tidy) || failed="$$failed $$m"; \
	done; if [ -n "$$failed" ]; then echo "update failed in:$$failed"; exit 1; fi

# make update-miruken TO=v2.1.0
# A new major version also renames the imports.
update-miruken:
	@test -n "$(TO)" || { echo "set TO=vX.Y.Z"; exit 1; }
	@major=$$(echo "$(TO)" | sed 's/^v//; s/\..*//'); \
		if [ $$major -ge 2 ]; then GOWORK=off go run scripts/major.go -to $$major -dep github.com/miruken-go/miruken; fi
	@major=$$(echo "$(TO)" | sed 's/^v//; s/\..*//'); suffix=; [ $$major -lt 2 ] || suffix=/v$$major; \
	set -e; for m in $(MODULES); do echo "==> update $$m"; ( cd $$m && \
		for p in $$(go mod edit -json | grep -o '"Path": "github.com/miruken-go/miruken[^"]*"' | cut -d'"' -f4 | grep "$$suffix\$$"); do \
			GOWORK=off go mod edit -require=$$p@$(TO); done && GOWORK=off go mod tidy ); done

# Rename this repository's module paths for the next major version after the
# last release, or for TO=N.  Needed from 2.0.0; review and commit the result.
major:
	@GOWORK=off go run scripts/major.go -to $(or $(TO),$(shell git describe --tags --abbrev=0 --match 'v[0-9]*' 2>/dev/null | sed 's/^v//; s/\..*//' | awk '{print $$1 + 1}'))
