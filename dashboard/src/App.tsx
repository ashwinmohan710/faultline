import { useState } from "react";
import Benchmark from "./Benchmark";
import Sandbox from "./Sandbox";

export default function App() {
  const [drawer, setDrawer] = useState(false);
  return (
    <>
      <header className="top">
        <h1>Fault<em>Line</em></h1>
        <p>Break a payment system and watch it cope</p>
        <button className="open" onClick={() => setDrawer(true)}>Compare policies</button>
      </header>
      <Sandbox />
      <aside className={`drawer ${drawer ? "shown" : ""}`} aria-label="Policy comparison" aria-hidden={!drawer}>
        <header><h2>Policy comparison</h2><button onClick={() => setDrawer(false)}>Close</button></header>
        {drawer && <Benchmark />}
      </aside>
    </>
  );
}
