import { useCallback, useEffect, useRef, useState } from "react";
import { curve, faulty, H, POLICY, W, type Edge, type Node, type State, type Topology } from "./mesh";
import Traffic from "./Traffic";

const PALETTE = [
  { name: "Payments", kind: "service" },
  { name: "Inventory", kind: "service" },
  { name: "Bank", kind: "service" },
  { name: "Fraud check", kind: "service" },
  { name: "Stock DB", kind: "database" },
] as const;

export default function Sandbox() {
  const [state, setState] = useState<State | null>(null);
  const [selected, setSelected] = useState("");
  const [message, setMessage] = useState("");
  const [drag, setDrag] = useState<{ id: string; dx: number; dy: number; x: number; y: number } | null>(null);
  const [wiring, setWiring] = useState<{ from: string; x: number; y: number } | null>(null);
  const svg = useRef<SVGSVGElement>(null);
  const [resetting, setResetting] = useState(false);
  const editing = useRef(0); // ignores poll results that started before an edit

  const refresh = useCallback(async () => {
    const version = editing.current;
    try {
      const response = await fetch("/api/mesh/state", { signal: AbortSignal.timeout(4000) });
      if (!response.ok) throw new Error();
      const next = (await response.json()) as State;
      if (version === editing.current) setState(next);
    } catch {
      setMessage("Sandbox service unreachable");
    }
  }, []);

  useEffect(() => {
    refresh();
    const timer = window.setInterval(refresh, 600);
    return () => window.clearInterval(timer);
  }, [refresh]);

  const save = useCallback(async (next: Topology) => {
    editing.current++;
    setState((s) => (s ? { ...s, ...next } : s));
    const response = await fetch("/api/mesh/topology", {
      method: "PUT",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ nodes: next.nodes, edges: next.edges }),
    }).catch(() => null);
    setMessage(response?.ok ? "" : ((await response?.text()) || "Could not apply that change").trim());
    editing.current++;
    await refresh();
  }, [refresh]);

  const reset = async () => {
    setResetting(true);
    editing.current++;
    await fetch("/api/mesh/reset", { method: "POST" }).catch(() => null);
    editing.current++;
    setSelected("");
    setMessage("");
    await refresh();
    setResetting(false);
  };

  const point = (e: React.PointerEvent) => {
    const matrix = svg.current!.getScreenCTM()!.inverse();
    return new DOMPoint(e.clientX, e.clientY).matrixTransform(matrix);
  };

  if (!state) return <p className="loading">{message || "Starting the sandbox"}</p>;

  const nodes = state.nodes.map((n) => (drag?.id === n.id ? { ...n, x: drag.x, y: drag.y } : n));
  const byId = new Map(nodes.map((n) => [n.id, n]));
  const edge = state.edges.find((e) => e.id === selected);
  const node = state.nodes.find((n) => n.id === selected);
  const update = (id: string, patch: Partial<Edge>) =>
    save({ nodes: state.nodes, edges: state.edges.map((e) => (e.id === id ? { ...e, ...patch } : e)) });

  const move = (e: React.PointerEvent) => {
    if (!drag && !wiring) return;
    const p = point(e);
    if (drag) setDrag({ ...drag, x: Math.min(1000 - W, Math.max(0, p.x - drag.dx)), y: Math.min(560 - H, Math.max(0, p.y - drag.dy)) });
    if (wiring) setWiring({ ...wiring, x: p.x, y: p.y });
  };

  const release = (e: React.PointerEvent) => {
    if (drag) {
      const moved = state.nodes.map((n) => (n.id === drag.id ? { ...n, x: drag.x, y: drag.y } : n));
      save({ nodes: moved, edges: state.edges });
      setDrag(null);
    }
    if (wiring) {
      const p = point(e);
      const target = nodes.find((n) => p.x >= n.x - 12 && p.x <= n.x + W && p.y >= n.y && p.y <= n.y + H);
      if (target && target.id !== wiring.from) {
        const id = `w${Date.now().toString(36)}`;
        save({ nodes: state.nodes, edges: [...state.edges, { id, from: wiring.from, to: target.id, delay_ms: 0, loss: 0, error: 0, cut: false, policy: "retry" }] });
      }
      setWiring(null);
    }
  };

  const add = (name: string, kind: Node["kind"]) => {
    const id = `n${Date.now().toString(36)}`;
    const k = state.nodes.length;
    save({ nodes: [...state.nodes, { id, name, kind, x: 250 + ((k * 130) % 560), y: 480 - ((k * 37) % 60) }], edges: state.edges });
    setSelected(id);
  };

  const remove = () => {
    save({ nodes: state.nodes.filter((n) => n.id !== selected), edges: state.edges.filter((e) => e.id !== selected && e.from !== selected && e.to !== selected) });
    setSelected("");
  };

  const chaos = (ids: string[], patch: Partial<Edge>) =>
    save({ nodes: state.nodes, edges: state.edges.map((e) => (ids.includes(e.id) ? { ...e, ...patch } : e)) });
  const into = (name: string) => state.edges.filter((e) => byId.get(e.to)?.name === name).map((e) => e.id);
  const { success, p95 } = state.overall;

  return (
    <div className="sandbox">
      <div className="toolbar">
        <div className="group">
          <span>Add</span>
          {PALETTE.map((p) => <button disabled={resetting} key={p.name} onClick={() => add(p.name, p.kind)}>{p.name}</button>)}
        </div>
        <div className="group">
          <span>Break</span>
          <button disabled={resetting} onClick={() => chaos(into("Payments").slice(0, 1), { cut: true })}>Cut one Payments wire</button>
          <button disabled={resetting} onClick={() => chaos(into("Bank"), { delay_ms: 200 })}>Slow the Bank</button>
          <button disabled={resetting} onClick={() => chaos(into("Stock DB"), { error: 0.5 })}>Flaky database</button>
          <button disabled={resetting} onClick={reset}>Reset</button>
        </div>
      </div>
      <div className="stage">
        <svg ref={svg} viewBox="0 0 1000 560" onPointerMove={move} onPointerUp={release} onPointerLeave={release} onPointerDown={() => setSelected("")}>
          {state.edges.map((e) => {
            const a = byId.get(e.from);
            const b = byId.get(e.to);
            if (!a || !b) return null;
            const path = curve(a, b);
            const mid = path.at(0.5);
            return (
              <g key={e.id} className={`wire ${faulty(e) ? "faulty" : ""} ${e.cut ? "cut" : ""} ${selected === e.id ? "picked" : ""}`} role="button" tabIndex={0} aria-label={`Wire ${a.name} to ${b.name}`}
                onPointerDown={(ev) => { ev.stopPropagation(); setSelected(e.id); }} onKeyDown={(ev) => ev.key === "Enter" && setSelected(e.id)}>
                <path className="hit" d={path.d} />
                <path className="line" d={path.d} />
                {e.cut && <path className="slash" d={`M${mid.x - 9},${mid.y - 12} l8,24 M${mid.x + 1},${mid.y - 12} l8,24`} />}
              </g>
            );
          })}
          <Traffic state={{ ...state, nodes }} />
          {state.edges.map((e) => {
            const a = byId.get(e.from);
            const b = byId.get(e.to);
            if (!a || !b) return null;
            const mid = curve(a, b).at(0.5);
            const wire = state.wires[e.id];
            const open = wire?.breaker === "open";
            const label = e.cut ? "cut" : [e.delay_ms ? `+${e.delay_ms} ms` : "", e.loss ? `${Math.round(e.loss * 100)}% lost` : "", e.error ? `${Math.round(e.error * 100)}% errors` : ""].filter(Boolean).join(", ");
            const text = [label, open ? "breaker open" : ""].filter(Boolean).join(" | ");
            return text && <text key={e.id} className="tag" x={mid.x} y={mid.y - 18}>{text}</text>;
          })}
          {wiring && <line className="draft" x1={byId.get(wiring.from)!.x + W} y1={byId.get(wiring.from)!.y + H / 2} x2={wiring.x} y2={wiring.y} />}
          {nodes.map((n) => {
            const incoming = state.edges.filter((e) => e.to === n.id).map((e) => state.wires[e.id]).filter(Boolean);
            const ok = incoming.reduce((s, w) => s + w.ok, 0);
            const bad = incoming.reduce((s, w) => s + w.failed + w.rejected, 0);
            const health = n.kind === "client" || ok + bad === 0 ? "idle" : bad / (ok + bad) > 0.5 ? "bad" : bad / (ok + bad) > 0.08 ? "warn" : "good";
            return (
              <g key={n.id} className={`node ${n.kind} ${health} ${selected === n.id ? "picked" : ""}`} transform={`translate(${n.x},${n.y})`}
                onPointerDown={(ev) => { ev.stopPropagation(); const p = point(ev); setSelected(n.id); setDrag({ id: n.id, dx: p.x - n.x, dy: p.y - n.y, x: n.x, y: n.y }); }}>
                <rect width={W} height={H} />
                <circle className="lamp" cx="18" cy="24" r="6" />
                <text className="title" x="34" y="30">{n.name}</text>
                <text className="sub" x="16" y="52">
                  {n.kind === "client" ? `${state.overall.rps.toFixed(0)} requests/s` : ok + bad ? `${Math.round((100 * ok) / (ok + bad))}% of calls ok` : "No traffic"}
                </text>
                {n.kind !== "database" && (
                  <circle className="port" cx={W} cy={H / 2} r="9" aria-label={`Drag to connect from ${n.name}`}
                    onPointerDown={(ev) => { ev.stopPropagation(); const p = point(ev); setWiring({ from: n.id, x: p.x, y: p.y }); }} />
                )}
              </g>
            );
          })}
        </svg>
        <div className="scoreboard">
          <div><span>Success</span><b className={success !== null && success < 95 ? "low" : ""}>{success === null ? "-" : `${success.toFixed(0)}%`}</b></div>
          <div><span>p95 latency</span><b>{p95 === null ? "-" : `${Math.round(p95)} ms`}</b></div>
        </div>
        {edge && (
          <aside className="inspector">
            <header><b>{byId.get(edge.from)?.name} to {byId.get(edge.to)?.name}</b><button onClick={() => setSelected("")} aria-label="Close">x</button></header>
            <label>Policy
              <select value={edge.policy} onChange={(e) => update(edge.id, { policy: e.target.value })}>
                {Object.entries(POLICY).map(([k, v]) => <option key={k} value={k}>{v}</option>)}
              </select>
            </label>
            {([["delay_ms", "Delay", 0, 1500, 50, " ms"], ["loss", "Requests lost", 0, 1, 0.05, "%"], ["error", "Errors", 0, 1, 0.05, "%"]] as const).map(([key, label, min, max, step, unit]) => (
              <label key={key}>{label}
                <output>{unit === "%" ? Math.round(edge[key] * 100) : edge[key]}{unit}</output>
                <input type="range" min={min} max={max} step={step} value={edge[key]} onChange={(e) => update(edge.id, { [key]: Number(e.target.value) })} />
              </label>
            ))}
            <div className="buttons">
              <button onClick={() => update(edge.id, { cut: !edge.cut })}>{edge.cut ? "Repair wire" : "Cut wire"}</button>
              <button onClick={remove}>Delete</button>
            </div>
          </aside>
        )}
        {node && node.kind !== "client" && (
          <aside className="inspector small">
            <header><b>{node.name}</b><button onClick={() => setSelected("")} aria-label="Close">x</button></header>
            <p>Boxes with the same name act as replicas of one service.</p>
            <div className="buttons"><button onClick={remove}>Delete service</button></div>
          </aside>
        )}
      </div>
      <p className="help" role="status">{message || "Drag boxes to arrange them. Drag from a box's right-hand dot to connect it. Click a wire to damage it or change its protection."}</p>
    </div>
  );
}
