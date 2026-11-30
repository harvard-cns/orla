# /// script
# requires-python = ">=3.11"
# dependencies = ["pydantic-ai-slim[openai]==2.77.0", "sprites-py==0.7.2"]
# ///
import os

from pydantic_ai import Agent
from sprites import SpritesClient

client = SpritesClient(
    token=os.environ["SPRITE_TOKEN"],
    base_url=os.getenv("SPRITE_BASE_URL", "https://api.sprites.dev"),
)
sandbox = client.sprite(os.environ["SPRITE_NAME"])
agent = Agent("ollama:qwen3:4b-instruct")


@agent.tool_plain
def linux_release() -> str:
    """Read the Linux distribution installed in the sandbox."""
    release = (sandbox.filesystem("/etc") / "os-release").read_text()
    print(release.splitlines()[0], flush=True)
    return release


result = agent.run_sync("Use linux_release to identify my sandbox OS. Answer in one sentence.")
print(result.output)
