export interface Point { t: number; p95: number; success: number }
export interface Result {
  requests: number;
  success_rate: number;
  fault_success_rate: number;
  fault_calls: number;
  throughput: number;
  p50: number;
  p95: number;
  p99: number;
  recovery_s: number | null;
  timeline: Point[];
}
export interface Report {
  scenario: string | null;
  elapsed: number;
  duration: number;
  fault_window: [number, number];
  done: boolean;
  error: string | null;
  breaker: "closed" | "open" | "half_open";
  policies: Record<string, Result>;
}
export interface Scenario { title: string; summary: string }

export const POLICIES = [
  { id: "none", label: "No protection", detail: "Waits up to 5 s", color: "#8a8a84" },
  { id: "timeout", label: "Timeout", detail: "Gives up at 250 ms", color: "#2f6bff" },
  { id: "retry", label: "Timeout + retry", detail: "3 attempts, jittered backoff", color: "#0c9b6a" },
  { id: "breaker", label: "Circuit breaker", detail: "Timeout, retry and fail fast", color: "#ff5a1f" },
];
