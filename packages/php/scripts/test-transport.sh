#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."
work=$(mktemp -d)
pid=''
cleanup() {
  if [[ -n "$pid" ]]; then kill "$pid" 2>/dev/null || true; wait "$pid" 2>/dev/null || true; fi
  rm -rf -- "$work"
}
trap cleanup EXIT
openssl req -x509 -newkey rsa:2048 -nodes -days 1 -subj '/CN=localhost' \
  -addext 'subjectAltName=DNS:localhost,IP:127.0.0.1' \
  -keyout "$work/key.pem" -out "$work/cert.pem" >/dev/null 2>&1
python3 tests/https_fixture.py "$work/cert.pem" "$work/key.pem" "$work/port" &
pid=$!
for i in {1..100}; do
  [[ -s "$work/port" ]] && break
  kill -0 "$pid"
  sleep 0.05
done
[[ -s "$work/port" ]]
origin="https://127.0.0.1:$(cat "$work/port")"
export HTTPS_PROXY=http://127.0.0.1:1 https_proxy=http://127.0.0.1:1 ALL_PROXY=http://127.0.0.1:1 all_proxy=http://127.0.0.1:1 NO_PROXY='' no_proxy=''
php tests/native.php "$origin" untrusted
php -d "curl.cainfo=$work/cert.pem" tests/native.php "$origin"
