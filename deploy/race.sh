#!/bin/sh
# Runs every test with the race detector, in Linux. Needed where the local C compiler is not 64-bit.
# Uses the Go modules already on this computer, so the container needs no network access.
# Usage, from the project folder: sh deploy/race.sh
set -e
cd "$(dirname "$0")/.."
go mod download
docker compose up -d --wait
network=$(docker inspect -f '{{range $n, $_ := .NetworkSettings.Networks}}{{$n}}{{end}}' "$(docker compose ps -q db)")
MSYS_NO_PATHCONV=1 docker run --rm --network "$network" \
  -v "$(pwd -W 2>/dev/null || pwd):/src:ro" -w /src \
  -v "$(go env GOMODCACHE):/go/pkg/mod:ro" -v golden-gobuild:/root/.cache/go-build \
  -e GOTOOLCHAIN=local -e GOPROXY=off -e GOFLAGS=-buildvcs=false \
  -e "TEST_DATABASE_URL=postgres://golden:golden@db:5432/golden_test?sslmode=disable" \
  golang:1.27 go test -race "$@" ./...
