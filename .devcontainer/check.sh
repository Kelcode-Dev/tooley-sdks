#!/usr/bin/env bash
set -euo pipefail

root="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd)"
venv="$HOME/.venvs/tooley"

test "$(id -u)" -ne 0
node --version
npm --version
"$venv/bin/python" --version
php --version
composer --version
go version
git --version
gh --version
openssl version
php -r 'foreach (["curl", "json", "mbstring", "dom", "xml", "xmlwriter", "zip"] as $ext) { if (!extension_loaded($ext)) { fwrite(STDERR, "Missing PHP extension: $ext\n"); exit(1); } }'

(cd "$root/packages/js" && npm test && npm run test:package)
(cd "$root/packages/python" && "$venv/bin/python" scripts/generate_types.py --check && "$venv/bin/python" -m unittest discover -s tests -v && "$venv/bin/python" -m pip check && "$venv/bin/python" -m build && "$venv/bin/python" -m twine check --strict dist/* && "$venv/bin/python" scripts/test_package.py)
(cd "$root/packages/php" && composer validate --strict && composer check-platform-reqs && composer test && bash scripts/test-transport.sh && composer test:package)
if [ -f "$root/packages/go/go.mod" ]; then
  (cd "$root/packages/go" && python3 scripts/generate_types.py --check && go vet ./... && go test -race -count=1 ./... && python3 scripts/test_package.py)
fi
