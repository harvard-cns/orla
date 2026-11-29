"""Run a Pydantic Deep Agents tool loop through one Orla stage.

Run with `just run`. Environment: ORLA_BASE_URL.
"""

from __future__ import annotations

import os
from typing import Literal
from uuid import uuid4

from pydantic_ai.messages import ModelResponse
from pydantic_ai.models.openai import OpenAIChatModel, OpenAIChatModelSettings
from pydantic_ai.providers.openai import OpenAIProvider
from pydantic_ai.usage import UsageLimits
from pydantic_deep import DeepAgentDeps, create_deep_agent


def lookup_price(item: Literal["notebook", "pen"]) -> int:
    """Look up the current catalog price in cents."""
    return {"notebook": 450, "pen": 125}[item]


def main() -> None:
    provider = OpenAIProvider(
        base_url=os.environ.get("ORLA_BASE_URL", "http://localhost:8081/v1"),
        api_key="orla",
    )
    run_id = str(uuid4())
    model = OpenAIChatModel(
        "orla",
        provider=provider,
        settings=OpenAIChatModelSettings(
            extra_headers={"X-Orla-Stage": "catalog", "X-Orla-Workflow-Run": run_id},
        ),
    )
    agent = create_deep_agent(
        model,
        instructions="Look up each item before answering. Give the total in dollars.",
        tools=[lookup_price],
        workspace=False,
        include_filesystem=False,
        include_subagents=False,
        include_skills=False,
        include_memory=False,
        include_monitoring=False,
        include_history_archive=False,
        web_search=False,
        web_fetch=False,
        context_manager=False,
        cost_tracking=False,
        thinking=False,
    )
    result = agent.run_sync(
        "How much do one notebook and two pens cost?",
        deps=DeepAgentDeps(),
        usage_limits=UsageLimits(request_limit=6, tool_calls_limit=4),
    )
    print(result.output)
    print(f"Workflow run: {run_id}")
    for message in result.all_messages():
        if isinstance(message, ModelResponse) and message.provider_response_id:
            print(f"Completion ID: {message.provider_response_id}")


if __name__ == "__main__":
    main()
