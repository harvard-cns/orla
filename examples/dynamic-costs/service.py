"""Serve alternating off-peak and peak token prices.

Run with `just run`. Environment: INPUT_COST, OUTPUT_COST, PERIOD, PEAK_MULTIPLIER.
"""

from __future__ import annotations

import os
import time

from fastapi import FastAPI
from pydantic import BaseModel

INPUT_COST = float(os.environ.get("INPUT_COST", "0.10"))
OUTPUT_COST = float(os.environ.get("OUTPUT_COST", "0.40"))
PERIOD = float(os.environ.get("PERIOD", "120"))
PEAK_MULTIPLIER = float(os.environ.get("PEAK_MULTIPLIER", "4.0"))

app = FastAPI(title="orla-cost-source-example")


class Price(BaseModel):
    """The cost-source contract Orla polls for."""

    input_cost_per_mtoken: float
    output_cost_per_mtoken: float


@app.get("/", response_model=Price)
def price() -> Price:
    peak = (time.time() % PERIOD) >= PERIOD / 2
    factor = PEAK_MULTIPLIER if peak else 1.0
    return Price(
        input_cost_per_mtoken=round(INPUT_COST * factor, 6),
        output_cost_per_mtoken=round(OUTPUT_COST * factor, 6),
    )


@app.get("/healthz")
def healthz() -> dict[str, str]:
    return {"status": "ok"}
