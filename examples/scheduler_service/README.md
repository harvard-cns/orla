# Priority scheduling

Order requests waiting for a backend by their integer `priority` tag. Choose
the longest wait when priorities tie. Use priority zero when the tag is absent
or invalid.

Start the policy service on port 8090.

```bash
just run
```

Follow the [quickstart](../../docs/quickstart.md) to start Orla. Set `--url` to
the policy endpoint. You can change the policy while Orla is running.

```bash
orlactl scheduler policy set --url http://127.0.0.1:8090/v1/schedule/next
```

Set `X-Orla-Tag-Priority` on inference requests. To observe the ordering, send
concurrent requests that exceed the backend's concurrency limit. Orla still
controls concurrency and uses first-come, first-served when the policy fails
or times out.

Clear the policy to restore first-come, first-served for every request.

```bash
orlactl scheduler policy disable
```

See the [scheduler policy contract](../../docs/scheduling-service.md) for the
decision request and response.
