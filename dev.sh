#!/bin/sh
set -e

go run ./cmd/kit-cli fetchjs static/js/vendor/versions.json

exec air -c .air.toml
