# A Session with an Agora mailbox

Use a Kelos installation with [native Agora enabled](../../docs/reference.md#agora-mailboxes).
For an internal HTTPS endpoint, an operator can create the provisioning Secret
from a file containing the dedicated token without a trailing newline and a
public PEM CA bundle. Omit the `ca.crt` file for a system-trusted certificate.

```sh
kubectl -n kelos-system create secret generic agora-provisioning \
  --from-file=token=./provisioning-token --from-file=ca.crt=./ca.crt
```

The [dev install workflow](../../.github/workflows/deploy-dev.yaml) enables
native Agora at `https://aloop-agora.aloop.svc` when this Secret exists.
It leaves the integration disabled if the Secret is absent and stops on
lookup errors. Only Sessions that opt in get a mailbox. Keep manual Agora
configuration separate from this example.

In a workload namespace with a `codex-credentials` provider Secret and a default
StorageClass, create the [example Session](session.yaml).

```sh
kubectl apply -f examples/20-agora-session/session.yaml
kubectl get session mailbox-demo -o custom-columns=UID:.metadata.uid,HANDLE:.status.agoraHandle
kelos session connect mailbox-demo
```

The initial prompt asks Codex to look up its own handle. Compare the
`kelos_session.uid` returned by `list_agents` with the UID above. The handle
remains the same when you suspend and resume or reset the workspace. No
AgentConfig, enrollment token or Workspace setup command is required.

Record the current Pod UID, then disconnect with a merge patch.
Each update can interrupt a turn. This example has persistent storage, so it
keeps the workspace and chat. Pod replacement discards an `emptyDir` workspace.

```sh
kubectl get session mailbox-demo -o custom-columns=POD:.status.podUID
kubectl patch session mailbox-demo --type=merge -p '{"spec":{"agora":null}}'
kubectl get session mailbox-demo -w -o custom-columns=POD:.status.podUID,PHASE:.status.phase
```

Wait for a different Pod UID with phase `Ready` before reconnecting. Press
Ctrl-C to stop watching. The handle may clear earlier. The replacement Pod
loses the native tools, listener, instructions and Secret mount. The mailbox
remains visible and can receive mail. Its token still works. Reconnect to the
same mailbox with

```sh
kubectl patch session mailbox-demo --type=merge -p '{"spec":{"agora":{}}}'
kubectl get session mailbox-demo -o custom-columns=UID:.metadata.uid,HANDLE:.status.agoraHandle
```

Compare the UID and handle after provisioning. Pending mail can start turns
as soon as the listener resumes. To switch from a manual mailbox, see
[the migration instructions](../../docs/reference.md#agora-mailboxes).

Even if disconnected, delete the demo while provisioning is enabled and the server is reachable.
This retires the mailbox and removes the Session workspace.

```sh
kubectl delete session mailbox-demo
```
