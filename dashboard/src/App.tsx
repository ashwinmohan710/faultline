import { useCallback, useEffect, useState } from "react";
import Chart from "./Chart";
import { POLICIES, type Report, type Result, type Scenario } from "./types";

type History = Record<string, Record<string, Omit<Result, "timeline">>>;

const COLUMNS: { key: keyof Omit<Result, "timeline">; label: string; unit: string; best: "high" | "low" }[] = [
  { key: "fault_success_rate", label: "Success during fault", unit: "%", best: "high" },
  { key: "success_rate", label: "Success overall", unit: "%", best: "high" },
  { key: "p50", label: "p50", unit: " ms", best: "low" },
  { key: "p95", label: "p95", unit: " ms", best: "low" },
  { key: "p99", label: "p99", unit: " ms", best: "low" },
  { key: "fault_calls", label: "Calls to processor during fault", unit: "", best: "low" },
  { key: "throughput", label: "Successful req/s", unit: "", best: "high" },
  { key: "recovery_s", label: "Recovery", unit: " s", best: "low" },
];

export default function App() {
  const [scenarios, setScenarios] = useState<Record<string, Scenario>>({});
  const [selected, setSelected] = useState("slow_network");
  const [report, setReport] = useState<(Report & { history: History }) | null>(null);
  const [error, setError] = useState("");

  const refresh = useCallback(async () => {
    try {
      const data = await (await fetch("/api/runs/current")).json();
      setReport(data.scenario ? data : null);
      setError(data.error ?? "");
      return data;
    } catch {
      setError("Lab API unreachable");
      return null;
    }
  }, []);

  useEffect(() => {
    fetch("/api/scenarios").then((r) => r.json()).then(setScenarios).catch(() => setError("Lab API unreachable"));
  }, []);

  const running = !!report && !report.done;
  useEffect(() => {
    refresh();
    const timer = window.setInterval(refresh, running ? 400 : 3000);
    return () => window.clearInterval(timer);
  }, [refresh, running]);

  const run = async () => {
    const response = await fetch(`/api/runs/${selected}`, { method: "POST" }).catch(() => null);
    if (!response?.ok) return setError(response?.status === 409 ? "An experiment is already running" : "Could not start");
    refresh();
  };

  const shown = report?.scenario ?? selected;
  const inFault = running && report.elapsed >= report.fault_window[0] && report.elapsed < report.fault_window[1];
  const results = report ? POLICIES.map((p) => report.policies[p.id]) : [];

  return (
    <>
      <header className="top">
        <h1>Fault<em>Line</em></h1>
        <p>Resilience testbed for a payment service</p>
        <div className={`status ${inFault ? "hot" : ""}`}>
          {error || (inFault ? "Fault active" : running ? "Measuring" : report ? "Run complete" : "Ready")}
        </div>
      </header>
      <main>
        <section className="scenarios" aria-label="Fault scenario">
          {Object.entries(scenarios).map(([id, s]) => (
            <button key={id} className={selected === id ? "on" : ""} aria-pressed={selected === id} onClick={() => setSelected(id)}>
              <b>{s.title}</b>
              <span>{s.summary}</span>
            </button>
          ))}
          <button className="run" onClick={run} disabled={running}>
            {running ? `${Math.ceil(report.duration - report.elapsed)} s left` : "Run experiment"}
          </button>
          <div className="progress" style={{ transform: `scaleX(${report ? report.elapsed / report.duration : 0})` }} />
        </section>

        <section className="flow box" aria-label="Request path">
          <div className="hop"><b>Load generator</b><span>30 req/s per policy</span></div>
          <div className={`wire ${running ? "moving" : ""}`} />
          <div className="hop">
            <b>Go gateway</b>
            <span className={`circuit ${report?.breaker ?? "closed"}`}>Circuit {(report?.breaker ?? "closed").replace("_", " ")}</span>
          </div>
          <div className={`wire ${running ? "moving" : ""} ${inFault ? "broken" : ""}`} />
          <div className={`hop ${inFault ? "failing" : ""}`}><b>Payment processor</b><span>{inFault ? scenarios[shown]?.title : "Healthy"}</span></div>
        </section>

        <section className="cards">
          {POLICIES.map((p) => {
            const r = report?.policies[p.id];
            return (
              <article key={p.id} className="box" style={{ "--c": p.color } as React.CSSProperties}>
                <h3>{p.label}</h3>
                <p>{p.detail}</p>
                <strong>{r?.requests ? `${r.success_rate}%` : "-"}</strong>
                <span>requests succeeded</span>
                <dl>
                  <div><dt>p95</dt><dd>{r?.requests ? `${Math.round(r.p95)} ms` : "-"}</dd></div>
                  <div><dt>req/s</dt><dd>{r?.requests ? r.throughput : "-"}</dd></div>
                </dl>
              </article>
            );
          })}
        </section>

        <div className="charts">
          <Chart report={report} metric="success" title="Success rate" />
          <Chart report={report} metric="p95" title="Tail latency (p95)" />
        </div>

        <section className="box table">
          <h2>Comparison{report?.scenario ? `: ${scenarios[report.scenario]?.title ?? ""}` : ""}</h2>
          {!report ? (
            <p>Pick a fault and run an experiment. All four policies face it at the same time.</p>
          ) : (
            <div className="scroll">
              <table>
                <thead>
                  <tr><th>Policy</th>{COLUMNS.map((c) => <th key={c.key}>{c.label}</th>)}</tr>
                </thead>
                <tbody>
                  {POLICIES.map((p, i) => (
                    <tr key={p.id}>
                      <th><i style={{ background: p.color }} />{p.label}</th>
                      {COLUMNS.map((c) => {
                        const value = results[i][c.key];
                        const known = results.map((r) => r[c.key]).filter((v): v is number => v !== null);
                        const best = c.best === "high" ? Math.max(...known) : Math.min(...known);
                        return (
                          <td key={c.key} className={report.done && value === best && new Set(known).size > 1 ? "best" : ""}>
                            {value === null ? (report.done ? "not yet" : "-") : `${value}${c.unit}`}
                          </td>
                        );
                      })}
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          )}
        </section>
      </main>
    </>
  );
}
