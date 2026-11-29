"""Admit the highest-priority request. Break ties by longest wait.

Run with `just run`.
"""

from __future__ import annotations

from fastapi import FastAPI
from pydantic import BaseModel

app = FastAPI(title="orla-scheduler-example")


class BackendView(BaseModel):
    name: str
    capacity: int
    inflight: int
    queue_depth: int


class PendingRequest(BaseModel):
    id: str
    stage: str = ""
    model: str = ""
    tags: dict[str, str] = {}
    enqueued_at: str = ""
    wait_ms: int = 0


class ScheduleRequest(BaseModel):
    backend: BackendView
    pending: list[PendingRequest]


class ScheduleResponse(BaseModel):
    next: str


def _priority(req: PendingRequest) -> int:
    """Read tags["priority"] as an int, defaulting to 0 when absent or
    unparseable so a missing tag never crashes a decision."""
    raw = req.tags.get("priority", "0")
    try:
        return int(raw)
    except ValueError:
        return 0


@app.post("/v1/schedule/next", response_model=ScheduleResponse)
def schedule_next(body: ScheduleRequest) -> ScheduleResponse:
    # Orla requests a decision only for a nonempty queue.
    best = max(body.pending, key=lambda r: (_priority(r), r.wait_ms))
    return ScheduleResponse(next=best.id)


@app.get("/healthz")
def healthz() -> dict[str, str]:
    return {"status": "ok"}
