"""Turns raw samples into the numbers the comparison shows. Pure functions."""

import math
from dataclasses import dataclass


@dataclass(frozen=True)
class Sample:
    at: float  # seconds since the run started, when the request was sent
    latency_ms: float
    ok: bool
    attempts: int = 1


def percentile(values: list[float], q: float) -> float:
    """Nearest-rank percentile."""
    if not values:
        return 0.0
    ordered = sorted(values)
    return ordered[max(0, math.ceil(q / 100 * len(ordered)) - 1)]


def timeline(samples: list[Sample], duration: float, step: float = 0.5) -> list[dict]:
    points = []
    for i in range(int(duration / step)):
        bucket = [s for s in samples if i * step <= s.at < (i + 1) * step]
        if not bucket:
            continue
        points.append(
            {
                "t": i * step,
                "p95": round(percentile([s.latency_ms for s in bucket], 95), 1),
                "success": round(100 * sum(s.ok for s in bucket) / len(bucket), 1),
            }
        )
    return points


def recovery_seconds(samples: list[Sample], fault_end: float, step: float = 0.5) -> float | None:
    """Time after the fault clears until a window has 99% success and normal latency."""
    healthy_before = [s.latency_ms for s in samples if s.at < fault_end / 3 and s.ok]
    limit = max(100.0, 3 * percentile(healthy_before, 95))
    end = max((s.at for s in samples), default=0.0)
    start = fault_end
    while start < end:
        window = [s for s in samples if start <= s.at < start + step]
        if window:
            good = sum(s.ok for s in window) / len(window) >= 0.99
            if good and percentile([s.latency_ms for s in window], 95) <= limit:
                return round(start - fault_end, 1)
        start += step
    return None


def summarise(samples: list[Sample], duration: float, fault_end: float, fault_start: float) -> dict:
    latencies = [s.latency_ms for s in samples]
    during = [s for s in samples if fault_start <= s.at < fault_end]
    return {
        "requests": len(samples),
        "success_rate": round(100 * sum(s.ok for s in samples) / len(samples), 1) if samples else 0,
        "fault_success_rate": round(100 * sum(s.ok for s in during) / len(during), 1)
        if during
        else 0,
        "fault_calls": sum(s.attempts for s in during),
        "throughput": round(sum(s.ok for s in samples) / duration, 1),
        "p50": round(percentile(latencies, 50), 1),
        "p95": round(percentile(latencies, 95), 1),
        "p99": round(percentile(latencies, 99), 1),
        "recovery_s": recovery_seconds(samples, fault_end),
        "timeline": timeline(samples, duration),
    }
