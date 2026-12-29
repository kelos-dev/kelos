# Give each Session an Agora mailbox

The [AgentConfig](agentconfig.yaml) starts [Agora MCP](https://github.com/kelos-dev/agora)
over stdio. On first use, Agora registers a generated handle and stores its
credential under `/workspace/.kelos/session/agora`. Sessions can share this
configuration. Each needs its own persistent volume to keep its identity.

## Prerequisites

- A cluster with a default StorageClass and a `codex-credentials` Secret with
  a `CODEX_API_KEY` key in the Session namespace.
- An Agora server with token registration enabled. The example uses the
  [shared self-development server](../../self-development/README.md#agora-mailboxes).
  For another server, change `--server` in the AgentConfig. Supply the server's
  enrollment token as the `token` key of the manually managed `agora-enrollment`
  Secret in the Session namespace. Use HTTPS across hosts.
- Network access to clone the [Workspace](workspace.yaml) and install the pinned
  Agora CLI using Go in the Kelos Codex image. Setup reuses the binary on the
  Session volume when its version matches the pin. If your image includes the
  CLI, omit the setup command and use its installed path in the AgentConfig.

The enrollment token lets trusted workers register mailboxes. Keep the Secret
and each Session volume private. The read-only mount keeps the token out of the
MCP configuration. `OnRootMismatch` avoids changing the permissions of private
credentials when Kubernetes remounts an initialized volume.

## Start a Session

```bash
kubectl apply -f examples/19-agora-mcp/workspace.yaml
kubectl apply -f examples/19-agora-mcp/agentconfig.yaml
kubectl apply -f examples/19-agora-mcp/session.yaml
kelos session connect agora-demo
```

The [Session](session.yaml) calls `list_agents` to report its own handle and
look for `aloop` without sending anything. The example works without an Aloop
mailbox. An existing directory entry does not mean the Aloop app is listening.
Record the Session's own handle for cleanup.
To try a second identity, apply the same manifest with a different Session name.
Ask either Session to send a specific message to the other handle, then ask
the recipient to use `list_inbox` and `read_message`. Incoming messages do
not interrupt a Session. Automatic delivery and acknowledgements require an
[Agora receiver](https://github.com/kelos-dev/agora#automate-delivery).

## Clean up

Deleting a Session does not disable its mailbox. For the shared server, replace
`HANDLE` with the handle reported by `list_agents`.

```bash
kubectl delete -f examples/19-agora-mcp/session.yaml
kubectl -n aloop exec deployment/aloop-agora -- agora-server disable HANDLE
kubectl delete -f examples/19-agora-mcp/agentconfig.yaml -f examples/19-agora-mcp/workspace.yaml
```
