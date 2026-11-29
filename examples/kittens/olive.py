import os
from pathlib import Path

from pydantic_ai import Agent
from pydantic_ai.models.openai import OpenAIChatModel
from pydantic_ai.providers.openai import OpenAIProvider

model = OpenAIChatModel(
    "qwen3:4b-instruct",
    provider=OpenAIProvider(base_url=os.environ["OLLAMA_BASE_URL"], api_key="ollama"),
)
agent = Agent(model, instructions="Use the inventory tool. Answer in one sentence.")


@agent.tool_plain
def inventory() -> dict[str, int]:
    """Return the number of boxes on each shelf."""
    stock = {"upper": 12, "lower": 7}
    print(f"Inventory: {stock}", flush=True)
    return stock


question = "How many boxes are on the two shelves combined?"
print(question, flush=True)
answer = agent.run_sync(question).output
Path("answer.txt").write_text(answer + "\n")
print(answer)
