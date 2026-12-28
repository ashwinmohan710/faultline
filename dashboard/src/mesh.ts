export interface Node { id: string; name: string; kind: "client" | "service" | "database"; x: number; y: number }
export interface Edge { id: string; from: string; to: string; delay_ms: number; loss: number; error: number; cut: boolean; policy: string }
export interface Wire { rps: number; ok: number; failed: number; rejected: number; breaker: "closed" | "open" | "half_open" }
export interface Topology { nodes: Node[]; edges: Edge[] }
export interface State extends Topology {
  wires: Record<string, Wire>;
  overall: { success: number | null; p95: number | null; rps: number };
}

export const W = 176;
export const H = 68;
export const POLICY: Record<string, string> = { none: "No protection", timeout: "Timeout", retry: "Retry", breaker: "Circuit breaker" };
export const faulty = (e: Edge) => e.cut || e.delay_ms > 0 || e.loss > 0 || e.error > 0;

/** Wires leave the right side of one box and enter the left side of the next. */
export function curve(a: Node, b: Node) {
  const p0 = { x: a.x + W, y: a.y + H / 2 };
  const p3 = { x: b.x, y: b.y + H / 2 };
  const bend = Math.max(50, Math.abs(p3.x - p0.x) / 2);
  const p1 = { x: p0.x + bend, y: p0.y };
  const p2 = { x: p3.x - bend, y: p3.y };
  const at = (t: number) => {
    const u = 1 - t;
    return {
      x: u * u * u * p0.x + 3 * u * u * t * p1.x + 3 * u * t * t * p2.x + t * t * t * p3.x,
      y: u * u * u * p0.y + 3 * u * u * t * p1.y + 3 * u * t * t * p2.y + t * t * t * p3.y,
    };
  };
  return { d: `M${p0.x},${p0.y} C${p1.x},${p1.y} ${p2.x},${p2.y} ${p3.x},${p3.y}`, at };
}
