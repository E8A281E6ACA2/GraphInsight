#!/usr/bin/env bash
set -euo pipefail
ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
export NVM_DIR="${NVM_DIR:-$HOME/.nvm}"
# JetBrains may inject its bundled Node prefix; nvm must own this process's Node.
unset npm_config_prefix NPM_CONFIG_PREFIX
# shellcheck source=/dev/null
. "$NVM_DIR/nvm.sh"
nvm use --silent "$(cat "$ROOT_DIR/.nvmrc")" >/dev/null
# IDE runtime paths can precede nvm's path even after nvm use.
export PATH="$NVM_BIN:$PATH"
exec python3 "$ROOT_DIR/scripts/test_stack.py" "$@"
