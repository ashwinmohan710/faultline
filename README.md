# FaultLine

A distributed-systems testbed for a payment service. It injects latency, errors, lost requests and
outages into a dependency, sends the same load through four resilience policies at once and compares
tail latency, throughput and recovery.

![Comparison during a service outage](docs/outage.png)

## Components

| Component | Language | Role |
| --- | --- | --- |
| Gateway | Go | Applies timeout, retry and circuit breaker policies |
| Payment processor | Go | The dependency, with injectable faults |
| Lab | Python, FastAPI | Generates load, injects faults and computes results |
| Dashboard | React, TypeScript | Side-by-side comparison of policies |

Telemetry: the Go services export traces with OpenTelemetry to Jaeger, and the gateway exposes
Prometheus metrics.

## Run it

With Docker:

```bash
docker compose up --build
```

Lab: http://localhost:8000, Prometheus: http://localhost:9090, Jaeger: http://localhost:16686

Without Docker (Go 1.26+, Python 3.10+, Node 20+):

```bash
python -m venv .venv && source .venv/bin/activate
pip install -r requirements-dev.txt
(cd dashboard && npm ci && npm run build)
./scripts/run_local.sh
```

Then open http://localhost:8092.

## Test

```bash
(cd services && go test ./...)
pytest
python scripts/smoke.py http://localhost:8000
```
