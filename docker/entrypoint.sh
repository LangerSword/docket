#!/bin/sh
# One image, two jobs. `serve` (the default) runs the console API; anything else is the docket CLI.
#
#   docker run -p 8765:8765 ghcr.io/langersword/docket              the API on :8765
#   docker run --rm ghcr.io/langersword/docket gate --help         the CLI
set -eu
if [ "${1:-serve}" = "serve" ]; then
  [ $# -eq 0 ] || shift
  exec python -m uvicorn server.app:app --host "${HOST:-0.0.0.0}" --port "${PORT:-8765}" "$@"
fi
exec python -m docket.cli "$@"
