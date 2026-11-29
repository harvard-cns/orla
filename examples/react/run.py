"""Run a PydanticAI tool loop through one Orla stage."""

import os
from typing import Literal
from uuid import uuid4

from pydantic_ai import Agent
from pydantic_ai.messages import ModelResponse
from pydantic_ai.models.openai import OpenAIChatModel, OpenAIChatModelSettings
from pydantic_ai.providers.openai import OpenAIProvider
from pydantic_ai.usage import UsageLimits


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
    agent = Agent(
        model,
        instructions="Look up each item before answering. Give the total in dollars.",
    )
    agent.tool_plain(lookup_price)
    result = agent.run_sync(
        "How much do one notebook and two pens cost?",
        usage_limits=UsageLimits(request_limit=6, tool_calls_limit=4),
    )
    print(result.output)
    print(f"Workflow run: {run_id}")
    for message in result.all_messages():
        if isinstance(message, ModelResponse) and message.provider_response_id:
            print(f"Completion ID: {message.provider_response_id}")


if __name__ == "__main__":
    main()
