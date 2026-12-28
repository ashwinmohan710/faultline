"""Drives the same load through every policy at once, so all four see identical conditions."""

import asyncio
import os
import time

import httpx

from lab.metrics import Sample, summarise
from lab.scenarios import POLICIES, SCENARIOS

GATEWAY = os.environ.get("GATEWAY_URL", "http://localhost:9000")
UPSTREAM = os.environ.get("UPSTREAM_URL", "http://localhost:9001")
DURATION, FAULT_START, FAULT_END, RATE = 15.0, 4.0, 9.0, 30


class Run:
    def __init__(self, scenario: str) -> None:
        self.scenario = scenario
        self.started = time.monotonic()
        self.done = False
        self.error: str | None = None
        self.breaker = "closed"
        self.samples: dict[str, list[Sample]] = {p: [] for p in POLICIES}

    def report(self) -> dict:
        elapsed = min(DURATION, time.monotonic() - self.started)
        span = DURATION if self.done else max(elapsed, 0.5)
        return {
            "scenario": self.scenario,
            "elapsed": round(span, 1),
            "duration": DURATION,
            "fault_window": [FAULT_START, FAULT_END],
            "done": self.done,
            "error": self.error,
            "breaker": self.breaker,
            "policies": {
                name: summarise(list(samples), span, FAULT_END, FAULT_START)
                for name, samples in self.samples.items()
            },
        }


async def send(client: httpx.AsyncClient, run: Run, policy: str, at: float) -> None:
    started = time.perf_counter()
    attempts = 1
    try:
        response = await client.post(f"{GATEWAY}/pay", params={"policy": policy})
        ok = response.status_code == 200
        body = response.json()
        attempts = body["attempts"]
        if policy == "breaker":
            run.breaker = body["breaker"]
    except (httpx.HTTPError, ValueError, KeyError):
        ok = False
    run.samples[policy].append(Sample(at, (time.perf_counter() - started) * 1000, ok, attempts))


async def execute(run: Run) -> None:
    fault = SCENARIOS[run.scenario]["fault"]
    limits = httpx.Limits(max_connections=600, max_keepalive_connections=200)
    try:
        async with httpx.AsyncClient(timeout=8, limits=limits) as client:
            (await client.post(f"{GATEWAY}/admin/reset")).raise_for_status()
            (await client.post(f"{UPSTREAM}/admin/faults", json={"seconds": 0})).raise_for_status()
            run.started = time.monotonic()
            tasks, injected = [], False
            for tick in range(int(DURATION * RATE)):
                at = tick / RATE
                await asyncio.sleep(max(0, run.started + at - time.monotonic()))
                if not injected and at >= FAULT_START:
                    body = fault | {"seconds": FAULT_END - FAULT_START}
                    await client.post(f"{UPSTREAM}/admin/faults", json=body)
                    injected = True
                tasks += [asyncio.create_task(send(client, run, p, at)) for p in POLICIES]
            await asyncio.gather(*tasks)
    except httpx.HTTPError as exc:
        run.error = f"Could not reach the services: {type(exc).__name__}"
    finally:
        run.done = True
