# Run a managed agent in a kitten

Use `orlactl` from your machine to start an agent on an Orla worker. The worker keeps the agent's files between commands. The first example uses the Pydantic AI test model and needs no inference credentials.

Set `ORLA_ADDR` and `ORLA_KITTEN_TOKEN` for your deployment. Run the commands below from your local terminal. See the [Kittens guide](https://orlaserver.github.io/docs/#/kittens) for server setup.

Create a kitten named `olive` for the examples.

```bash
orlactl kitten create olive
```

Update the package index in the kitten.

```bash
orlactl kitten exec olive -- apt-get update
```

Install Git so you can clone the examples.

```bash
orlactl kitten exec olive -- apt-get install -y git
```

Clone Orla inside the kitten to get both agent scripts.

```bash
orlactl kitten exec olive -- git clone --depth 1 https://github.com/harvard-cns/orla.git /tmp/orla
```

Install Pydantic AI for the [status agent](agent.py).

```bash
orlactl kitten exec olive -- python -m pip install pydantic-ai-slim
```

Run the agent on the worker. Expect `kitten online`.

```bash
orlactl kitten exec olive -- python /tmp/orla/examples/kittens/agent.py
```

Read the saved result in a separate call after the agent exits.

```bash
orlactl kitten exec olive -- cat /tmp/agent-result
```

## Run the local model demo

Start with the `olive` kitten from the setup above. On your Ollama host, download the model.

```bash
ollama pull qwen3:4b-instruct
```

Set the Ollama endpoint in your local shell. Use an address reachable from inside Olive. For the recording we ran Ollama on the Docker host.

```bash
export OLLAMA_BASE_URL=http://host.docker.internal:11434/v1
```

Install Pydantic AI with OpenAI-compatible model support inside Olive.

```bash
orlactl kitten exec olive -- python -m pip install 'pydantic-ai-slim[openai]'
```

Run the [inventory agent](olive.py) from the repository you cloned inside Olive. Check the tool output for the shelf counts and the answer for their sum.

```bash
orlactl kitten exec --env OLLAMA_BASE_URL olive -- python /tmp/orla/examples/kittens/olive.py
```

Save the checkpoint ID in your local shell.

```bash
checkpoint=$(orlactl kitten checkpoint olive)
```

Remove the answer from Olive.

```bash
orlactl kitten exec olive -- rm answer.txt
```

Restore the saved filesystem.

```bash
orlactl kitten restore olive "$checkpoint"
```

Read the original answer.

```bash
orlactl kitten exec olive -- cat answer.txt
```

## Run a tool loop through an Orla stage

To run the [catalog agent](../react/README.md) in the same kitten, first map the `catalog` stage to a Chat Completions backend with tool support. Export `ORLA_BASE_URL` locally with the inference URL reachable from the kitten, including `/v1`.

Install uv in the kitten to run the catalog agent with its locked dependencies.

```bash
orlactl kitten exec olive -- python -m pip install uv
```

Run the tool loop. Expect a total of $7.00 and a run ID you can use to inspect the model calls in Orla.

```bash
orlactl kitten exec --env ORLA_BASE_URL olive -- uv run --directory /tmp/orla/examples/react --locked run.py
```

## Clean up

Delete the kitten and its saved files when you finish.

```bash
orlactl kitten rm olive
```
