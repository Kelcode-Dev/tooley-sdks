#!/usr/bin/env bash
set -euo pipefail

root="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd)"
if [ "$(id -u)" -eq 0 ]; then
  echo "Refusing to install development dependencies as root." >&2
  exit 1
fi

# Keep the Python environment outside the bind mount: a host venv may be incompatible.
venv="$HOME/.venvs/tooley"
/usr/bin/python3 -m venv "$venv"
"$venv/bin/python" -m pip install --disable-pip-version-check \
  -e "$root/packages/python" build==1.6.1 twine==7.0.0 pip-audit==2.10.1

(cd "$root/packages/js" && npm ci --ignore-scripts)
(cd "$root/packages/php" && composer install --no-interaction --no-progress --no-plugins --no-scripts)

echo "Development dependencies installed. Run bash .devcontainer/check.sh for non-production checks."
