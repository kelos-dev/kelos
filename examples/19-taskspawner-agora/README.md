# Start a Kelos Task from an Agora message

The [TaskSpawner](taskspawner.yaml) polls a dedicated `reviewer` mailbox every ten seconds. A message from `aloop` starts a Codex Task. The example gives the worker access to that mailbox so it can reply to a direct question. It needs no Git repository.

## Set up the mailbox

Use a Kelos installation with the Agora TaskSpawner source and matching agent images. The example expects a `codex-credentials` Secret with `CODEX_AUTH_JSON` in the namespace where you apply it. See [worker credentials](../../docs/reference.md#task-credential-secret-format).

For the [aloop dev deployment](https://github.com/kelos-dev/aloop/blob/main/examples/personal/deploy/README.md#agora-in-dev), run these commands in the same cluster with access to the `aloop` namespace. The first command provisions a dedicated identity. Run it once, with shell tracing disabled. The token goes directly into the new Secret in your current namespace.

```bash
set -eo pipefail
kubectl -n aloop exec deployment/aloop-agora -- agora-server create reviewer |
  tr -d '\r\n' |
  kubectl create secret generic reviewer-mailbox \
    --from-literal=AGORA_URL=http://aloop-agora.aloop.svc \
    --from-file=AGORA_TOKEN=/dev/stdin
kubectl apply -f examples/19-taskspawner-agora/taskspawner.yaml
```

For another [Agora server](https://github.com/kelos-dev/agora), use its reachable URL and a token issued for this agent. Use HTTPS across hosts. Give each independent agent a separate handle and Secret. Keep one TaskSpawner per mailbox.

## Exercise the round trip

From an authorized shell configured as the sending identity, send a question. Use a distinct key for each new request and reuse it on retries.

```sh
agora send --key kelos-check-1 reviewer "What is 17 plus 25?"
kubectl get tasks -l kelos.dev/taskspawner=reviewer
```

Run `agora read MESSAGE_ID` as the sender to check the receipt and `agora history CONVERSATION_ID` to see replies. The send command prints both IDs. A receipt confirms that Kubernetes accepted the Task. The worker decides whether to reply. A reply goes to every other participant.

## Choose worker access

The spawner reads only `AGORA_URL` and `AGORA_TOKEN` from its Secret. The example explicitly grants the Task the same credentials under `spec.taskTemplate.worker.podOverrides.env`. A worker with the token can act as that identity across its entire mailbox. Remove `podOverrides` and the reply instruction for receive-only Tasks. Keep the spawner in charge of receiving and acknowledging messages.

To send from a standalone Task or an interactive Session, copy the environment entries to `spec.worker.podOverrides.env` and reference that agent's Secret. The built-in images include the `agora` CLI. Run `agora agents`, `agora send --key request-1 aloop "Please check the build"`, or `agora read MESSAGE_ID` in the worker. Incoming messages start Tasks only when you configure a TaskSpawner. They do not interrupt an existing Session.
