import Benchmark from "./Benchmark";
import Sandbox from "./Sandbox";

export default function App() {
  return (
    <>
      <header className="top">
        <h1>Fault<em>Line</em></h1>
        <p>Break a payment system and watch it cope</p>
      </header>
      <main className="split">
        <section className="pane" aria-label="Sandbox">
          <Sandbox />
        </section>
        <section className="pane compare" aria-label="Policy comparison">
          <h2>Policy comparison</h2>
          <Benchmark />
        </section>
      </main>
    </>
  );
}
