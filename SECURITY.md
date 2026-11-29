# Security Policy

## Reporting a vulnerability

Send security reports privately to the Orla maintainers through GitHub.
[Report a vulnerability](https://github.com/harvard-cns/orla/security/advisories/new)

Include the affected version, a description, steps to reproduce the issue
when available, and the potential impact. Include a proposed fix if you
have one. Use the private report for follow-up and keep the details private
until we address the issue.

## Response and disclosure

We aim to acknowledge reports within two business days and post a status
update within seven business days. We will post further updates in the
private report. Resolution depends on the severity and complexity of the issue.

After we fix the vulnerability, we will publish a GitHub security advisory.
We will credit you in the advisory if you request it.

## Deployment

- Keep Orla up to date.
- Authenticate API callers at a reverse proxy or service mesh. Restrict
  access to the control plane at `/api/v1/` to authorized operators. Keep
  the Orla listener and the metrics endpoint on a private network.
- Use a dedicated Postgres role with the permissions needed to apply
  Orla's migrations and access its tables.
- Restrict access to the process environment that holds backend API keys.
- Treat `X-Orla-Tag-Tenant` as caller-supplied metadata. Enforce tenant
  access outside Orla.
- Set rate and concurrency limits for each backend. Account for every
  Orla replica when calculating the total limit.
- Restrict access to captured requests and responses. Set a retention
  period for captured data. [Storage](docs/storage.md#multiple-instances-and-retention)

## Control-plane audit

Monitor `orla_control_plane_mutations_total{resource, method, outcome}`
for write attempts on registered control-plane routes. The `success` label
indicates a 2xx response. The `error` label covers other statuses.

Use your proxy's authentication logs to identify callers. In Orla's request
logs, read `remote_addr` for the direct peer's address and `forwarded_for`
for the `X-Forwarded-For` header. Use the forwarded address only when a
trusted proxy sets the header.

## Request content type

Send `Content-Type: application/json` with every POST, PUT, and PATCH.
Expect HTTP 415 if you omit the header or send a different media type.
