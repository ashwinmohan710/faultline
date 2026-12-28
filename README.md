# FaultLine

A distributed-systems testbed for a payment service, with a visual sandbox: draw services, wire them
together, damage any wire and watch retries, circuit breakers and replicas respond to live traffic.

It also injects latency, errors, lost requests and
outages into a dependency, sends the same load through four resilience policies at once and compares
tail latency, throughput and recovery.

![Sandbox with a cut wire and a flaky database](docs/sandbox.png)

## Components

| Component | Language | Role |
| --- | --- | --- |
| Gateway | Go | Applies timeout, retry and circuit breaker policies |
| Sandbox mesh | Go | Runs the drawn topology; each box is an HTTP handler with per-wire faults |
| Payment processor | Go | The dependency, with injectable faults |
| Lab | Python, FastAPI | Generates load, injects faults and computes results |
| Dashboard | React, TypeScript | Sandbox canvas and side-by-side policy comparison |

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
