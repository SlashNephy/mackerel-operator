# mackerel-operator

`mackerel-operator` manages [Mackerel](https://mackerel.io) resources from Kubernetes.
It ships as a Helm chart with two independent components:

- **Monitor controllers**: synchronize [monitor resources](#monitor-kinds), such as `ExternalMonitor`, with Mackerel monitors, repair drift, and never overwrite or delete monitors that the operator does not own.
- **mackerel-container-agent injector** (optional): adds mackerel-container-agent to labeled Pods as a native sidecar.

The design is described in [docs/spec.md](https://github.com/SlashNephy/mackerel-operator/blob/main/docs/spec.md).

## Requirements

| Component | Kubernetes |
|---|---|
| Monitor controllers | 1.25 or later |
| mackerel-container-agent injector | 1.36 or later |

The injector is disabled by default, so the chart installs on 1.25 or later as long as it stays disabled.

## Installation

Create a Secret that contains the Mackerel API key:

```bash
kubectl create namespace mackerel-operator-system
kubectl create secret generic mackerel-api-key \
  --namespace mackerel-operator-system \
  --from-literal=apiKey=...
```

Install the chart from the Helm repository:

```bash
helm repo add mackerel-operator https://slashnephy.github.io/mackerel-operator
helm install mackerel-operator mackerel-operator/mackerel-operator \
  --namespace mackerel-operator-system
```

Then create an `ExternalMonitor`:

```yaml
apiVersion: mackerel.starry.blue/v1alpha1
kind: ExternalMonitor
metadata:
  name: api-health
  namespace: default
spec:
  name: API health check
  service: my-service
  url: https://api.example.com/healthz
  expectedStatusCode: 200
  maxCheckAttempts: 3
```

Check the result:

```bash
kubectl get externalmonitors --all-namespaces
```

If `READY` is `False`, the `Ready` condition holds the [reason](#troubleshooting).

## Configuration

The main chart values are listed below.
See [values.yaml](https://github.com/SlashNephy/mackerel-operator/blob/main/charts/mackerel-operator/values.yaml) for all of them.

| Value | Default | Description |
|---|---|---|
| `mackerel.apiKeySecret.name` | `mackerel-api-key` | Secret that contains the Mackerel API key |
| `mackerel.apiKeySecret.key` | `apiKey` | Key in that Secret |
| `policy` | `upsert-only` | What happens to a monitor when its CR is deleted. See [Deletion policy](#deletion-policy) |
| `ownerID` | `default` | Identifies this installation. Use a different value for each cluster that shares a Mackerel organization, and do not change it afterwards |
| `secretWatch.disabled` | `false` | Stops watching Secrets. See [Header values from a Secret](#header-values-from-a-secret) |
| `agentInjector.enabled` | `false` | Enables the [agent injector](#injecting-mackerel-container-agent) |

### Deletion policy

- `upsert-only` creates and updates monitors, and keeps them in Mackerel when the CR is deleted.
- `sync` also deletes the monitor when the CR is deleted, but only if this installation owns it.

## Monitor Kinds

Each type of Mackerel monitor has a Kind of its own:

| Kind | Mackerel monitor |
|---|---|
| `ExternalMonitor` | External (HTTP/HTTPS) monitor |
| `HostMetricMonitor` | Host metric monitor |
| `ServiceMetricMonitor` | Service metric monitor |
| `ConnectivityMonitor` | Host connectivity monitor |
| `ExpressionMonitor` | Expression monitor |
| `QueryMonitor` | Query (PromQL) monitor |
| `AnomalyDetectionMonitor` | Anomaly detection for roles |

There is a [sample](https://github.com/SlashNephy/mackerel-operator/tree/main/config/samples) of each Kind, and the [specification](https://github.com/SlashNephy/mackerel-operator/blob/main/docs/spec.md#2-crd) lists the fields, the defaults, and the validation rules.
For example, a `QueryMonitor` looks like this:

```yaml
apiVersion: mackerel.starry.blue/v1alpha1
kind: QueryMonitor
metadata:
  name: http-error-rate
  namespace: default
spec:
  name: HTTP error rate
  query: sum(rate(http_requests_total{status=~"5.."}[5m])) / sum(rate(http_requests_total[5m]))
  operator: ">"
  warning: "0.01" # quote decimal values
  critical: "0.05"
```

To list the resources of every Kind:

```bash
kubectl get externalmonitors,hostmetricmonitors,servicemetricmonitors,connectivitymonitors,expressionmonitors,querymonitors,anomalydetectionmonitors --all-namespaces
```

### Behavior common to all Kinds

The CR is the source of truth.
A change made in the Mackerel web UI, including muting, is reverted within about a minute, and an omitted field is reset to its default.
These fields are exceptions:

- `memo` is written only when the monitor is created. After that, edit it in Mackerel; the operator maintains only its ownership marker at the end of the memo.
- `headers` of an `ExternalMonitor` is not managed when it is omitted. Mackerel adds `Cache-Control: no-cache` to new monitors, and the operator leaves it in place. Set `headers: []` to remove every header.
- `trainingPeriodFrom` of an `AnomalyDetectionMonitor` is not managed when it is omitted.

Mackerel does not allow the `query` of a `QueryMonitor` or the `metric` of a `ServiceMetricMonitor` or `HostMetricMonitor` to change.
To change one, create a CR with another name and delete the old one.
With the `upsert-only` policy, also delete the old monitor in Mackerel.
If you recreate the CR under the same name instead, the operator finds the old monitor and reports `ProviderError` with `cannot change target.` until you delete that monitor.

### Adopting an existing monitor

If Mackerel already has a monitor of the same type and with the same name as the CR, the operator adopts it only when every setting matches.
Otherwise, it leaves the monitor untouched and reports `OwnershipLost`.
To adopt it, set the fields in the CR to the values that Mackerel currently holds, and change them after the CR becomes `Ready`.

### Troubleshooting

| `Ready` reason | What to do |
|---|---|
| `Synced` | Nothing. The monitor matches the CR |
| `OwnershipLost` | The monitor belongs to another installation or CR, or it cannot be [adopted](#adopting-an-existing-monitor) because its settings differ |
| `SecretNotFound` | Create the Secret or the key that a header refers to. The monitor is left untouched until then |
| `SecretError` | Allow the operator to read the Secret |
| `ProviderError` | Read the message. A request to Mackerel failed, or several monitors have the same name |
| `InvalidSpec` | Read the message and fix the spec |

If a CR has no `Ready` condition, the operator may have started before its CRD was installed.
In that case, the log contains `The CRD is not installed`; restart the operator.

## Using ExternalMonitor

This example sets most of the fields:

```yaml
apiVersion: mackerel.starry.blue/v1alpha1
kind: ExternalMonitor
metadata:
  name: graphql-health
  namespace: default
spec:
  name: GraphQL health check
  service: my-service
  url: https://api.example.com/graphql
  method: POST
  headers:
    - name: Content-Type
      value: application/json
  requestBody: '{"query":"{ health }"}'
  notificationInterval: 10
  expectedStatusCode: 200
  containsString: ok
  responseTimeDuration: 5
  responseTimeWarning: 3000
  responseTimeCritical: 5000
  certificationExpirationWarning: 30
  certificationExpirationCritical: 14
  isMute: false
  followRedirect: true
  skipCertificateVerification: false
  maxCheckAttempts: 3
  dualstack: ipv4 # ipv4, ipv6, or auto (IPv6 first, then IPv4)
  memo: Check the connection to the API.
```

The [field reference](https://github.com/SlashNephy/mackerel-operator/blob/main/docs/spec.md#22-externalmonitor-spec) lists the defaults and the validation rules.

### Header values from a Secret

A header `value` is stored in plain text in the CR.
Read credentials from a Secret in the same namespace instead:

```yaml
spec:
  headers:
    - name: Authorization
      valueFrom:
        secretKeyRef:
          name: api-credentials
          key: token
```

The operator watches the referenced Secrets and updates the monitor when one is rotated.
Mackerel still stores the resolved value and returns it unmasked to anyone with API access.

By default, the operator can read Secrets in every namespace.
To avoid that, set `secretWatch.disabled=true`: the chart then grants no Secret permissions, and rotated values are picked up by the periodic resync, normally within a minute.
Grant `get` on each referenced Secret yourself:

```yaml
apiVersion: rbac.authorization.k8s.io/v1
kind: Role
metadata:
  name: mackerel-operator-secrets
  namespace: default
rules:
  - apiGroups: [""]
    resources: [secrets]
    resourceNames: [api-credentials]
    verbs: [get]
---
apiVersion: rbac.authorization.k8s.io/v1
kind: RoleBinding
metadata:
  name: mackerel-operator-secrets
  namespace: default
roleRef:
  apiGroup: rbac.authorization.k8s.io
  kind: Role
  name: mackerel-operator-secrets
subjects:
  - kind: ServiceAccount
    name: mackerel-operator # for a release named mackerel-operator
    namespace: mackerel-operator-system
```

## Injecting mackerel-container-agent

The chart can inject [mackerel-container-agent](https://github.com/mackerelio/mackerel-container-agent) into Pods with a `MutatingAdmissionPolicy`.
The operator itself is not involved, so Pod creation does not depend on it.

1. Enable the injector:

   ```bash
   helm upgrade mackerel-operator mackerel-operator/mackerel-operator \
     --namespace mackerel-operator-system \
     --reset-then-reuse-values \
     --set agentInjector.enabled=true
   ```

2. Bind the ClusterRole of the chart to the ServiceAccount of the workload, so that the agent can read metrics from the kubelet:

   ```yaml
   apiVersion: rbac.authorization.k8s.io/v1
   kind: ClusterRoleBinding
   metadata:
     name: my-app-mackerel-agent
   roleRef:
     apiGroup: rbac.authorization.k8s.io
     kind: ClusterRole
     name: mackerel-operator-agent # for a release named mackerel-operator
   subjects:
     - kind: ServiceAccount
       name: my-app
       namespace: app
   ```

   The role grants `get` on `nodes/pods`, `nodes/stats`, and `nodes/spec` for every node, and every container in the Pod shares the token.
   Bind it only to ServiceAccounts of Pods that run the agent.

3. Create a Secret with the API key in the namespace of the Pod, and label and annotate the Pod template:

   ```yaml
   spec:
     template:
       metadata:
         labels:
           agent.mackerel.starry.blue/inject: "true"
         annotations:
           agent.mackerel.starry.blue/apikey-secret-name: mackerel-agent-api-key
           agent.mackerel.starry.blue/roles: "my-service:app"
   ```

4. Roll out the workload. Only newly created Pods are injected.

| Key | Kind | Required | Description |
|---|---|---|---|
| `agent.mackerel.starry.blue/inject` | Label | Yes | `"true"` opts the Pod in |
| `agent.mackerel.starry.blue/apikey-secret-name` | Annotation | Yes | Secret that contains the API key. Nothing is injected without this annotation |
| `agent.mackerel.starry.blue/apikey-secret-key` | Annotation | No | Key in that Secret. Defaults to `MACKEREL_APIKEY` |
| `agent.mackerel.starry.blue/roles` | Annotation | No | Passed as `MACKEREL_ROLES` |
| `agent.mackerel.starry.blue/config-configmap-name` | Annotation | No | ConfigMap whose `mackerel-agent.conf` is used as the agent configuration |

If the Secret or the key is missing, the app container still starts and only the agent fails.
The injected container satisfies the `restricted` Pod Security Standard by default; override `agentInjector.securityContext` to change it.

## Upgrading

Helm does not upgrade CRDs, so apply the CRDs of the new version, including those of new Kinds, before upgrading the chart:

```bash
VERSION=<new chart version>
helm repo update mackerel-operator
helm show crds mackerel-operator/mackerel-operator --version "$VERSION" | kubectl apply --server-side --force-conflicts -f -
helm upgrade mackerel-operator mackerel-operator/mackerel-operator \
  --namespace mackerel-operator-system \
  --version "$VERSION" \
  --reset-then-reuse-values
```

If the CRD of a new Kind is missing, only the controller of that Kind is disabled until the CRD is installed and the operator is restarted.

Some versions made the operator manage additional fields.
If you upgrade across one of them, copy the values you rely on into the CR **before** upgrading, because the first reconcile overwrites values set elsewhere.

| Upgrading from | Newly managed fields | What happens if the CR omits them |
|---|---|---|
| Earlier than 0.2.0 | `isMute`, `followRedirect`, `skipCertificateVerification`, `maxCheckAttempts`, `requestBody`, `headers` | They are reset to their defaults, except `headers`, which 0.3.0 and later leave alone. A monitor muted in the web UI is **unmuted**, which can fire alerts immediately |
| Earlier than 0.3.0 | `dualstack` | The monitor is reset to IPv4. A URL that resolves only over IPv6 starts failing |

Version 0.2.0 also removed the `Cache-Control: no-cache` header, which Mackerel adds by default, from monitors whose CR omits `headers`.
Later versions do not restore it.
If a monitor lost it, add it to the CR:

```yaml
spec:
  headers:
    - name: Cache-Control
      value: no-cache
```

## Development

The toolchain (Go, golangci-lint, Helm, kind, and Kubebuilder) is pinned in [mise.toml](https://github.com/SlashNephy/mackerel-operator/blob/main/mise.toml).

```bash
mise install
```

| Command | Description |
|---|---|
| `make build` | Build the manager binary |
| `make generate manifests` | Regenerate the DeepCopy code, CRDs, and RBAC manifests |
| `make lint` | Run golangci-lint |
| `make test` | Run the unit tests and the envtest suites |
| `make test-e2e` | Run the e2e tests on a kind cluster |
| `make help` | List every target |

`make manifests` also copies the CRDs to `charts/mackerel-operator/crds/`.
After adding a Kind, update the RBAC rules in `charts/mackerel-operator/templates/rbac.yaml` by hand.

To run the operator against the current kubeconfig context:

```bash
export MACKEREL_APIKEY=...
make install
go run ./cmd/main.go --policy=upsert-only --owner-id=dev
```

The release process is described in [docs/spec.md](https://github.com/SlashNephy/mackerel-operator/blob/main/docs/spec.md#8-compatibility-testing-release).
