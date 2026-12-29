# Demo Microservice

## Common tasks

| Task | Where | Command |
|---|---|---|
| Build and test miruken changes | miruken | `make` |
| Lint miruken changes | miruken | `make lint` |
| Build and test the demo against local miruken | demo.microservice | `make MIRUKEN=local` |
| Build and test the demo against published miruken | demo.microservice | `make` |
| Release miruken | miruken | push to `main`, then `gh workflow run release --ref main` |
| Move the demo to a miruken release | demo.microservice | `make update-miruken TO=vX.Y.Z` |
| Release the demo | demo.microservice | push to `main`, then `gh workflow run release --ref main` |
| Upgrade all dependencies of every module | either | `make update`, then `make` |
| Rehearse a release | either | `make release-dry-run` |

- **Version:** a release is a patch unless a commit since the last one says
  `+semver: minor` or `+semver: major`.  `make version` shows what it will be.
- **`MIRUKEN=local`** uses the `go.work` in the folder holding both
  repositories.  That file is not in git; it lists every module of both.
- **Updating miruken:** within a major version this is an ordinary Go update,
  and Dependabot opens pull requests for it.  A new major version changes every
  import path: `update-miruken` rewrites them, Dependabot does not.
- **`make release-dry-run`** clones the current commit into a temporary folder,
  works out the version, moves module requirements to it, commits and tags
  there, then deletes the folder.  Nothing is pushed.  It needs everything
  committed, and it does not build, test, build images or create a GitHub
  release.
- **After a release**, don't ask for a version before its tag exists: the Go
  proxy remembers "not found" for up to 30 minutes.

## Build

GitHub Actions runs these same targets.  You need Go (see `go.work`), Docker for
images, the .NET 11 SDK for [GitVersion](https://gitversion.net) and git.

    make                      # build, vet and test
    make MIRUKEN=local        # the same, against ../miruken
    make lint                 # every lint issue in every module
    make lint-new             # only those added since origin/main
    make images VERSION=dev   # build the container images
    make version              # the version the next release would get

`MIRUKEN=local` uses the `go.work` beside the two repositories.  Images are
always built from the published miruken.

## Updating miruken

Dependabot opens a pull request for each new release.  To do it by hand:

    make update-miruken TO=v2.1.0

A new major version of miruken changes every import path, which the same target
handles.  Dependabot doesn't open pull requests for those.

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

    make release-dry-run    # rehearse in a temporary clone, nothing is pushed

If a release tags a version but cannot push its images, run the `images`
workflow with that tag instead of releasing again.

From 2.0.0 the module paths need the major version.  Run `make major`, commit
with `+semver: major`, then release.

## Run team-srv locally

    make images VERSION=dev
    docker run -it --rm -p 8080:8080 ghcr.io/miruken-go/demo.microservice/team-srv:dev

The service is then at http://localhost:8080.
