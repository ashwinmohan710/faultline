import { useState } from "react";
import { POLICIES, type Report } from "./types";

const W = 1000;
const H = 220;

export default function Chart({ report, metric, title }: { report: Report | null; metric: "success" | "p95"; title: string }) {
  const [hover, setHover] = useState<number | null>(null);
  const duration = report?.duration ?? 15;
  const [from, to] = report?.fault_window ?? [4, 9];
  const all = report ? Object.values(report.policies).flatMap((p) => p.timeline.map((x) => x[metric])) : [];
  const max = metric === "success" ? 100 : Math.max(500, Math.ceil(Math.max(0, ...all) / 500) * 500);
  const x = (t: number) => (t / duration) * W;
  const y = (v: number) => H - 4 - (v / max) * (H - 8);
  const unit = metric === "success" ? "%" : " ms";

  return (
    <figure className="box">
      <figcaption>
        <h2>{title}</h2>
        <span>{hover === null ? "Hover to read values" : `at ${hover.toFixed(1)} s`}</span>
      </figcaption>
      <div className="chart">
        <div className="yaxis"><span>{max}{unit}</span><span>{max / 2}{unit}</span><span>0</span></div>
        <div
          className="canvas"
          onMouseLeave={() => setHover(null)}
          onMouseMove={(e) => {
            const box = e.currentTarget.getBoundingClientRect();
            setHover(Math.round((((e.clientX - box.left) / box.width) * duration) * 2) / 2);
          }}
        >
          <svg viewBox={`0 0 ${W} ${H}`} preserveAspectRatio="none" role="img" aria-label={title}>
            <rect className="window" x={x(from)} width={x(to) - x(from)} y="0" height={H} />
            {[0, max / 2, max].map((v) => <line key={v} className="grid" x1="0" x2={W} y1={y(v)} y2={y(v)} />)}
            {report && POLICIES.map((p) => (
              <polyline key={p.id} stroke={p.color} points={report.policies[p.id].timeline.map((pt) => `${x(pt.t + 0.25)},${y(pt[metric])}`).join(" ")} />
            ))}
            {hover !== null && <line className="cursor" x1={x(hover)} x2={x(hover)} y1="0" y2={H} />}
          </svg>
          <span className="flag" style={{ left: `${(from / duration) * 100}%` }}>fault on</span>
          {hover !== null && report && (
            <div className="tip" style={hover > duration / 2 ? { right: `${100 - (hover / duration) * 100}%` } : { left: `${(hover / duration) * 100}%` }}>
              {POLICIES.map((p) => {
                const point = report.policies[p.id].timeline.find((pt) => Math.abs(pt.t - Math.floor(hover * 2) / 2) < 0.01);
                return <span key={p.id}><i style={{ background: p.color }} />{p.label}<b>{point ? `${point[metric]}${unit}` : "-"}</b></span>;
              })}
            </div>
          )}
        </div>
      </div>
    </figure>
  );
}
