import asyncio
import os
from pathlib import Path

from fastapi import FastAPI, HTTPException
from fastapi.staticfiles import StaticFiles

from lab.runner import Run, execute
from lab.scenarios import SCENARIOS

STATIC_DIR = os.environ.get("STATIC_DIR", "dashboard/dist")
app = FastAPI(title="FaultLine Lab", version="1.0.0")
app.state.run = None
app.state.task = None
app.state.history = {}


@app.get("/health")
def health() -> dict[str, str]:
    return {"status": "ok"}


@app.get("/api/scenarios")
def scenarios() -> dict:
    return SCENARIOS


@app.post("/api/runs/{scenario}", status_code=202)
async def start(scenario: str) -> dict[str, str]:
    if scenario not in SCENARIOS:
        raise HTTPException(404, "unknown scenario")
    if app.state.run and not app.state.run.done:
        raise HTTPException(409, "an experiment is already running")
    app.state.run = Run(scenario)
    app.state.task = asyncio.create_task(execute(app.state.run))
    return {"status": "started"}


@app.get("/api/runs/current")
async def current() -> dict:
    run = app.state.run
    if run is None:
        return {"scenario": None}
    report = run.report()
    if run.done and not run.error:
        app.state.history[run.scenario] = {
            name: {k: v for k, v in data.items() if k != "timeline"}
            for name, data in report["policies"].items()
        }
    return report | {"history": app.state.history}


if Path(STATIC_DIR).is_dir():
    app.mount("/", StaticFiles(directory=STATIC_DIR, html=True), name="dashboard")
