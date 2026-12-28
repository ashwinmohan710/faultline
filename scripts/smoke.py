"""Run one experiment against a live stack and check the protections actually help."""

import sys
import time

import httpx

client = httpx.Client(base_url=sys.argv[1] if len(sys.argv) > 1 else "http://localhost:8000")

for _ in range(30):
    try:
        client.post("/api/runs/slow_network").raise_for_status()
        break
    except httpx.HTTPError:
        time.sleep(1)

time.sleep(16)
report = client.get("/api/runs/current").json()
assert report["done"] and not report["error"], report["error"]
policies = report["policies"]
for name, result in policies.items():
    print(name, result["success_rate"], result["p95"], result["p99"])
assert policies["retry"]["success_rate"] > policies["timeout"]["success_rate"]
assert policies["timeout"]["p99"] < policies["none"]["p99"]
