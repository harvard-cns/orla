from pathlib import Path

from pydantic_ai import Agent
from pydantic_ai.models.test import TestModel

agent = Agent(TestModel(custom_output_text="kitten online"))
result = agent.run_sync("Report status")
Path("/tmp/agent-result").write_text(result.output)
print(result.output)
