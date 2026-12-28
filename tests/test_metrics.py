from lab.metrics import Sample, percentile, recovery_seconds, summarise


def test_percentile_uses_nearest_rank():
    assert percentile(list(range(1, 101)), 95) == 95
    assert percentile([], 99) == 0


def samples(recovers_at):
    return [
        Sample(i / 10, 900 if 4 <= i / 10 < recovers_at else 20, not 4 <= i / 10 < recovers_at)
        for i in range(150)
    ]


def test_recovery_is_measured_from_end_of_fault():
    assert recovery_seconds(samples(9.0), 9.0) == 0
    assert recovery_seconds(samples(11.0), 9.0) == 2.0


def test_never_recovering_is_reported_as_none():
    assert recovery_seconds(samples(99), 9.0) is None


def test_summary_counts_fault_window_separately():
    summary = summarise(samples(9.0), 15, 9.0, 4.0)
    assert summary["fault_success_rate"] == 0
    assert 66 < summary["success_rate"] < 67
    assert summary["fault_calls"] == 50
