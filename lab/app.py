import asyncio
import os
from pathlib import Path

import httpx
from fastapi import FastAPI, HTTPException, Request, Response
from fastapi.staticfiles import StaticFiles

from lab.runner import Run, execute
from lab.scenarios import SCENARIOS

STATIC_DIR = os.environ.get("STATIC_DIR", "dashboard/dist")
MESH_URL = os.environ.get("MESH_URL", "http://localhost:9100")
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


async def mesh(method: str, path: str, body: bytes | None = None) -> Response:
    """Pass sandbox calls through to the Go mesh service."""
    try:
        async with httpx.AsyncClient(base_url=MESH_URL, timeout=5) as client:
            reply = await client.request(method, path, content=body)
    except httpx.HTTPError as exc:
        raise HTTPException(502, "sandbox service unreachable") from exc
    return Response(reply.content, reply.status_code, media_type=reply.headers.get("content-type"))


@app.get("/api/mesh/state")
async def mesh_state() -> Response:
    return await mesh("GET", "/state")


@app.put("/api/mesh/topology")
async def mesh_topology(request: Request) -> Response:
    return await mesh("PUT", "/topology", await request.body())


@app.post("/api/mesh/reset")
async def mesh_reset() -> Response:
    return await mesh("POST", "/reset")


if Path(STATIC_DIR).is_dir():
    app.mount("/", StaticFiles(directory=STATIC_DIR, html=True), name="dashboard")
