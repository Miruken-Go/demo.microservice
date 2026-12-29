# The same targets run locally and in GitHub Actions.
# Needs Go, git, Docker (for images) and the .NET 11 SDK (for GitVersion).
#
# Add MIRUKEN=local to build against ../miruken instead of the published
# version.  It uses the go.work that sits beside the two repositories.

MODULES := adb2c team-api team team-srv

# name:Dockerfile
IMAGES := team-srv:team-srv/cmd/Dockerfile \
          adb2c-auth-srv:adb2c/cmd/auth-srv/Dockerfile \
          adb2c-api-connector-srv:adb2c/cmd/api-connector-srv/Dockerfile
IMAGE_PREFIX ?= ghcr.io/miruken-go/demo.microservice

# GitVersion sends usage data unless told not to.
export DO_NOT_TRACK := 1

ifeq ($(MIRUKEN),local)
export GOWORK := $(abspath $(CURDIR)/../go.work)
endif

VERSION ?= v$(shell dotnet tool restore >/dev/null && dotnet gitversion --show-variable MajorMinorPatch)

.DEFAULT_GOAL := ci
.PHONY: ci build vet test images push-images version release release-dry-run update-miruken

ci: build vet test

build:
	@set -e; for m in $(MODULES); do echo "==> build $$m"; (cd $$m && go build -o /dev/null ./... ); done

vet:
	@set -e; for m in $(MODULES); do echo "==> vet $$m"; (cd $$m && go vet ./...); done

test:
	@set -e; for m in $(MODULES); do echo "==> test $$m"; (cd $$m && go test -race -count=1 ./...); done

images:
	@set -e; v="$(VERSION)"; for i in $(IMAGES); do \
		name=$${i%%:*}; file=$${i#*:}; echo "==> image $$name:$$v"; \
		docker build -f $$file -t $(IMAGE_PREFIX)/$$name:$$v --build-arg app_version=$$v .; \
	done

push-images:
	@set -e; v="$(VERSION)"; for i in $(IMAGES); do docker push $(IMAGE_PREFIX)/$${i%%:*}:$$v; done

version:
	@echo $(VERSION)

# Libraries are tagged in dependency order, each requiring the ones before it.
LAYERS := . team-api team "adb2c team-srv"

release-dry-run:
	@scripts/release.sh $(LAYERS)

release:
	@PUSH=1 scripts/release.sh $(LAYERS)

# make update-miruken TO=v0.33.0
update-miruken:
	@test -n "$(TO)" || { echo "set TO=vX.Y.Z"; exit 1; }
	@set -e; for m in $(MODULES); do echo "==> update $$m"; ( cd $$m && \
		for p in $$(go mod edit -json | grep -o '"Path": "github.com/miruken-go/miruken[^"]*"' | cut -d'"' -f4); do \
			GOWORK=off go mod edit -require=$$p@$(TO); done && GOWORK=off go mod tidy ); done
