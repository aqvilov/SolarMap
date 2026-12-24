#!/bin/sh
set -eu
export PATH="$(pg_config --bindir):$PATH:/usr/local/go/bin"
dir=$(mktemp -d)
initdb -D "$dir/db" -A trust --no-locale -E UTF8 >/dev/null
pg_ctl -D "$dir/db" -o "-h '' -k $dir" -l "$dir/log" -w start
trap 'pg_ctl -D "$dir/db" -m fast -w stop && rm -r -- "$dir"' EXIT
TEST_DATABASE_URL="host=$dir dbname=postgres sslmode=disable" go test -count=1 -run TestPostgres -v .
