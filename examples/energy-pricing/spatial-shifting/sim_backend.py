"""Replay token counts from `sim:<prompt_tokens>:<completion_tokens>` system messages.

Run with `just backend`.
"""

from __future__ import annotations

import time
import uuid

from fastapi import FastAPI
from pydantic import BaseModel


class Message(BaseModel):
    role: str
    content: str | list | None = None


class CompletionRequest(BaseModel):
    model: str = "sim"
    messages: list[Message] = []


def requested_usage(messages: list[Message]) -> tuple[int, int]:
    """Read the `sim:<prompt>:<completion>` directive out of the messages."""
    for message in messages:
        if isinstance(message.content, str) and message.content.startswith("sim:"):
            _, prompt, completion = message.content.split(":")
            return int(prompt), int(completion)
    return 0, 0


app = FastAPI(title="orla-simulated-backend-example")


@app.post("/v1/chat/completions")
def completions(request: CompletionRequest) -> dict:
    prompt_tokens, completion_tokens = requested_usage(request.messages)
    return {
        "id": f"chatcmpl-{uuid.uuid4().hex[:24]}",
        "object": "chat.completion",
        "created": int(time.time()),
        "model": request.model,
        "choices": [
            {
                "index": 0,
                "message": {"role": "assistant", "content": "{}"},
                "finish_reason": "stop",
            }
        ],
        "usage": {
            "prompt_tokens": prompt_tokens,
            "completion_tokens": completion_tokens,
            "total_tokens": prompt_tokens + completion_tokens,
        },
    }


@app.get("/healthz")
def healthz() -> dict[str, str]:
    return {"status": "ok"}
