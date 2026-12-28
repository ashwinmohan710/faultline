SCENARIOS = {
    "slow_network": {
        "title": "Latency spikes",
        "summary": "30% of calls gain 600 ms of delay",
        "fault": {"delay_ms": 600, "slow_rate": 0.3},
    },
    "flaky": {
        "title": "Intermittent errors",
        "summary": "35% of calls fail with HTTP 500",
        "fault": {"error_rate": 0.35},
    },
    "packet_loss": {
        "title": "Request loss",
        "summary": "20% of calls never get a reply",
        "fault": {"loss_rate": 0.2},
    },
    "outage": {
        "title": "Service outage",
        "summary": "The processor rejects everything",
        "fault": {"down": True},
    },
}
POLICIES = ["none", "timeout", "retry", "breaker"]
