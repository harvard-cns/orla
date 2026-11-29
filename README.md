<p align="center">
  <img src="share/orla_banner_no_caption.png" alt="Orla" width="500">
</p>

<p align="center">
  <a href="https://goreportcard.com/report/github.com/harvard-cns/orla"><img src="https://img.shields.io/badge/go%20report-A+-brightgreen.svg?style=flat" alt="Go Report Card"></a>
  <a href="https://www.bestpractices.dev/projects/6573"><img src="https://www.bestpractices.dev/projects/6573/badge" alt="OpenSSF Best Practices"></a>
  <a href="https://github.com/harvard-cns/orla/actions/workflows/ci.yml"><img src="https://github.com/harvard-cns/orla/actions/workflows/ci.yml/badge.svg" alt="CI"></a>
  <a href="https://codecov.io/gh/harvard-cns/orla"><img src="https://codecov.io/gh/harvard-cns/orla/branch/main/graph/badge.svg" alt="Codecov"></a>
</p>

Orla is a runtime-adaptive execution layer for agents. You can use Orla to
monitor production runs, test changes to how agents execute, and measure
whether those changes improve results.

For example, suppose you run a research agent to answer a question. You
can label calls that find sources `search` and calls that write the response
`answer`. Give the calls for that question the same run ID. You can then
inspect them together and compare latency and cost by stage. Enable capture
to see the request and response bodies.

If most of the cost comes from writing the answer, you can test a cheaper
model for that stage. Running the same questions with each model gives you
a basis for comparing cost, latency, and answer quality before you update
the backend in Orla.

![An agent harness sends requests through Orla to inference backends. An optimizer reads metrics and updates execution policies.](share/orla-architecture.png)

You can also use Orla as a research testbed. Replay a fixed workload to
study an execution policy under controlled conditions. For example, you
can test how different queue priorities affect latency under load.

<p align="center">
  <a href="https://seas.harvard.edu/"><img src="share/harvard_university_logo.svg" alt="Harvard University" width="360"></a>
</p>

<p align="center">
  Orla is a project of Dr. <a href="https://seas.harvard.edu/person/minlan-yu">Minlan Yu</a>'s lab at <a href="https://seas.harvard.edu/">Harvard SEAS</a>.
</p>

## Contributing

We welcome any and all open-source contributions to orla. Orla is designed to be a community-focused project and runs on individual contributions from amazing people around the world. This [document](CONTRIBUTING.md) provides guidelines and instructions for contributing to the project.

## Getting started

Install the Orla daemon with Go 1.27.4 or later.

```bash
go install github.com/harvard-cns/orla/cmd/orla@latest
```

To start Orla, register a backend, and send your first request, follow the
[quickstart](docs/quickstart.md). For a tool-calling agent that uses Orla,
run the [Pydantic Deep Agents example](examples/react/README.md).

## Kittens

Kittens are fungible workers for agents. Each kitten provides a Linux sandbox on your infrastructure. You can checkpoint an agent’s disk state, restore it on a replacement worker, and restart the agent under the same kitten name. Kittens is an open-source alternative to [Fly.io’s Sprites](https://fly.io/sprites/).

The proposed pool uses that same principle to let more agents share fewer workers. In the figure, four agents share three slots. Save Olive’s state and stop it, then start Hazel in slot 2 using Hazel’s own checkpoint. Luna and Cleo keep running. Operators can make this swap manually on an OpenSandbox worker. Orla does not yet schedule the swap automatically.

![Hazel replaces Olive in slot 2. All three slots are occupied in both turns.](share/kitten-pool.png)

In the [terminal demo](examples/kittens/README.md#run-the-local-model-demo), we run a Pydantic AI agent in Olive with Qwen on local Ollama. It looks up the shelf inventory and saves its answer. We checkpoint Olive, delete the answer, then restore the checkpoint and read the answer back.

<p align="center">
  <img src="share/kittens.gif" alt="Terminal recording of an inventory lookup with local Qwen and recovery of the saved answer" width="820">
</p>

To try it yourself, [connect to Orla](https://orlaserver.github.io/docs/#/kittens?id=connect-to-orla) and [run a managed agent](https://orlaserver.github.io/docs/#/agent-examples?id=managed-agents-in-kittens). If you already use Sprites, follow the [migration guide](https://orlaserver.github.io/docs/#/kittens?id=migrate-an-existing-sprites-application-to-kittens).

## Citation

Use this BibTeX entry to cite the Orla demo paper in your research.
[Orla demo paper](https://arxiv.org/abs/2603.13605)

```bibtex
@misc{shahout2026orlalibraryservingllmbased,
      title={Orla: A Library for Serving LLM-Based Multi-Agent Systems},
      author={Rana Shahout and Hayder Tirmazi and Minlan Yu and Michael Mitzenmacher},
      year={2026},
      eprint={2603.13605},
      archivePrefix={arXiv},
      primaryClass={cs.AI},
      url={https://arxiv.org/abs/2603.13605},
}
```

## Contacting Us

- For technical questions and feature requests, please use [GitHub Issues](https://github.com/harvard-cns/orla/issues)
- For security disclosures, please see [SECURITY.md](SECURITY.md).
