#!/bin/sh
set -eu
cd "$(dirname "$0")"
export PATH="$PATH:/usr/local/go/bin"
exec go run -buildvcs=false .
