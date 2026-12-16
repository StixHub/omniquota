#!/bin/sh
# Run after seeding the local CPAMP demo. No access to production required.
set -eu
cd "$(dirname "$0")/.."
plugin=${1:-../orca-omniquota}
test -r "$plugin/src/client.ts"
tmp=$(mktemp -d)
pid=
clean() {
  if [ -n "$pid" ]; then
    kill "$pid" 2>/dev/null || true
    wait "$pid" || true
  fi
  rm -rf "$tmp"
}
trap clean EXIT
trap 'exit 1' INT TERM
go build -o "$tmp/server" ./cmd/omniquota
port=$(python3 -c 'import socket; s=socket.socket(); s.bind(("127.0.0.1",0)); print(s.getsockname()[1])')
sed "s/^listen: .*/listen: 127.0.0.1:$port/" examples/demo.yaml > "$tmp/config.yaml"
set -a
. ./examples/demo.env
set +a
"$tmp/server" -config "$tmp/config.yaml" 2>"$tmp/log" &
pid=$!
for i in $(seq 1 50); do
  kill -0 "$pid" 2>/dev/null || { cat "$tmp/log"; exit 1; }
  address=$(sed -n 's/.*listening on \(127\.0\.0\.1:[0-9]*\)$/\1/p' "$tmp/log")
  [ -z "$address" ] || break
  sleep .1
done
test -n "$address"
node --experimental-strip-types examples/check-client.mjs "http://$address" "$plugin"
