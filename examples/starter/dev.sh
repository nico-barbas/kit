#!/bin/sh
set -e

go tool kit-cli fetchjs

exec air -c .air.toml
