#!/usr/bin/env bash
# Run the whole lab without Docker. Needs Go and the Python requirements.
set -euo pipefail
cd "$(dirname "$0")/.."
(cd services && go build -o ../bin/ ./cmd/...)
./bin/upstream & UPSTREAM=$!
./bin/gateway & GATEWAY=$!
./bin/mesh & MESH=$!
trap 'kill $UPSTREAM $GATEWAY $MESH' EXIT
python -m uvicorn lab.app:app --port 8092 --log-level warning
