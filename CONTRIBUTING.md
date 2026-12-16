# Contributing to OmniQuota

Start with the [local demo](README.md) and reproduce the behavior with synthetic
accounts. For larger changes, open an issue to describe the intended user
experience first. Keep real credentials, selectors, private URLs and account
data out of commits, test fixtures and screenshots.

Use a short branch from main. Include a regression test for behavior changes
and update the relevant guide. Write commit titles and documentation in English.
In the pull request, explain what changed and which checks you ran.

## Local checks

Use the Go version in go.mod. Run `go test -race ./...`, `go vet ./...` and
`go mod tidy -diff`. For API changes, follow the [integration guide](examples/README.md)
with the companion plugin in a sibling folder.

## Build packages

The Build packages workflow creates six archives (Linux, macOS and Windows
on amd64 and arm64), a Linux amd64 Docker image and SHA256SUMS. Download
the artifact from the Actions run, unpack it and run `shasum -a 256 -c SHA256SUMS`
in that directory. Import the image with
`docker load -i omniquota-docker-linux-amd64.tar.gz`.
The workflow uploads artifacts for seven days without creating a release
or pushing to a registry. To reproduce it locally, run `bash scripts/package.sh`
with Docker, Git, Go, zip and shasum available.
