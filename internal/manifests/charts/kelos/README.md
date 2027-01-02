# Kelos Helm Chart

The Kelos Helm chart is published as an OCI artifact in GHCR:

```bash
oci://ghcr.io/kelos-dev/charts/kelos
```

## Requirements

By default, install [cert-manager](https://cert-manager.io/) before Kelos. Its admission webhook certificate is issued by cert-manager
and is also used by CRD conversion webhooks when an API version requires them.
Follow the [cert-manager installation documentation](https://cert-manager.io/docs/installation/)
for the current recommended installation method.

`kelos install` checks for cert-manager and fails fast with this guidance if it
is missing.

## Namespace-scoped installation

Use Helm directly to run Kelos in existing namespaces with administrator-managed
CRDs. This example installs the controller in `kelos-control` and lets it manage
workloads in `team-a` and `team-b`. For a single namespace, use the same namespace
for the release and the only entry in `watchNamespaces`.

1. Have the platform administrator install the CRDs once per cluster. Choose the
   [full definitions](../../install-crd.yaml) for schema validation and defaulting,
   or the [minimal definitions](../../minimal/install-crd-minimal.yaml) when
   the platform requires a fixed schema. Use files from the same release as the
   chart. Both bundles serve and store only `kelos.dev/v1alpha2` and require no
   conversion webhook. The CRD definitions themselves are cluster-scoped.

   Download `install-crd.yaml` or `install-crd-minimal.yaml` from the matching
   GitHub release. Alternatively, run this command from the repository root
   to install the minimal definitions on a fresh cluster.

   ```bash
   kubectl create -f internal/manifests/minimal/install-crd-minimal.yaml
   ```

2. Save the following as `restricted.yaml`.

   ```yaml
   watchNamespaces: [team-a, team-b]
   admissionWebhooks:
     enabled: false
   crds:
     install: false
   ```

3. Install using an identity that can manage the release in `kelos-control` and
   create the Roles and RoleBindings with the required permissions in each
   watched namespace.

   ```bash
   helm install kelos oci://ghcr.io/kelos-dev/charts/kelos \
     --namespace kelos-control -f restricted.yaml
   ```

The release creates no Namespace, ClusterRole, ClusterRoleBinding, webhook
configuration, or cert-manager resources with these settings. The release
namespace holds the controller's leader election Lease. Workload permissions
(including Secret reads) apply only in the listed namespaces. Ensure that
each namespace is watched by a single Kelos installation. Before removing
a namespace from the list, clean up its Kelos resources while the controller
can still process finalizers.

The settings are independent.

- Omit `watchNamespaces` or use `[]` to watch all namespaces and grant
  cluster-wide access. A nonempty list also limits the optional Console and
  spawner PodMonitor, and omits cluster-wide telemetry. Slack, source webhook
  servers, the gateway server, and Console Web Push cannot be enabled with
  this list. Polling and cron TaskSpawners remain available.
- `admissionWebhooks.enabled` defaults to `true`. Admission requires a
  cluster-scoped ValidatingWebhookConfiguration. With a namespace list, the
  chart names this configuration using the release namespace and sends
  TaskBudget writes in watched namespaces to the webhook. Use separate release
  namespaces and disjoint watch lists for multiple installations. Disabling
  admission skips the webhook and the live CRD lookup. An invalid TaskBudget
  selector can then be stored and block Tasks in its namespace until corrected.
- `crds.install` defaults to `false`. Leave it off to keep CRD ownership,
  migration, and upgrades with the platform administrator. Use a separate
  platform change for any new resource kind or API version before upgrading
  Kelos. The `kelos install` and `kelos uninstall` commands manage cluster-wide
  resources. Use Helm for the entire lifecycle of a scoped release.

**Minimal schema limitations.** Minimal CRDs preserve unknown fields, resource
names and status subresources. They omit printer columns, schema defaults,
field validation and immutability rules. Validate manifests against the full
definitions before deployment and restrict write access to trusted users.
The controller checks worker credentials and TaskBudget limits, but cannot
enforce all admission rules. A malformed object can disrupt reconciliation.
Do not replace existing full or conversion-backed CRDs with this bundle.

**Changing scope.** Plan a fresh release when switching between cluster-wide
and scoped installations. If Helm owns `Namespace/kelos-system`, switching that release
to a namespace list can cause Helm to delete the namespace and its contents.
Live Helm upgrades check the installed controller Deployment in `kelos-system`
and reject this switch when they find a cluster-wide controller. Offline
rendering cannot detect it. In the other direction, Helm can reject an
upgrade when the release does not own the existing `kelos-system` Namespace.
Recreate spawner, worker and Console RoleBindings with the appropriate
`roleRef.kind` (`Role` for scoped installations, `ClusterRole` for cluster-wide
installations). Kubernetes makes `roleRef` immutable.

## High availability

Each service defaults to one replica. To enable a standby controller and
polling spawner, and a second pod for each workspace GitHub proxy, install with:

```bash
kelos install --set controller.replicas=2,spawner.replicas=2,ghproxy.replicas=2
```

The same values work with Helm. Choose replica counts independently. For
optional services you enable, set `consoleServer.replicas`, `slackServer.replicas`,
`webhookServer.gatewayServer.replicas`, or the relevant
`webhookServer.sources.<source>.replicas` to two for redundancy.

All ready controller replicas serve the configured webhooks. One
holds the `kelos-controller-leader-election` Lease and reconciles resources.
If the leader fails, reconciliation pauses until another pod acquires the
Lease. Running task Jobs continue under Kubernetes supervision.

Each polling TaskSpawner elects one pod to discover work and report status.
Upgrading a polling spawner that has no leader election briefly pauses polling
while its pods terminate. Suspending a spawner scales it to zero. Cron
triggers use one-shot Jobs. Slack elects one listener, and the GitHub and
gateway webhook servers elect one reporter per Deployment while all replicas
accept deliveries.

Node-failure tolerance requires ready replicas on different nodes. Kubernetes
prefers to spread replicas across hostnames and can place them together when
placement is constrained. Each service Deployment has a disruption budget
allowing one unavailable pod during voluntary evictions.
The Kubernetes API, storage for persistent sessions, and external event
providers have their own availability requirements. A session still runs on a
single pod, and clients must reconnect when a serving pod disappears.

## Release Namespace

The Helm release namespace determines where the controller runs. By default
the chart also renders the `kelos-system` Namespace for a release there.
With `watchNamespaces` set to a nonempty list, provide the release and workload
namespaces in advance.

When enabled, the admission webhook uses the `kelos-webhook` Service in the release
namespace. With that webhook enabled and `crds.install=false`, Helm installs and upgrades fail if the
existing `tasks.kelos.dev` CRD points to a conversion webhook Service in
a namespace other than the release namespace. This
check reads the CRD, so the Helm identity needs `get` on
`customresourcedefinitions`. Tools that render with `helm template`, such as
Argo CD, skip it.

### Releases That Own `kelos-system` From Another Namespace

A release in another namespace that owns `Namespace/kelos-system` runs the
controller manager there. Check with:

```bash
helm get manifest kelos -n <namespace> | grep -A2 '^kind: Namespace'
```

Upgrading such a release moves the controller manager, webhook Service,
certificate, leader-election RBAC, and telemetry CronJob into the release
namespace. Helm then deletes `Namespace/kelos-system` with everything in it, and
the telemetry installation ID is regenerated. To keep the namespace, annotate
it before upgrading:

```bash
kubectl annotate namespace kelos-system helm.sh/resource-policy=keep
```

If the installed CRDs use webhook conversion, follow the storage migration
steps in [Upgrades](#upgrades) before moving the controller. Update the CRDs
and controller together so the CRDs no longer reference the former namespace.

- If Helm owns the CRDs, upgrade once with `--set crds.install=true`.
- If the CRDs are managed outside Helm, label and annotate them as in
  [Option 2](#option-2-adopt-existing-crds-into-helm) with `NAMESPACE` set to
  the release namespace, then upgrade once with `--set crds.install=true`.

TaskBudget creation and updates require the controller manager and its
serving certificate to be ready in the release namespace.

## First-Time Install

For most first-time installs, use `kelos install`; it stages the controller,
certificate, webhooks, and CRDs automatically.

If you want Helm to own CRDs on a fresh cluster, render the CRDs during the
initial Helm install so the controller can start its Kelos resource watches:

```bash
helm upgrade --install kelos oci://ghcr.io/kelos-dev/charts/kelos \
  -n kelos-system \
  --create-namespace \
  --version <version> \
  --set crds.install=true
```

Do not use a controller-only first pass on a fresh cluster; with no Kelos CRDs
installed, the controller cannot become ready. The chart default is still
controller-only for clusters where CRDs are managed by `kelos install` or
another manifest workflow:

```yaml
crds:
  install: false
  keep: true
```

When CRDs are rendered, `crds.keep=true` preserves them during chart uninstall.
This is the safe default because Tasks and TaskSpawners can have finalizers that
require the controller to run before custom resources can be deleted. If you
want Helm uninstall to remove CRDs too, delete all Kelos custom resources while
the controller is still running, upgrade the release with `crds.install=true`
and `crds.keep=false`, and then uninstall.

## Migrating Existing CRDs Into Helm Ownership

If your cluster already has Kelos CRDs from `kelos install` or `kubectl apply`, your first Helm install or upgrade must choose one CRD owner.

If the installed CRDs still reference a conversion webhook, follow the
storage migration steps in [Upgrades](#upgrades) before either option.

### Option 1: Keep CRDs Managed Outside Helm

Use this if you want to continue managing CRDs with `kelos install` or another manifest-based workflow:

```bash
helm upgrade --install kelos oci://ghcr.io/kelos-dev/charts/kelos \
  -n kelos-system \
  --create-namespace \
  --version <version>
```

With `crds.install=false`, Helm manages only the controller resources.
The CRDs are packaged in a conditional subchart, so controller-only releases
do not store the CRD payload in Helm's release Secret.

### Option 2: Adopt Existing CRDs Into Helm

Use this if you want Helm to manage future Kelos CRD upgrades by default.

```bash
RELEASE=kelos
NAMESPACE=kelos-system

for crd in \
  agentconfigs.kelos.dev \
  sessions.kelos.dev \
  sessionspawners.kelos.dev \
  tasks.kelos.dev \
  taskbudgets.kelos.dev \
  taskpipelines.kelos.dev \
  taskrecords.kelos.dev \
  taskspawners.kelos.dev \
  webhookgateways.kelos.dev \
  workerpools.kelos.dev \
  workspaces.kelos.dev
do
  kubectl label crd "$crd" app.kubernetes.io/managed-by=Helm --overwrite
  kubectl annotate crd "$crd" meta.helm.sh/release-name="$RELEASE" --overwrite
  kubectl annotate crd "$crd" meta.helm.sh/release-namespace="$NAMESPACE" --overwrite
done

helm upgrade --install kelos oci://ghcr.io/kelos-dev/charts/kelos \
  -n kelos-system \
  --create-namespace \
  --version <version> \
  --set crds.install=false

kubectl rollout status deployment/kelos-controller-manager \
  -n kelos-system --timeout=120s

helm upgrade kelos oci://ghcr.io/kelos-dev/charts/kelos \
  -n kelos-system \
  --version <version> \
  --set crds.install=true
```

After adoption, stop managing those CRDs with `kelos install` or `kubectl apply`.

## Upgrades

Before retiring an API version, [check owner references on existing
dependents](../../../../docs/reference.md#upgrading-clusters-that-serve-multiple-api-versions).
Storage migration does not update those references. If they still name a
retired API version, Kubernetes may not garbage collect the dependents.

Before removing an API version with Helm or manually managed CRDs, run the
target release's CLI while the installed controller can still convert resources.
The live CRDs must already serve and store resources at the target version.

```bash
kelos migrate-storage --kubeconfig <path>
```

`kelos install` performs this migration automatically. For manually managed
CRDs, update the CRDs before upgrading the controller. When a CRD no longer
needs conversion, remove the retired versions, `spec.conversion`, and the
`cert-manager.io/inject-ca-from` annotation together (for example, with
`kubectl edit crd <name>`). Server-side apply alone can leave cert-manager's
CA bundle in place and cause the API server to reject the update. Then
apply the target CRDs.

For controller-only Helm upgrades, use the chart defaults:

```bash
helm upgrade kelos oci://ghcr.io/kelos-dev/charts/kelos \
  -n kelos-system \
  --version <version> \
  --set crds.install=false
```

The chart passes `image.tag` to the controller through `--version`. The
controller applies that version to untagged managed image values, including
`sessionRuntime.image`; tagged and digested values remain explicit overrides.
When an upgrade changes the resolved runtime image, the running Session runtime
stops accepting new turns and interrupts active turns, including those waiting
for input. The controller waits for the runtime to drain before replacing the
Pod. Runtimes without automatic interruption can still require a manual stop.
A failed Pod is replaced immediately.

Persistent workspaces keep queued messages and commands for the replacement
Pod. With `emptyDir`, queued work runs before replacement and can delay the
upgrade. The workspace is lost when the Pod is replaced.

If Helm owns the CRDs and a release adds a conversion-backed API version,
upgrade in two phases so the new webhook is ready before Helm applies the CRDs.
A release that owns `kelos-system` from another namespace upgrades in one
phase instead; see
[Releases That Own `kelos-system` From Another Namespace](#releases-that-own-kelos-system-from-another-namespace).

```bash
helm upgrade kelos oci://ghcr.io/kelos-dev/charts/kelos \
  -n kelos-system \
  --version <version> \
  --set crds.install=false

kubectl rollout status deployment/kelos-controller-manager \
  -n kelos-system --timeout=120s

helm upgrade kelos oci://ghcr.io/kelos-dev/charts/kelos \
  -n kelos-system \
  --version <version> \
  --set crds.install=true
```

## Codex OAuth Token Refresh

Codex OAuth credentials are stored in the `CODEX_AUTH_JSON` key of a credentials Secret. Kelos writes this bundle to `~/.codex/auth.json` and configures Codex to use file-backed credentials (`cli_auth_credentials_store = "file"`), matching OpenAI's CI/CD auth guidance. Agent pods are ephemeral, so refreshed tokens written by the Codex CLI inside a pod are not persisted back to that source Secret.

The chart includes a controller that creates one CronJob per labeled Codex OAuth credentials Secret, refreshing each bundle independently of agent activity by posting to OpenAI's OAuth token endpoint:

```yaml
codexAuthRefresher:
  schedule: "0 */6 * * *"
```

Label each Secret that should be refreshed:

```bash
kubectl label secret codex-credentials \
  kelos.dev/codex-oauth-refresh=true \
  -n <credentials-namespace>
```

The controller watches Secrets labeled `kelos.dev/codex-oauth-refresh=true` and manages a dedicated CronJob for each Secret that has a non-empty `CODEX_AUTH_JSON` key. Each CronJob runs in the target Secret namespace with access limited to that Secret, refreshes that bundle through the endpoint, and updates only the `CODEX_AUTH_JSON` key. Removing the label or deleting the Secret removes the managed refresh resources. Secrets without `CODEX_AUTH_JSON`, API-key credentials, and OAuth bundles without a `refresh_token` are skipped. Externally managed Secrets, such as ExternalSecrets, Vault-synced Secrets, or sealed-secrets, will overwrite the refreshed value on their next sync and are not supported.

If `CODEX_AUTH_JSON` does not include `client_id` (top-level or `tokens.client_id`), Kelos uses OpenAI's public Codex OAuth client id `app_EMoamEEZ73f0CkXaXp7hrann` as the fallback for token refresh.

## Agora mailboxes

To allow Sessions to opt in with `spec.agora: {}`, set `agora.enabled: true`,
`agora.url` to the HTTPS base URL, and `agora.provisioningSecretName` to a
Secret in the release namespace. Its `token` key must match the Agora server's
dedicated `AGORA_KELOS_PROVISIONING_TOKEN`. For a private CA, add the public
PEM CA bundle as `ca.crt` in that Secret. The controller and newly provisioned
mailboxes use it for Agora HTTPS only. Omit the key for system trust.
Keep workers outside the release namespace. Provisioning defaults to disabled.
Delete opted-in Sessions while Agora remains reachable before disabling the
integration or uninstalling.
See [setup and recovery](https://github.com/kelos-dev/kelos/blob/main/docs/reference.md#agora-mailboxes).

## Kelos Console

Sessions use `emptyDir` workspaces unless `spec.volumeClaimTemplate` is set.
Configure persistent storage on each Session that must preserve provider state,
repository changes, and chat event history across Pod replacement:

```yaml
spec:
  volumeClaimTemplate:
    accessModes:
      - ReadWriteOnce
    storageClassName: standard-rwo
    resources:
      requests:
        storage: 20Gi
```

The selected StorageClass must dynamically provision or otherwise bind a
matching volume. The claim survives Pod, StatefulSet, and scaling changes and
is deleted with its owning Session; the StorageClass reclaim policy controls
the underlying PersistentVolume.

The Console provides an overview and manifest browser for Kelos resources in
the active namespace. Select a TaskSpawner and choose **Suspend** or **Resume**
to pause or enable automatic task creation. Existing Tasks keep running.
Choose **Run task** to create a standalone Task, with optional YAML or JSON
template values. Manual runs bypass the schedule, source filters, suspension,
and spawner task limits.
Its Sessions view creates and organizes Sessions, bridges
each chat to its Session Pod through Kubernetes exec, and can request a
destructive Session workspace reset after user confirmation. Long conversations
open at a bounded recent page and load earlier messages on demand. The Console
is disabled by default. Static-token mode is the default and is intended for
local or single-user access. It requires a non-empty token in an existing Secret:

```bash
kubectl create secret generic kelos-console-auth \
  --from-literal=token='replace-with-a-long-random-token' \
  -n kelos-system

helm upgrade kelos oci://ghcr.io/kelos-dev/charts/kelos \
  -n kelos-system \
  --set consoleServer.enabled=true \
  --set consoleServer.secretName=kelos-console-auth
```

The default Service is cluster-internal. For local access:

```bash
kubectl port-forward -n kelos-system service/kelos-console-server 8080:80
```

Then open `http://localhost:8080` and enter the token. The token represents one
shared user that can inspect Kelos resources, manage Workspaces, AgentConfigs,
and WorkerPools through the Admin page, suspend or resume TaskSpawners, run Tasks
from TaskSpawners, and create, reset, delete, and connect to Sessions in any
watched namespace. It also grants interactive shell access
to Ready Sessions' agent containers, including their workspaces and mounted
credentials. Treat it as a credential. For access
beyond a local port-forward,
terminate TLS at a trusted proxy, set `consoleServer.secureCookie=true`, and
restrict access to the endpoint at the network or proxy layer. The Console does
not provide separate user identities or per-user authorization in static-token
mode. Use OIDC or GitHub mode for shared team access.

To let another agent send messages to a specific Session, set
`consoleServer.messageSendersSecret` to a separate Secret containing
`senders.json`. See [Sending messages between agents](../../../../docs/reference.md#sending-messages-between-agents)
for the credential format and CLI example.

[Agora message counts](../../../../docs/reference.md#agora-message-counts)
are disabled by default. Set `consoleServer.agoraMessageCounts.enabled=true`
to show counts in Graph. With `staticToken`, everyone who signs in with the
shared token can see the same counts. With OIDC or GitHub, each viewer needs
Session list access and chat access to both ends of each flow.

Under `consoleServer.agoraMessageCounts`, provide a watched `namespace`
separate from the release namespace, the Agora HTTPS base `url` and a dedicated
`secretName` with the counts-only `token`. Keep this Secret separate from
Console login, send-only and Agora provisioning credentials. The optional
`caSecretName` can reference the same counts Secret or another Secret containing
`ca.crt`. Store the Secrets in the release namespace.

### Console OIDC authentication

OIDC mode adds an OAuth2 Proxy sidecar and authorizes Console operations with
Kubernetes SubjectAccessReview or, with a namespace list, LocalSubjectAccessReview. The cluster API server does not need to trust
the OIDC issuer. Namespace RoleBindings determine access; enabling OIDC does
not grant any user permission automatically.

Register a confidential OIDC client with the callback URL
`https://console.example.com/oauth2/callback`. The issuer must support the
Authorization Code flow with PKCE S256 and supply a stable `sub`, a verified email,
and the configured groups claim. Set up HTTPS at your ingress or reverse proxy;
the chart does not create an Ingress or certificate.

Create an existing Secret in the release namespace containing `client-secret`
and a `cookie-secret` with 32 random bytes encoded as URL-safe base64. For example,
`openssl rand -base64 32 | tr -- '+/' '-_'` generates a cookie secret. Keep both values out of
Helm values and command-line arguments. Then configure:

```yaml
consoleServer:
  enabled: true
  defaultNamespace: team-frontend
  auth:
    mode: oidc
    oidc:
      issuerURL: https://identity.example.com
      clientID: kelos-console
      redirectURL: https://console.example.com/oauth2/callback
      secretName: kelos-console-oidc
      usernamePrefix: "oidc:example:"
      groupsPrefix: "oidc:example:"
      groupsClaim: groups
      scope: openid profile email groups
      reverseProxy: true
      trustedProxyIPs:
        - 10.20.1.0/24
```

Set `trustedProxyIPs` to the actual ingress proxy addresses, including every
trusted hop that appears in `X-Forwarded-For`. Use narrowly scoped ranges;
catch-all CIDRs are rejected. OAuth2 Proxy validates IP/CIDR syntax at startup
and fails to start for invalid entries. These addresses identify trusted proxies and
never exempt clients from login. The proxy exposes the Service port, and
Kelos listens only on loopback. HTTP and WebSockets follow the same proxy
path. `/healthz` and `/readyz` accept unauthenticated GET probes through the
proxy to Kelos. When [artifacts](#private-session-artifacts) are enabled, the
proxy also passes GET and HEAD requests for individual shared links.
Incoming identity and credential headers are removed. Only
the verified subject and group identities are passed to Kelos.

Choose prefixes unique to this issuer; changing issuer while reusing its
prefixes can associate existing RoleBindings with different identities.
Prefixes are required and must not start with `system:` or be a prefix of it
(such as `system` or `sys`). Usernames use the OIDC
`sub`, not the display name or email. Bind groups rather than mutable display
names. Group claims must contain **comma-free group identifiers**: the proxy
uses commas to delimit groups, so group names containing commas are not
supported and must be mapped to identifiers at the IdP. Kelos accepts at most
1024 groups, 256 bytes per group, 65536 bytes (64 KiB) for the group header,
and 1024 bytes for the subject. Empty, repeated, or malformed identity headers
are rejected; a user may have no groups and receive permissions through a User
RoleBinding.
Large sessions also require ingress request and response header limits that
accommodate the proxy's session cookies.

The chart creates unbound `kelos-console-user` and `kelos-console-admin`
ClusterRoles in OIDC and GitHub modes. With a nonempty `watchNamespaces` list,
the chart creates Roles in each selected namespace. Use `roleRef.kind: Role`
in both binding examples below for that configuration.
Both roles allow manual Task creation from TaskSpawners and suspending or resuming
automatic task creation. The suspend/resume permissions do not grant general
TaskSpawner editing. To grant Session access, manual Task creation, TaskSpawner
suspension, and resource inspection in one namespace:

```yaml
apiVersion: rbac.authorization.k8s.io/v1
kind: RoleBinding
metadata:
  name: kelos-console-developers
  namespace: team-frontend
subjects:
  - kind: Group
    name: oidc:example:frontend-developers
    apiGroup: rbac.authorization.k8s.io
roleRef:
  kind: ClusterRole
  name: kelos-console-user
  apiGroup: rbac.authorization.k8s.io
```

Use narrower Roles for read-only or limited access. The permission table and
limitations are in [the Console authentication reference](../../../../docs/reference.md#console-authentication-and-authorization).
The generated user role grants no Pod permissions. The Console ServiceAccount
performs the underlying Pod operations after checking the caller's permissions.

The Admin page uses the same namespace RoleBindings. To bootstrap an
administrator who can manage configuration and assign User or Admin roles,
bind `kelos-console-admin` in the namespace:

```yaml
apiVersion: rbac.authorization.k8s.io/v1
kind: RoleBinding
metadata:
  name: kelos-console-administrators
  namespace: team-frontend
subjects:
  - kind: Group
    name: oidc:example:frontend-administrators
    apiGroup: rbac.authorization.k8s.io
roleRef:
  kind: ClusterRole
  name: kelos-console-admin
  apiGroup: rbac.authorization.k8s.io
```

The Admin role grants `list`, `create`, and `delete` on every RoleBinding in
its bound namespace, including bindings for other applications. The Console
ServiceAccount has those permissions across all watched namespaces. Kubernetes RBAC
cannot restrict them to bindings with the Console's membership label; the
Console's HTTP handlers enforce that restriction for membership changes. A
compromised Console server could read, delete, or create RoleBindings in any
watched namespace, including bindings that grant other identities permissions the Console
ServiceAccount already holds, such as `pods/exec`. Kubernetes allows creating a
binding to a role whose permissions the caller already holds without explicit
`bind` permission. A user with the Admin role can also manage RoleBindings
directly through the Kubernetes API, including granting permissions they hold.
Grant Admin access only to people trusted to manage the namespace's RoleBindings.
Explicit `bind` permission is restricted to the two Console roles. Neither
grants permission to edit or escalate roles.

Choose an accessible namespace from the sidebar dropdown, then open **Admin →
Members**. **Add member** takes an OIDC subject ID or a GitHub login name
(without `@`), depending on the sign-in mode, and defaults to **User**.
GitHub login capitalization must match the user’s GitHub profile.
The Console adds the configured username prefix and grants membership in the
selected namespace. User members can use Sessions and inspect resources;
Admin members can also manage configuration and members. The Console remembers
the selected namespace. Reopen the dropdown after access changes to refresh the
namespace list.

Use **Change role** to promote or demote a member, or **Remove member** to remove
their direct membership. When external user assignments remain, the action is
labeled **Remove direct access**. Role changes require permission to create RoleBindings
and bind the selected Console role, plus delete permission for the
member's Console-managed bindings. The page shows each direct member once and
rejects changes based on stale membership versions. If a role change fails,
refresh Members to inspect the resulting role before retrying.

External User assignments and namespace group grants to the Console roles are
shown with their sources. External assignments cannot be changed here, and
removing direct membership preserves external and group access. The Console does
not query the identity provider for user names, email addresses, or individual
group members. Other roles and ClusterRoleBindings remain managed separately.
Membership management requires OIDC or GitHub sign-in; it is unavailable with
a shared static token.
The Console ServiceAccount lists namespaces and filters them by the signed-in
user's permissions; human users do not need permission to list namespaces.
Discovery runs at most eight authorization checks concurrently per request. The
number of checks still grows with namespace count and the resource permissions
that must be evaluated.

`secretName`, `tokenKey`, and `secureCookie` at the `consoleServer` level belong
to static-token mode; do not combine static settings with OIDC. OIDC cookies
are always Secure and HttpOnly. Optional OIDC `clientSecretKey` and
`cookieSecretKey` default to `client-secret` and `cookie-secret`.
`groupsClaim` defaults to `groups`; `scope` defaults to `openid profile email groups`.
Some issuers require adding `offline_access` to issue refresh tokens. The
proxy requests a refresh after five minutes and uses an eight-hour cookie
expiry. Successful refreshes can renew the cookie; this is not an absolute
maximum login duration. IdP account and group changes depend on the issuer's
refresh and expiry behavior. Signing out clears the Console proxy cookie;
it does not necessarily end the IdP's SSO session.

The proxy image defaults to `quay.io/oauth2-proxy/oauth2-proxy:v7.15.5` and can
be set with `auth.oidc.image`. An explicit release tag of v7.15.5 or later is
required; a digest may follow the tag. The chart uses the proxy's structured
configuration to strip credential headers and preserve only the required
identity claims. Validate this configuration with `make test-integration` when
updating the proxy version. This target downloads the pinned proxy release
with the GitHub CLI and requires `gh` authentication (or `GH_TOKEN`).

### Console GitHub and GHES authentication

GitHub mode uses the managed OAuth2 Proxy sidecar's GitHub provider directly.
It supports GitHub.com and GitHub Enterprise Server (GHES), without requiring
an OIDC issuer or Dex. HTTPS ingress and namespace RoleBindings are required,
as in OIDC mode; the chart does not create an Ingress or certificate.

Register an OAuth application on the GitHub instance with callback URL
`https://console.example.com/oauth2/callback`. Create a Secret in the release
namespace with `client-secret` containing the OAuth application's secret and
`cookie-secret` containing 32 random bytes encoded as URL-safe base64. Keep
secret values out of Helm values and command-line arguments; supply protected
files to `kubectl create secret`:

```bash
kubectl -n kelos-system create secret generic kelos-console-github \
  --from-file=client-secret=/secure/path/github-client-secret \
  --from-file=cookie-secret=/secure/path/cookie-secret
```

The cookie secret can be generated with
`openssl rand -base64 32 | tr -- '+/' '-_'`. Save the following as
`console-github.yaml` and replace the example values:

```yaml
consoleServer:
  enabled: true
  defaultNamespace: team-frontend
  auth:
    mode: github
    github:
      enterpriseURL: https://github.company.example
      clientID: kelos-console-oauth-client
      redirectURL: https://console.example.com/oauth2/callback
      secretName: kelos-console-github
      usernamePrefix: "github:company:"
      groupsPrefix: "github:company:"
      org: my-org
      reverseProxy: true
      trustedProxyIPs:
        - 10.20.1.0/24
```

Set `trustedProxyIPs` to your actual ingress proxy addresses and trusted
forwarding hops. Configure the ingress to forward HTTP and WebSocket requests
to `kelos-console-server:80`. Then install with the values file:

```bash
kelos install --values console-github.yaml
```

Omit `enterpriseURL` to use GitHub.com. For GHES it must be an HTTPS origin,
optionally including a port, without credentials, a query, fragment, or path
other than `/`. The chart derives `/login/oauth/authorize`,
`/login/oauth/access_token`, and `/api/v3` from this origin.

For a private GHES certificate authority, create a Secret containing `ca.crt`
and set `consoleServer.auth.github.caSecretName` to its name. Only the proxy
mounts this certificate; it adds the CA to the system trust store and keeps
TLS verification enabled:

```bash
kubectl -n kelos-system create secret generic ghes-ca \
  --from-file=ca.crt=/secure/path/company-ca.pem
kelos install --values console-github.yaml \
  --set consoleServer.auth.github.caSecretName=ghes-ca
```

The provider requests `user:email read:org` and requires a verified primary
email. `org` optionally restricts sign-in to members of one organization;
authorize the OAuth application to read that organization's membership.
To restrict sign-in to one team within that organization, also set
`consoleServer.auth.github.team` to its slug, for example:

```yaml
consoleServer:
  auth:
    mode: github
    github:
      # Include the client, callback, Secret, and prefix settings shown above.
      org: my-org
      team: frontend-developers
```

`team` requires `org` and accepts a single team slug, not a display name,
comma-separated list, or `org:team-slug`. With only `org`, any organization
member may sign in. With both, the user must belong to that organization's team.
Login restrictions grant no Kubernetes permissions. To grant the
`my-org:frontend-developers` group Console access in an existing namespace:

```bash
kubectl -n team-frontend create rolebinding kelos-console-developers \
  --clusterrole=kelos-console-user \
  --group=github:company:my-org:frontend-developers
```

To let an administrator grant namespace access through **Admin → Members**,
bootstrap their Admin role in that namespace:

```bash
kubectl -n team-frontend create rolebinding kelos-console-administrators \
  --clusterrole=kelos-console-admin \
  --user=github:company:alice
```

The administrator can then select the namespace, choose **Add member**, enter a
GitHub login name exactly as shown on the user’s GitHub profile (case-sensitive),
and assign **User** or **Admin** access. The Console adds the
configured username prefix automatically. A namespace grant does not bypass the
configured organization or team sign-in restrictions.

User identities use the prefixed GitHub login name, such as
`github:company:alice`, rather than an immutable numeric account ID. Login
names can change and be reused. Update User RoleBindings when accounts are
renamed or removed, and choose identity prefixes unique to each GitHub/GHES
instance. For immutable personal identities, use OIDC with stable subjects.
GitHub groups include all organization names and `org:team-slug` values
returned by the GitHub API for the user's OAuth token; `org` and `team` do not
filter these groups. Kelos accepts at most 1024 groups, 256 bytes per group, and
65536 bytes (64 KiB) for the comma-separated group header, before adding the
configured prefix. All groups are retained for RBAC; exceeding any of these
limits returns 401 rather than truncating the identity. Large sessions also
require ingress request and response header limits that accommodate the proxy's
session cookies. Groups are loaded at sign-in; the proxy's five-minute token
validation does not reload organization or team membership. Sign out and sign
in again to update these claims.

Removing a user from a GitHub organization or team does not end their existing
Console login or update its groups. Activity can keep renewing the eight-hour
cookie, so waiting eight hours does not guarantee access ends. To invalidate
an existing login, [revoke the user's OAuth grant or access token for the app](https://docs.github.com/en/rest/apps/oauth-applications#delete-an-app-authorization);
the proxy rejects that session on its next request after the five-minute
validation interval elapses. To invalidate all Console logins, rotate the
configured cookie secret and restart all Console server Pods; updating the
Secret alone does not reload the proxy's cookie secret. Do this when tightening
`org` or `team` restrictions to require existing users to sign in again.
Kubernetes RoleBinding changes affect subsequent requests. Token revocation and
RBAC changes do not terminate established WebSockets; restart the Console server
Pods to disconnect them.

GitHub mode accepts the same `clientSecretKey`, `cookieSecretKey`, `image`,
`reverseProxy`, and `trustedProxyIPs` settings as OIDC mode. Its cookies are
Secure, HttpOnly, and use a separate name from OIDC cookies. Do not combine
`auth.github` with `auth.oidc` or static-token settings. When changing the
provider instance, use a separate cookie secret and identity prefixes.

### Private Session artifacts

Artifacts are disabled by default. To enable [private Session
artifacts](../../../../docs/reference.md#private-session-artifacts) in one watched
workload namespace, add both artifact values below to your existing Console
settings. Keep the same Console authentication settings for Helm or `kelos install`.

This lets **every Session in that namespace** publish private pages,
including existing Sessions on upgrade. Size the claim for that workload.
Keep the same claim to retain stored pages and private IDs. Existing
pages stay private. Console prepares publication automatically, including
for running Pods with the named-page runtime. A new Pod may need a few
seconds for setup. If an older runtime asks you to enable publishing,
retry after Console has initialized the Session. Upgrade Console first.

With `staticToken`, keep `consoleServer.secretName` set to the existing token
Secret. Everyone with that token shares the Console's permissions, including
viewing and managing artifacts across Sessions in the selected namespace.
With `oidc` or `github`, each viewer needs chat access to the owning Session
and managing artifacts also requires permission to patch it.

A signed-in manager can create a separate unlisted link for one page
revision. Anyone who can reach that URL can view it without signing in.
The managed OAuth2 Proxy allows anonymous GET and HEAD only for the
additional path pattern `^/shared-artifacts/[A-Z2-7]{26}/$` when artifacts
are configured. If another proxy enforces login, allow just these methods
and paths for link recipients. Keep the Console behind HTTPS and exclude
shared URLs from access logs, analytics and caches. No Service or ingress
is created specifically for sharing.

```yaml
consoleServer:
  enabled: true
  replicas: 1
  artifacts:
    namespace: team-a
    claimName: console-artifacts
```

Create the claim in the release namespace first. Use a dedicated private volume
that supports atomic file replacement and is writable by group 65532. Keep
untrusted workloads and users who can mount this claim out of that namespace.
The chart requires a different workload namespace and uses a single Console
replica with the Recreate strategy, so upgrades interrupt Console access.
Each Session can publish eight pages up to 1 MiB each. Allow just over 8 MiB
per full Session for pages and metadata, plus room for a temporary
copy of a Session during replacement. The chart does not create or delete
the claim. The claim contains private pages, publication state and active
shared links. Protect backups as private Session data. Restoring a backup
can restore links that were active when it was made.

If a Session's record is unreadable, Console cannot update or remove its
pages. Stop the writer before repairing the volume. Restore the affected
`session-<uid>.tar` from a trusted backup or move it out of the directory
to start that Session with no pages. Restart Console to rebuild the index.

When enabling artifacts on an existing Console with Helm 4, add
`--server-side=false` to `helm upgrade`. Server-side apply can retain the
Deployment's default rolling update settings, which Kubernetes rejects with
the Recreate strategy. Helm 3 and `kelos install` need no extra flag.

Only the selected namespace gets the additional `kelos-console-artifacts`
Role and RoleBinding. They let Console get StatefulSets to verify the
publishing Pod's ownership. Publishing uses the Session's existing permission
to patch its own metadata and Console's existing Pod exec access. There is
no new agent credential or public upload endpoint. Standalone Console servers
use `--artifact-namespace` and `--artifact-directory` with equivalent RBAC
and exclusive access to a private persistent directory.

Use **Stop sharing** on individual pages before disabling the feature if
you want their shared links to stay invalid when you reuse the claim.
Disabling artifacts stops serving pages and cleaning up deleted Sessions,
but the claim retains its data. If using `kelos install`, remove the
`kelos-console-artifacts` RoleBinding and Role from the old namespace when
disabling or changing namespaces. The install command does not prune omitted
objects on upgrade.

### Console background notifications

Choose a dedicated namespace for subscription data, separate from the chart
release namespace. Do not place credentials or unrelated Secrets there.
Set `consoleServer.webPush.storageNamespace` to that namespace and
`consoleServer.webPush.enabled: true` to deliver Session completion, failure,
and input-request alerts while the Console is suspended or closed. Set
`consoleServer.webPush.secretName` to a signing Secret name in the release
namespace and `consoleServer.webPush.subject` to the operator's `mailto:` or
HTTPS contact URL. Web Push is disabled by default.

`kelos install` creates the storage namespace and signing Secret if absent,
generating a persistent VAPID P-256 key pair. It validates and preserves existing
keys across upgrades. Invalid or mismatched keys fail installation. Dry runs
do not create resources or generate keys.

For direct Helm installs, create the storage namespace and signing Secret
before installing the chart. The Secret must contain `public-key` and
`private-key` entries with a VAPID P-256 key pair in URL-safe, unpadded base64.
Keys are mounted as files, and invalid configuration prevents Console startup.

Users must enable **Browser notifications** and reopen the Console once to
register. iPhone and iPad users must open the installed Home Screen web app.
Preserve the VAPID keys across upgrades. Subscription Secrets and the delivery
Lease reside in the dedicated storage namespace. The chart grants the Console
ServiceAccount get, list, create, update, and delete access to every Secret in
that namespace. The VAPID keys and authentication Secrets remain in the release
namespace and receive no additional API permissions. The storage namespace
and subscription data are retained on uninstall; the Console
storage Role and RoleBinding are removed by `kelos uninstall`.
The Console requires outbound HTTPS access to browser push services.
See [the Console notification reference](../../../../docs/reference.md)
for subscription scope, expiry, authorization, and delivery limitations.

### Console context-source Secrets

Apart from the dedicated namespace used by optional Web Push storage, the chart
does not grant the Console ServiceAccount access to Secrets. For
manual TaskSpawner runs that use authenticated context sources, grant `get` on
each referenced Secret in the TaskSpawner's namespace. For example:

```yaml
apiVersion: rbac.authorization.k8s.io/v1
kind: Role
metadata:
  name: kelos-console-context-secrets
  namespace: team-frontend
rules:
  - apiGroups: [""]
    resources: [secrets]
    resourceNames: [context-auth]
    verbs: [get]
---
apiVersion: rbac.authorization.k8s.io/v1
kind: RoleBinding
metadata:
  name: kelos-console-context-secrets
  namespace: team-frontend
roleRef:
  apiGroup: rbac.authorization.k8s.io
  kind: Role
  name: kelos-console-context-secrets
subjects:
  - kind: ServiceAccount
    name: kelos-console-server
    namespace: kelos-system
```

Replace `team-frontend`, `context-auth`, and the ServiceAccount namespace with
the TaskSpawner namespace, Secret name, and chart release namespace.
Context-source requests use the Console ServiceAccount's access, rather than
the signed-in user's Secret permissions. Template values can affect the request
URL, headers, and body; users can read fetched context rendered into their Tasks.

### Console namespaces

The Console operates on one active namespace at a time and can switch it live
from the sidebar. `consoleServer.defaultNamespace` sets the initial namespace.
It defaults to the first entry in `watchNamespaces`, or `default` for a
cluster-wide installation. It must be a watched namespace that already exists. All Console inventory and Session form options are loaded only
from the active namespace. The creation form and selected Session header can
assign Sessions to sidebar sections.
Assignments are stored in the `kelos.dev/session-section` annotation, and
the controls list existing section names in the active namespace or create a
section once for later reuse. In the sidebar, Sessions can be dragged between
sections, and section headings, including **Unsectioned**, can be dragged or
moved with arrow controls. Each browser stores section order separately for each
namespace. The selected Session's **Rename** control sets a web-only display
name without changing the Kubernetes resource name. Display names are stored in
the `kelos.dev/session-display-name` annotation; clearing the value restores the
resource name. The creation dialog can generate a new Session from an existing
Session in that namespace,
copying its complete `Session.spec` into the form and editable YAML manifest but
not copying its metadata, conversation, or volume data. The creation form
accepts provider, credentials, model, Workspace, AgentConfig references, and an
optional persistent volume claim. In YAML mode, the server applies one
`kelos.dev/v1alpha2` Session manifest in the active namespace. The manifest may
also include labels, annotations, the complete `WorkerSpec`, and an optional
persistent volume claim.

## Uninstall

To uninstall the Helm release:

```bash
helm uninstall kelos -n kelos-system
```

By default, Helm removes the controller but preserves the Kelos CRDs and
their custom resources during uninstall.

For a full cleanup, use `kelos uninstall` instead of `helm uninstall`, or delete
all Kelos custom resources while the controller is still running, upgrade the
release with `crds.keep=false`, and then uninstall the chart.

`kelos uninstall` also removes Console membership RoleBindings labeled
`kelos.dev/console-membership=true` across all namespaces. Unlabeled bootstrap
and externally managed bindings remain; remove them separately if their grants
should not become active again when the Console roles are reinstalled. Helm
uninstall does not remove membership bindings created through Console.

## Webhook Server Configuration

The chart includes an optional webhook server for GitHub integration. It is disabled by default and must be explicitly enabled.

### Prerequisites

1. Create secrets containing webhook signing secrets:

```bash
# GitHub webhook secret
kubectl create secret generic github-webhook-secret \
  --from-literal=WEBHOOK_SECRET=your-github-webhook-secret \
  -n kelos-system
```

2. Configure webhooks in your GitHub repositories to send events to your webhook endpoints.

### Enable Webhook Servers

```bash
helm upgrade --install kelos oci://ghcr.io/kelos-dev/charts/kelos \
  -n kelos-system \
  --create-namespace \
  --set webhookServer.sources.github.enabled=true \
  --set webhookServer.sources.github.secretName=github-webhook-secret \
  --set webhookServer.ingress.enabled=true \
  --set webhookServer.ingress.host=webhooks.your-domain.com \
  --set webhookServer.ingress.className=nginx \
  --set webhookServer.ingress.tls.enabled=true \
  --set-json 'webhookServer.ingress.annotations={"cert-manager.io/cluster-issuer":"letsencrypt-prod"}'
```

### Webhook Configuration Options

```yaml
webhookServer:
  image: ghcr.io/kelos-dev/kelos-webhook-server
  sources:
    github:
      enabled: false          # Enable GitHub webhook server
      replicas: 1            # Number of replicas
      secretName: ""         # Secret containing WEBHOOK_SECRET
  ingress:
    enabled: false           # Enable ingress for external access
    className: ""           # Ingress class name (e.g., nginx)
    host: ""               # Hostname for webhook endpoints
    annotations: {}        # Additional ingress annotations
    tls:
      enabled: false         # Enable TLS for the ingress
      secretName: ""         # Secret name containing TLS certificate
```

### TLS Configuration

The webhook ingress supports TLS termination for secure HTTPS connections. TLS is strongly recommended for production deployments.

#### Option 1: Use cert-manager for automatic certificate management

Install cert-manager first if it is not already present. Follow the
[cert-manager installation documentation](https://cert-manager.io/docs/installation/)
for the current recommended installation method.

```bash
# Configure with cert-manager annotations
helm upgrade --install kelos oci://ghcr.io/kelos-dev/charts/kelos \
  -n kelos-system \
  --set webhookServer.sources.github.enabled=true \
  --set webhookServer.sources.github.secretName=github-webhook-secret \
  --set webhookServer.ingress.enabled=true \
  --set webhookServer.ingress.host=webhooks.your-domain.com \
  --set webhookServer.ingress.className=nginx \
  --set webhookServer.ingress.tls.enabled=true \
  --set-json 'webhookServer.ingress.annotations={"cert-manager.io/cluster-issuer":"letsencrypt-prod"}'
```

#### Option 2: Use existing TLS certificate

```bash
# Create TLS secret manually
kubectl create secret tls webhook-tls-secret \
  --cert=path/to/tls.crt \
  --key=path/to/tls.key \
  -n kelos-system

# Configure ingress to use the secret
helm upgrade --install kelos oci://ghcr.io/kelos-dev/charts/kelos \
  -n kelos-system \
  --set webhookServer.ingress.enabled=true \
  --set webhookServer.ingress.host=webhooks.your-domain.com \
  --set webhookServer.ingress.tls.enabled=true \
  --set webhookServer.ingress.tls.secretName=webhook-tls-secret
```

### Webhook Endpoints

When enabled, the webhook servers expose the following endpoints:

- **GitHub**: `https://your-host/webhook/github`

### Example Values File

See `examples/helm-values-webhook.yaml` for a complete example configuration.

### Gateway API (Alternative to Ingress)

Kelos webhook servers can be exposed via the Kubernetes Gateway API instead of an Ingress. See `examples/gateway-api-webhook.md` for prerequisites, configuration, and a provider comparison (Istio, Envoy Gateway, Kong, Nginx Gateway Fabric). The companion values file is `examples/webhook-gateway-values.yaml`.

### Concurrency Behavior

For webhook-driven TaskSpawners, see `examples/webhook-concurrency.md` for how `maxConcurrency` enforcement works (events accepted with HTTP 200 and skipped when at the limit), monitoring tips, and troubleshooting guidance.

## External results storage

Create the bucket and configure Google Application Default Credentials for
the controller. With GKE Workload Identity, use a Google service account with
object read and create permissions on the bucket. When linking accounts, grant
the controller's Kubernetes service account permission to use that identity.
Keep the source identity separate from worker identities. Enable uniform bucket-level
access for [Credential Access Boundaries](https://docs.cloud.google.com/iam/docs/downscoping-short-lived-credentials).

```yaml
controllerServiceAccountAnnotations:
  iam.gke.io/gcp-service-account: kelos-controller@example.iam.gserviceaccount.com
resultsStorage:
  backends:
    - name: default-gcs
      type: gcs
      gcs:
        bucket: kelos-results
```

All Task authors in watched namespaces can select a configured backend.
Controller access to Google STS and worker access to the Cloud Storage API
are required. Set bucket lifecycle policies for published and abandoned files.
Kelos needs no object delete permissions.

External results on WorkerPools require `admissionWebhooks.enabled: true`
and `WorkerPool.spec.enableExternalResults: true` on each participating pool.
With backends configured, the chart installs a MutatingWebhookConfiguration
for opted-in worker Pods in watched namespaces. Enabling external results on
a pool changes its Pod template. Allow existing work to finish before rollout.
Each opted-in worker receives a separate Secret mount. Its shared service account does
not need Secret read permission. Use a pool only within a single trust domain.
Workers reuse their workspace and a copied bearer token can still be used
until expiry. Restrict Pod creation, Secret access and workload overrides
appropriately in each namespace.

See [external results storage](../../../../docs/reference.md#external-results-storage)
for selection, result retrieval and changes to configured backends.
