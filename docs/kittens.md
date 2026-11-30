# Kittens

A kitten is a named Linux sandbox where you can run an agent on your own infrastructure. The managed Orla API uses the same request paths as Fly’s Sprites for the operations below. This guide covers clients that connect to the Orla server. For server setup and CLI examples, see the [Kittens operator guide](https://orlaserver.github.io/docs/#/kittens).

## Migrating from Sprites to Kittens

If your agent uses WebSocket exec to run commands with text output, you can keep its Sprites calls and change the server address and bearer token. Check the operations your application uses against [Sprites API support](#sprites-api-support), including any calls your client makes during startup.

Set `ORLA_ADDR` to the server origin, for example `https://orla.example.org`. Get an `ORLA_KITTEN_TOKEN` from your operator. Anyone with that token can manage every kitten on the endpoint. Keep it in the application that manages the kittens.

Check the address and token by listing kittens.

```bash
curl --fail-with-body --silent --show-error \
  -H "Authorization: Bearer $ORLA_KITTEN_TOKEN" \
  "$ORLA_ADDR/v1/sprites"
```

In an existing Go application using Fly’s Sprites SDK, change the client initialization. The SDK adds `/v1/sprites` to the base URL. Other HTTP clients can use the same bearer token and request paths.

```go
client := sprites.New(os.Getenv("ORLA_KITTEN_TOKEN"),
    sprites.WithBaseURL(os.Getenv("ORLA_ADDR")))
```

Create a kitten on the new endpoint. Install your agent and its dependencies there. Copy any files you need from Fly, including conversation history if your harness saves it on disk. Start a fresh session and create a new checkpoint in Orla. Fly session and checkpoint IDs belong to the original deployment.

Before switching traffic, run one real task through your existing client. Check the answer and any saved files. If your agent uses terminal reattachment or rollback, disconnect and reattach or restore a checkpoint as part of that run.

## Sprites API support

All paths below start with `/v1/sprites`. A path of `/` denotes the collection itself. The [integration test](../internal/kittens/session_test.go) uses Fly’s Go SDK v0.2.2 with an OpenSandbox worker. It covers the following operations.

- **Kittens.** Create with `POST /`, list with `GET /`, and inspect or delete with `GET` or `DELETE /{name}`. Use the `prefix` query parameter to filter the list. A duplicate name returns HTTP 409.
- **Commands and sessions.** Connect over WebSocket at `/{name}/exec`. Foreground commands return line-oriented stdout and stderr plus the exit code. Use a TTY for stdin. List sessions with `GET /{name}/exec` and reattach over WebSocket at `/{name}/exec/{session}`. See Fly’s [exec message format](https://docs.fly.io/sprites/api/websockets/execute-command) and [attachment protocol](https://docs.fly.io/sprites/api/websockets/attach-to-exec-session).
- **Checkpoints.** Save with `POST /{name}/checkpoint`, list with `GET /{name}/checkpoints`, and restore with `POST /{name}/checkpoints/{id}/restore`. After restoring, restart your agent from its saved files. Deleting the kitten also deletes its checkpoints.
- **File transfer and checkpoint lookup.** Upload binary files with `PUT /{name}/fs/write`, download them with `GET /{name}/fs/read`, and look up a checkpoint with `GET /{name}/checkpoints/{id}`. Check whether your deployed revision includes these routes before relying on them.

If your client uses HTTP POST exec, binary foreground command output, session termination, or other filesystem operations, you’ll need to change those calls. Applications that depend on automatic wake after idle, Fly-hosted URLs, TCP forwarding, services, or Fly’s network policies also need deployment changes. Review the endpoints your application uses in [Fly’s API reference](https://docs.fly.io/sprites/api).
