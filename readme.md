# Demo Microservice

## Build

GitHub Actions runs these same targets.  You need Go (see `go.work`), Docker for
images, the .NET 11 SDK for [GitVersion](https://gitversion.net) and git.

    make                      # build, vet and test
    make MIRUKEN=local        # the same, against ../miruken
    make images VERSION=dev   # build the container images
    make version              # the version the next release would get

`MIRUKEN=local` uses the `go.work` beside the two repositories.  Images are
always built from the published miruken.

## Updating miruken

Dependabot opens a pull request for each new release.  To do it by hand:

    make update-miruken TO=v0.33.0

## Versioning

Everything shares one version: the last `vX.Y.Z` tag raised by the commits since
then, a patch by default or what a commit message asks for.

    +semver: minor
    +semver: major
    +semver: none

## Release

Run the `release` workflow on `main` from the GitHub Actions page.  It tags the
libraries in dependency order, pushes the images to `ghcr.io` and publishes a
GitHub release.

    make release-dry-run    # rehearse in a temporary clone, from main

## Run team-srv locally

    make images VERSION=dev
    docker run -it --rm -p 8080:8080 ghcr.io/miruken-go/demo.microservice/team-srv:dev

The service is then at http://localhost:8080.
