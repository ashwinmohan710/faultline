import { useEffect, useRef } from "react";
import { curve, type State } from "./mesh";

interface Dot { wire: string; t: number; fate: "ok" | "failed" | "rejected"; fall: number; el: SVGCircleElement }

/** Animated requests, spawned at each wire's measured rate and outcome mix. */
export default function Traffic({ state }: { state: State }) {
  const layer = useRef<SVGGElement>(null);
  const latest = useRef(state);
  latest.current = state;

  useEffect(() => {
    if (window.matchMedia("(prefers-reduced-motion: reduce)").matches) return;
    const dots: Dot[] = [];
    const due: Record<string, number> = {};
    let previous = performance.now();
    let frame = 0;
    const tick = (now: number) => {
      const dt = Math.min(0.05, (now - previous) / 1000);
      previous = now;
      const { nodes, edges, wires } = latest.current;
      const byId = new Map(nodes.map((n) => [n.id, n]));
      for (const edge of edges) {
        const wire = wires[edge.id];
        if (!wire) continue;
        const total = wire.ok + wire.failed + wire.rejected;
        due[edge.id] = (due[edge.id] ?? Math.random()) + dt * Math.min(12, total / 3);
        while (due[edge.id] >= 1 && dots.length < 400) {
          due[edge.id] -= 1;
          const roll = Math.random() * total;
          const fate = roll < wire.ok ? "ok" : roll < wire.ok + wire.failed ? "failed" : "rejected";
          const el = document.createElementNS("http://www.w3.org/2000/svg", "circle");
          el.setAttribute("r", "5");
          el.setAttribute("class", `dot ${fate}`);
          layer.current?.appendChild(el);
          dots.push({ wire: edge.id, t: 0, fate, fall: 0, el });
        }
      }
      for (let i = dots.length - 1; i >= 0; i--) {
        const dot = dots[i];
        const edge = edges.find((e) => e.id === dot.wire);
        const from = edge && byId.get(edge.from);
        const to = edge && byId.get(edge.to);
        // Failed requests stop part way (at the break if cut) and drop off the wire.
        const stop = dot.fate === "ok" ? 1 : dot.fate === "rejected" ? 0.12 : 0.5;
        if (dot.t < stop) dot.t = Math.min(stop, dot.t + dt / (0.8 + (edge?.delay_ms ?? 0) / 350));
        else if (dot.fate !== "ok") dot.fall += dt;
        if (!from || !to || (dot.fate === "ok" && dot.t >= 1) || dot.fall > 0.6) {
          dot.el.remove();
          dots.splice(i, 1);
          continue;
        }
        const p = curve(from, to).at(dot.t);
        dot.el.setAttribute("cx", String(p.x));
        dot.el.setAttribute("cy", String(p.y + 90 * dot.fall * dot.fall));
        dot.el.setAttribute("opacity", String(1 - dot.fall / 0.6));
      }
      frame = requestAnimationFrame(tick);
    };
    frame = requestAnimationFrame(tick);
    return () => {
      cancelAnimationFrame(frame);
      dots.forEach((d) => d.el.remove());
    };
  }, []);

  return <g ref={layer} pointerEvents="none" />;
}
