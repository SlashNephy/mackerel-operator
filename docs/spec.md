# mackerel-operator Specification

- Status: Living document. It describes the behavior of the `main` branch; update it in the same pull request as the behavior it describes.
- Last updated: 2026-12-27

## 1. Purpose and scope

mackerel-operator manages [Mackerel](https://mackerel.io) resources from Kubernetes.
It is distributed as a Helm chart with two independent components.

| Component | Implementation | Purpose |
|---|---|---|
| Monitor controllers | A Kubebuilder / controller-runtime manager | Synchronize monitor resources, such as `ExternalMonitor`, with Mackerel monitors |
| Agent injector | A `MutatingAdmissionPolicy` rendered by the chart (§4) | Injects mackerel-container-agent into labeled Pods as a native sidecar |

The controller borrows its model from external-dns: the desired state comes from Kubernetes, the actual state comes from the provider, ownership metadata prevents conflicts, and a policy flag controls deletion.
It has four goals.

1. **Protection of other monitors**: a monitor that the operator does not own is never overwritten or deleted. An unowned monitor is only taken over when its settings already match the CR (§3.4).
2. **Conflict prevention**: several operator instances can share one Mackerel organization without fighting over the same monitor (§3.1).
3. **Drift repair**: when an owned monitor is changed outside Kubernetes, its managed fields are reverted to the CR (§3.5).
4. **Safe deletion by default**: deleting a CR leaves the monitor in Mackerel unless deletion is enabled explicitly (§3.6).

**Out of scope**

- Generating monitors from other resources, such as Ingress or HTTPRoute annotations
- Reading the operator's own Mackerel API key through the Kubernetes API (it is passed as an environment variable, §5)
- Creating the Secrets and RBAC bindings that injected agents need in each workload namespace (§4.4)

**Trust model**

The monitor Kinds are namespaced, but every CR is synchronized to the same Mackerel organization with the same API key.
The operator does not isolate tenants from each other, so CR authors are assumed to be trusted.
Secret references are limited to the namespace of the CR (§2.4).

## 2. CRD

### 2.1 Naming

| Item | Value |
|---|---|
| API group | `mackerel.starry.blue/v1alpha1` |
| Scope | Namespaced |

One CR corresponds to one Mackerel monitor.
Each monitor type has a Kind of its own, because Mackerel does not allow the type of a monitor to change and every type has different required fields.

| Kind | Resource | Type in the Mackerel API | Fields |
|---|---|---|---|
| `ExternalMonitor` | `externalmonitors` | `external` | §2.2–§2.4 |
| `QueryMonitor` | `querymonitors` | `query` | §2.5 |
| `ExpressionMonitor` | `expressionmonitors` | `expression` | §2.5 |
| `ServiceMetricMonitor` | `servicemetricmonitors` | `service` | §2.5 |
| `HostMetricMonitor` | `hostmetricmonitors` | `host` | §2.5 |
| `ConnectivityMonitor` | `connectivitymonitors` | `connectivity` | §2.5 |
| `AnomalyDetectionMonitor` | `anomalydetectionmonitors` | `anomalyDetection` | §2.5 |

### 2.2 `ExternalMonitor` spec

Field names follow the Mackerel API, except `name`, which defaults to a value derived from the CR.

| Field | Type | When omitted | Validation | Meaning |
|---|---|---|---|---|
| `url` | string | Required | `^https?://.+` | URL to check |
| `name` | string | `<namespace>/<name>` of the CR | | Monitor name in Mackerel |
| `service` | string | Empty | | Mackerel service in which the response time is graphed. Mackerel requires it for response time monitoring |
| `method` | string | `GET` | `GET`, `POST`, `PUT`, `DELETE` | Request method |
| `requestBody` | string | Empty | | Request body |
| `headers` | list | Not managed (§2.3) | List map keyed by `name` | Request headers |
| `notificationInterval` | int | Unset | ≥ 10 | Notification resend interval in minutes |
| `expectedStatusCode` | int | Unset | 100–599 | Status code judged as OK |
| `containsString` | string | Empty | | String the response body must contain |
| `responseTimeDuration` | int | Unset | ≥ 1. Required when a response time threshold is set | Period in minutes over which the response time is averaged. Mackerel accepts 1–10 |
| `responseTimeWarning` | int | Unset | ≥ 0 | Response time threshold in milliseconds |
| `responseTimeCritical` | int | Unset | ≥ 0 | Response time threshold in milliseconds |
| `certificationExpirationWarning` | int | Unset | ≥ 0 | Certificate expiration threshold in days |
| `certificationExpirationCritical` | int | Unset | ≥ 0 | Certificate expiration threshold in days |
| `isMute` | bool | `false` | | Mute the monitor |
| `followRedirect` | bool | `false` | | Follow redirects |
| `skipCertificateVerification` | bool | `false` | | Skip TLS certificate verification |
| `maxCheckAttempts` | int | `1` | 1–10 | Consecutive failures before an alert |
| `dualstack` | string | Behaves as `ipv4` (§3.5) | `ipv4`, `ipv6`, `auto` | IP version. `auto` tries IPv6 first and falls back to IPv4 |
| `memo` | string | Empty | ≤ 1900 characters | Memo written when the monitor is created (§3.1) |

Cross-field rules are written in CEL, so the API server rejects a violation without a webhook:

- `responseTimeWarning` and `responseTimeCritical` each require `responseTimeDuration`.
- A header sets exactly one of `value` and `valueFrom`.

Constraints that Mackerel applies on top of these, such as `service` being required for response time monitoring, are not checked by the CRD.
Mackerel rejects such a spec and the CR reports `ProviderError` (§6).

The booleans and `maxCheckAttempts` are plain types with CRD defaults rather than pointers.
Mackerel has no "unset" state for them that differs from the default, so the CRD does not offer one either.

### 2.3 `headers`: omitted and empty are different

`headers` is a pointer to a list, because Mackerel adds `Cache-Control: no-cache` to every external monitor created without headers (§9.1).
That default stops a CDN or a reverse proxy from answering a check with a cached `200`, so the operator must not remove it by accident.

| `spec.headers` | Behavior |
|---|---|
| Omitted | Headers are not managed. Creation leaves them to Mackerel, updates send the live headers back, and differences are not drift |
| `[]` | Every header is removed, including the default |
| Non-empty | The live headers are replaced with exactly this list |

A header name must match the RFC 7230 token character set minus the backtick, up to 256 characters.
Excluding the backtick keeps the pattern writable as a Go raw string literal.

### 2.4 Header values from a Secret

`valueFrom.secretKeyRef` (`name` and `key`) reads a header value from a Secret in the namespace of the CR.

- There is no `optional` field, unlike `corev1.SecretKeySelector`. A reference that cannot be resolved blocks the reconciliation, because writing a partial header set could turn a working check into a failing one.
- Values are read through the uncached API reader. Caching them would keep the plain text of every Secret in the cluster in the memory of the operator.
- By default, the operator watches Secret metadata, and a field index maps a Secret event to the CRs in the same namespace that reference it. Rotating a Secret therefore triggers a reconciliation.
- With `--disable-secret-watch`, the watch is not registered. Rotation is picked up by the periodic resync (§3.2) instead, and the operator only needs `get` on the referenced Secrets.
- Resolved values take part in the desired-state hash (§3.1), so a rotation changes the hash.

This protects the value at rest in the cluster only.
Mackerel stores the resolved value and returns it unmasked to anyone with API access.

### 2.5 Other monitor Kinds

§3 applies to these Kinds as it does to `ExternalMonitor`, except for the parts about headers and Secrets.

**Common fields**

| Field | Type | When omitted | Validation | Meaning |
|---|---|---|---|---|
| `name` | string | `<namespace>/<name>` of the CR | | Monitor name in Mackerel |
| `memo` | string | Empty | ≤ 1900 characters | Memo written when the monitor is created (§3.1) |
| `isMute` | bool | `false` | | Mute the monitor |
| `notificationInterval` | int | Unset | ≥ 10 | Notification resend interval in minutes |

**Thresholds**

| Field | Type | When omitted | Validation | Meaning |
|---|---|---|---|---|
| `operator` | string | Required | `>`, `<` | Compares the observed value, on the left, with the thresholds |
| `warning`, `critical` | quantity | Unset | At least one is required, except for `ServiceMetricMonitor` | Thresholds. `0` is a threshold and differs from an unset one |

The thresholds are Kubernetes quantities, because Kubernetes API conventions discourage floating-point fields.
`200G` and `1Ti` are valid, a decimal value has to be quoted (`"90.5"`), and values are rounded up to nine decimal places.
They are converted to the nearest `float64` before they are hashed and compared, so `0.5` and `500m` are the same threshold.
A CEL rule restricts the notation further than the pattern of a quantity, which accepts values that Kubernetes cannot parse, such as `1e1.5`.
A stored CR with such a value would break the watch of its Kind.

Fields marked as immutable cannot be changed in Mackerel after the monitor is created, so the CRD rejects the change.
The operator does not recreate the monitor, because the new one would have another ID: notification groups and downtimes that refer to the old ID would no longer apply, and open alerts would be closed.
To change such a field, create a CR with another name and delete the old one.

**`QueryMonitor`** (`querymonitors`) has the common fields, the thresholds, and the following.

| Field | Type | When omitted | Validation | Meaning |
|---|---|---|---|---|
| `query` | string | Required | Not empty, immutable | PromQL query |
| `legend` | string | Empty | | Label of each series in the graph of an alert |
| `evaluateBackwardMinutes` | int | `0` | 0–10 | Delay of the evaluation in minutes |

**`ExpressionMonitor`** (`expressionmonitors`) has the common fields, the thresholds, and the following.

| Field | Type | When omitted | Validation | Meaning |
|---|---|---|---|---|
| `expression` | string | Required | Not empty | Expression that produces a single series |
| `evaluateBackwardMinutes` | int | `2` | 2–10 | Delay of the evaluation in minutes |

**`ServiceMetricMonitor`** (`servicemetricmonitors`) has the common fields, the thresholds, and the following.
A missing-duration threshold alone is enough, so a CR can monitor only whether the metric is still being posted.

| Field | Type | When omitted | Validation | Meaning |
|---|---|---|---|---|
| `service` | string | Required | Not empty | Existing service in Mackerel |
| `metric` | string | Required | Not empty, immutable | Service metric name |
| `duration` | int | Required | 1–10 | Number of latest points to average |
| `maxCheckAttempts` | int | `1` | 1–10 | Consecutive failures before an alert |
| `missingDurationWarning`, `missingDurationCritical` | int | Unset | 10–10080, multiple of 10 | Minutes without a new point before an alert |

**Scopes**

| Field | Type | When omitted | Validation | Meaning |
|---|---|---|---|---|
| `scopes` | []string | All hosts | No duplicates | Services (`my-service`) and roles (`my-service:web`) whose hosts are monitored |
| `excludeScopes` | []string | None | No duplicates | Services and roles whose hosts are not monitored |

The services and roles have to exist in Mackerel.
A role is written without a space after the colon, although Mackerel shows it with one, so that a set cannot contain the same role in two spellings.

**`HostMetricMonitor`** (`hostmetricmonitors`) has the common fields, the thresholds, the scopes, and the following.

| Field | Type | When omitted | Validation | Meaning |
|---|---|---|---|---|
| `metric` | string | Required | Not empty, immutable | Host metric name, such as `cpu%` |
| `duration` | int | Required | 1–10 | Number of latest points to average |
| `maxCheckAttempts` | int | `1` | 1–10 | Consecutive failures before an alert |

**`ConnectivityMonitor`** (`connectivitymonitors`) has the common fields, the scopes, and the following.

| Field | Type | When omitted | Validation | Meaning |
|---|---|---|---|---|
| `alertStatusOnGone` | string | `CRITICAL` | `CRITICAL`, `WARNING` | Status of the alert when a host stops posting metrics |

**`AnomalyDetectionMonitor`** (`anomalydetectionmonitors`) has the common fields and the following.
At least one of the sensitivities is required.

| Field | Type | When omitted | Validation | Meaning |
|---|---|---|---|---|
| `scopes` | []string | Required | Roles only, at least one, no duplicates | Roles (`my-service:web`) whose hosts are monitored |
| `warningSensitivity`, `criticalSensitivity` | string | Unset | `insensitive`, `normal`, `sensitive` | Sensitivity for each alert status |
| `maxCheckAttempts` | int | `3` | 1–10 | Consecutive failures before an alert |
| `trainingPeriodFrom` | RFC 3339 time | Not managed | After 1970 | Time from which metrics are used for training |

Mackerel accepts only one anomaly detection monitor per role, and rejects the creation of a second one.
When the CR omits `trainingPeriodFrom`, the operator keeps the value in Mackerel, so a retraining started in the web UI survives an update.

## 3. Reconcile

### 3.1 Ownership marker

Mackerel monitors have no labels, so ownership is recorded at the end of the monitor memo as an HTML comment.

```text
<!-- heritage=mackerel-operator,resource=externalmonitor/default/api-health,owner=prod,hash=deadbee -->
```

| Key | Value |
|---|---|
| `heritage` | Always `mackerel-operator` |
| `resource` | `<kind>/<namespace>/<name>` of the CR, with the Kind in lowercase |
| `owner` | `--owner-id`. Identifies the operator instance |
| `hash` | SHA-256 of the desired state as JSON, shortened to `--hash-length` hex characters |

Characters outside `A-Z a-z 0-9 - _ . /` are percent-encoded in the values.
A monitor is **owned** when both `resource` and `owner` match.
The hash is not part of the ownership check; it detects a change of the desired state that the field comparison cannot see.

Operator instances that share a Mackerel organization must use different owner IDs.
Otherwise, CRs with the same namespace and name in two clusters would claim the same monitor.

**The human part of the memo**

`spec.memo` is written only when the monitor is created.
After that, the operator keeps whatever text the live memo contains and replaces only the marker, so that notes added in Mackerel survive.
Consequently, editing `spec.memo` later changes the hash and causes one update, but the text in Mackerel stays the same.

Mackerel limits a memo to 2048 characters.
`spec.memo` is limited to 1900 to leave room for the marker; the combined length is not validated.

### 3.2 Flow

1. Fetch the CR. If it is being deleted, follow §3.6.
2. Resolve the header values that come from Secrets (§2.4).
3. Build the desired state and its hash.
4. Add the finalizer `<kind>.mackerel.starry.blue/finalizer`, with the Kind in lowercase.
5. Find the actual monitor (§3.3).
6. Decide on an action (§3.4) and apply it.
7. Update the status (§6) and requeue after one minute.

The requeue in step 7 is what repairs drift, because Mackerel does not notify the operator of changes.
The status is written as a merge patch and only when it differs, so a CR in a steady state is not rewritten every minute.

Finalizers are patched with an optimistic lock, because a merge patch replaces the whole list and could drop a finalizer added by another controller.
On a conflict, the CR is read again past the cache and the patch is retried.

### 3.3 Finding the monitor

1. If `status.monitorID` is set, get that monitor. Any error other than "not found" stops the reconciliation.
2. Otherwise, or if it is gone, list the monitors of the type of the CR. The first monitor that is owned (§3.1) wins.
3. If none is owned, use the monitor whose name equals the desired name.

If a second monitor with the desired name is found before an owned one, the lookup fails as ambiguous instead of guessing.

### 3.4 Actions

| Actual monitor | Settings match the CR | Action | Result |
|---|---|---|---|
| Does not exist | | `Create` | Created with `spec.memo` and the marker |
| Owned | Yes, and the hash matches | `Noop` | No write |
| Owned | No, or the hash differs | `Update` | Managed fields and the marker are written |
| No marker | Yes | `RestoreMarker` | The monitor is adopted by adding the marker |
| No marker | No | `OwnershipLost` | Left untouched |
| Marker of another owner or resource | Any | `OwnershipLost` | Left untouched |

`RestoreMarker` covers two cases: a marker removed by hand, and a monitor that was created in the web UI and has the same name as the CR.
To adopt such a monitor, the CR must spell out every setting that differs from the defaults.
Requiring a match means that adoption never changes what is being monitored.

### 3.5 Managed fields and drift

Every spec field in §2 is compared with the live monitor and written on update, except `memo` (§3.1), an omitted `headers` (§2.3), and an omitted `trainingPeriodFrom` (§2.5).
An update first gets the live monitor and overwrites the managed fields on that copy, so a field that `mackerel-client-go` knows but the CRD does not manage would be preserved.
There is currently no such setting: the CRDs cover every monitor setting of `mackerel-client-go` v0.49.0.

The desired and actual representations of the same state must compare as equal.
Otherwise, the operator would issue an update on every resync.

| Field | Normalization |
|---|---|
| `maxCheckAttempts` | An unset value becomes `1` before hashing, because Mackerel always reports it |
| `headers` | Sorted by name before hashing, and compared as a set, because Mackerel returns headers in the order they were sent |
| `dualstack` | An unset value is treated as `ipv4` on both sides of the comparison and written explicitly as `ipv4` |
| `evaluateBackwardMinutes` | A value that Mackerel does not report is read as the default of the type |
| `scopes`, `excludeScopes` | Compared as sets, and `service: role` equals `service:role` |
| `trainingPeriodFrom` | Ignored while the CR omits it |

`dualstack` has neither a CRD default nor a normalized value in the hash.
Either one would change the hash of every existing CR and cause an update for each of them on upgrade.
It is written explicitly because Mackerel keeps the stored value when the key is absent (§9.1); omitting it would leave the drift in place and repeat the same update forever.

When a field is added to the CRD, its zero value should stay out of the hashed JSON (`omitempty`) for the same reason.

### 3.6 Deletion

A finalizer keeps the CR until the operator has handled the monitor.
`--policy` decides what happens.

| Policy | Behavior |
|---|---|
| `upsert-only` (default) | The monitor is kept, including its marker |
| `sync` | The monitor is deleted if it is owned (§3.1). Any other monitor is kept |

- Header values are not resolved on this path. A Secret that was deleted before the CR must not prevent the deletion of the monitor.
- The monitor is looked up under both policies, so a Mackerel API error keeps the CR in the terminating state until a retry succeeds.
- A monitor that no longer exists counts as deleted.

### 3.7 Errors

| Failure | Ready reason | Retry |
|---|---|---|
| Referenced Secret or key does not exist | `SecretNotFound` | After one minute, or earlier through the Secret watch |
| Referenced Secret cannot be read, for example because of missing RBAC | `SecretError` | Exponential backoff |
| The desired state cannot be built | `InvalidSpec` | On the next change of the CR |
| Rate limited while writing | `ProviderError` | After one minute |
| Any other Mackerel API error, including an ambiguous lookup (§3.3) | `ProviderError` | Exponential backoff |
| Ownership lost (§3.4) | `OwnershipLost` | After one minute |

In each of these cases, the reconciliation stops without a further write to Mackerel.

## 4. Agent injector

### 4.1 Approach

The injector is a `MutatingAdmissionPolicy` and its binding (`admissionregistration.k8s.io/v1`, Kubernetes 1.36 or later).
The operator binary is not involved.
Compared with a webhook, this needs no server and no TLS certificates, and Pods are created and injected even while the operator is down.
It replaces the unmaintained [mackerel-container-agent-sidecar-injector](https://github.com/mackerelio-labs/mackerel-container-agent-sidecar-injector).

It is disabled by default (`agentInjector.enabled`).
When it is enabled, rendering fails unless the cluster serves the policy API or its version is 1.36 or later.
The version check exists for offline rendering (`helm template` and GitOps tools), where the served APIs are unknown.

`failurePolicy` is `Ignore`: a failing policy must not block Pod creation.

### 4.2 Pod interface

| Key (prefix `agent.mackerel.starry.blue/`) | Kind | Required | Meaning |
|---|---|---|---|
| `inject` | Label | Yes | `"true"` opts the Pod in. Used by the `objectSelector` of the binding, so other Pods are never evaluated |
| `apikey-secret-name` | Annotation | Yes | Secret in the namespace of the Pod that holds the agent API key |
| `apikey-secret-key` | Annotation | No | Key in that Secret. Defaults to `MACKEREL_APIKEY` |
| `roles` | Annotation | No | Passed as `MACKEREL_ROLES` |
| `config-configmap-name` | Annotation | No | ConfigMap whose `mackerel-agent.conf` is used as the agent configuration |

`agentInjector.namespaceSelector` restricts injection to matching namespaces in addition to the label.

Only Pod creation is matched, because the containers of an existing Pod cannot change.
A Pod is skipped when it lacks `apikey-secret-name`, already has an init container named `mackerel-container-agent`, or already has a volume with one of the names in §4.3.
Adding a duplicate volume name would make the Pod invalid.

### 4.3 Injected resources

**Container**: an init container `mackerel-container-agent` with `restartPolicy: Always` (a native sidecar), so that Jobs can still complete.
It is appended after the existing init containers.

**Environment**

| Variable | Value |
|---|---|
| `MACKEREL_CONTAINER_PLATFORM` | `kubernetes` |
| `MACKEREL_KUBERNETES_KUBELET_HOST`, `MACKEREL_KUBERNETES_NAMESPACE`, `MACKEREL_KUBERNETES_POD_NAME` | From the downward API |
| `MACKEREL_KUBERNETES_KUBELET_READ_ONLY_PORT` | `0`. The read-only port 10255 is disabled on most clusters, so the agent uses HTTPS on 10250 |
| `MACKEREL_KUBERNETES_KUBELET_INSECURE_TLS` | `true`. Set only when `agentInjector.kubeletInsecureTLS` is enabled, because the agent checks whether the variable exists, not its value |
| `MACKEREL_APIKEY` | `secretKeyRef` with `optional: true` |
| `MACKEREL_ROLES`, `MACKEREL_AGENT_CONFIG` | Only with the corresponding annotation |
| `TMPDIR` | `/var/tmp` |

The API key reference is optional so that a wrong Secret name breaks only the agent.
Without it, a native sidecar whose environment cannot be resolved keeps the whole Pod in `CreateContainerConfigError`.

**Volumes**

| Name | Contents | Reason |
|---|---|---|
| `mackerel-agent-sa-token` | Projected ServiceAccount token, cluster CA, and namespace | The ServiceAccount admission plugin runs before admission policies, so the sidecar gets no token mount from it. This also works with `automountServiceAccountToken: false` |
| `mackerel-agent-tmp` | `emptyDir` at `/var/tmp` | The agent writes to `/var/tmp/mackerel-container-agent`, so this allows a read-only root filesystem |
| `mackerel-agent-config` | The ConfigMap, at `/etc/mackerel-agent` | Only with `config-configmap-name` |

The token uses `expirationSeconds: 3607`, the value used for `kube-api-access-*` volumes.
The agent reads the token only once at startup and relies on the API server extending tokens with exactly this lifetime, so it must not be changed to 3600.

**Security context**: `agentInjector.securityContext`.
The default (UID 65532, no privilege escalation, read-only root filesystem, all capabilities dropped, `RuntimeDefault` seccomp) satisfies the `restricted` Pod Security Standard.

### 4.4 Permissions

The agent reads metrics from the kubelet with the ServiceAccount of the Pod.
The chart ships the ClusterRole `<fullname>-agent`, which grants `get` on `nodes/pods`, `nodes/stats`, and `nodes/spec`.
`nodes/proxy` is not granted, because it allows access to any kubelet endpoint; `nodes/pods` is sufficient through `KubeletFineGrainedAuthz` (GA in 1.36).

Users bind the ClusterRole to their workload ServiceAccounts.
They also create the API key Secret in each namespace, because `secretKeyRef` cannot cross namespaces and replicating Secrets would require cluster-wide write access to them.

### 4.5 CEL constraints

These constraints explain the shape of the policy template.

- Mutations use `JSONPatch`. `ApplyConfiguration` rejects atomic fields such as `fieldRef`, `secretKeyRef`, and `projected.sources`.
- `Object.*` types are available only in mutation expressions, not in `variables`, and `cel.bind` is not available.
- The security context is a separate patch whose value is an untyped CEL map, so that every field from the values can be passed through. Each element is wrapped in `dyn()`, because CEL rejects map and list literals with mixed element types.

## 5. Operator configuration

| Flag or variable | Chart value | Default | Meaning |
|---|---|---|---|
| `MACKEREL_APIKEY` | `mackerel.apiKeySecret.name`, `.key` | `mackerel-api-key`, `apiKey` (chart) | Mackerel API key. The operator does not start without it |
| `--policy` | `policy` | `upsert-only` | Deletion policy (§3.6) |
| `--owner-id` | `ownerID` | `default` | Owner in the marker (§3.1) |
| `--hash-length` | `hashLength` | `7` | Length of the hash in the marker, 1–64 |
| `--disable-secret-watch` | `secretWatch.disabled` | `false` | Disables the Secret watch (§2.4) |
| `--leader-elect` | `leaderElection.enabled` | `false` (chart: `true`) | Leader election |
| `--health-probe-bind-address` | Fixed to `:8081` | `:8081` | `/healthz` and `/readyz` |
| `--metrics-bind-address` | Not exposed | `0` (disabled) | Metrics endpoint |

The remaining flags are the standard Kubebuilder ones for TLS, HTTP/2, and logging.

Changing the owner ID of a running installation makes every existing monitor belong to "another owner", and the CRs report `OwnershipLost`.
Changing the hash length causes one update per monitor.

**Permissions**

The operator watches the monitor resources in all namespaces, so it uses a ClusterRole.
Unless the Secret watch is disabled, the role also grants `get`, `list`, and `watch` on Secrets.
With `secretWatch.disabled=true`, the chart grants no Secret permissions; users add a Role with `get` for each referenced Secret.

## 6. status, conditions, metrics

| Field | Meaning |
|---|---|
| `monitorID` | ID of the monitor in Mackerel |
| `mackerelMonitorName`, `url` | Name and URL reported by Mackerel |
| `lastAppliedHash` | Hash of the desired state at the last successful sync |
| `lastSyncedAt` | Time of the last write to Mackerel. A resync without a write does not change it |
| `observedGeneration` | Generation of the CR that the status refers to |
| `conditions` | The `Ready` condition |

| `Ready` | Reason | Meaning |
|---|---|---|
| `True` | `Synced` | The monitor matches the CR |
| `False` | `InvalidSpec` | The desired state cannot be built from the spec |
| `False` | `OwnershipLost` | The monitor is not owned and cannot be adopted (§3.4) |
| `False` | `SecretNotFound` | A referenced Secret or key does not exist |
| `False` | `SecretError` | A referenced Secret cannot be read |
| `False` | `ProviderError` | A Mackerel API request failed, or the lookup was ambiguous |

`kubectl get externalmonitors` shows the URL, the monitor ID, and the `Ready` status. The other Kinds have no URL, neither here nor in the status.
The operator records no Kubernetes Events and exposes only the standard controller-runtime metrics.

## 7. Implementation structure

| Package | Responsibility |
|---|---|
| `api/v1alpha1` | CRD types |
| `internal/source` | Converts a CR into the desired state |
| `internal/monitor` | Desired and actual models, and the hash. Independent of the CRD version and of the Mackerel client |
| `internal/ownership` | Builds, parses, and replaces the marker |
| `internal/planner` | Pure functions that choose an action from the desired and actual states |
| `internal/provider` | Mackerel API client wrapper and conversion |
| `internal/status` | Status and condition helpers |
| `internal/controller` | Reconcile logic shared by every monitor type (`monitorReconciler`), an adapter per type, Secret resolution, and watches |

A new field passes through every layer: the CRD type, both models, the source conversion, the planner comparison, and both directions of the provider conversion.

The flow in §3 does not depend on the monitor type.
A `monitorAdapter` supplies what does: the desired state, the comparison, the provider calls, and the status fields that only one Kind has.
`ExternalMonitor` has an adapter of its own.
The other Kinds share `settingsAdapter`: the source and the provider convert the CR and the live monitor into the same settings type, so that two monitors in sync are equal.
Such a Kind consists of the CRD type, the settings type, one conversion in `internal/source`, one in `internal/provider`, and a constructor in `internal/controller`.

## 8. Compatibility, testing, release

**Kubernetes versions**

- Controller: 1.25 or later. The CRD relies on CEL validation; Kubernetes 1.24 silently drops the rules and accepts invalid specs.
- Agent injector: 1.36 or later (§4.1).

**Testing**

- **Unit tests** cover the hash, marker, source, planner, provider conversion, and status. The reconciler is tested against a fake provider.
- **The Kinds of §2.5** run through creation, resync, drift repair, and deletion against an in-memory Mackerel API that reproduces the normalization in §9.1.
- **envtest** covers the CRD validation, the startup with and without the Secret watch, and the injector. The injector tests render the chart with `helm`, apply the policy to a real kube-apiserver, and check the specs of the created Pods, including in a `restricted` namespace.
- **e2e** deploys the Kustomize manifests to kind and checks that the manager starts and serves metrics.
- No automated test uses the real Mackerel API. Changes that depend on its behavior are verified by hand, and the results are recorded in §9.

**Manifests**

`make manifests` generates the CRDs into `config/crd/bases/` and copies them to `charts/mackerel-operator/crds/`.
The RBAC rules in the chart are not generated and must be updated by hand.
Helm installs CRDs from `crds/` only on the first install and never upgrades them, so users apply the new CRDs themselves on upgrade.
A controller whose CRD is not installed is disabled at startup, with a log message, so that the other Kinds keep working. The exception is `ExternalMonitor`, which is always required.

**Release**

The chart version, `appVersion`, and image tag are the same number.
A release is made by changing `version` and `appVersion` in `Chart.yaml` on `main`.
The `release-chart.yml` workflow then does the following on every push to `main`:

1. Builds and pushes `ghcr.io/slashnephy/mackerel-operator:<version>` and `:latest`, unless that version already exists. Rebuilding an existing tag would change its digest on every push.
2. Packages the chart, creates the GitHub release, and updates the Helm repository index on GitHub Pages. An existing version is skipped.
3. Copies `README.md` to the top page of GitHub Pages. Links from the README to files in the repository must therefore be absolute URLs.

The Pages site is served from the root of the `gh-pages` branch.
Renovate does not update the operator's own image (`renovate.json`), because a digest update would trigger a new build and loop.

## 9. Research notes

### 9.1 Mackerel API

Verified against the live API while the fields were being implemented (August and December 2026).

- **Updates are a full replacement for some fields only.** `isMute`, `followRedirect`, `skipCertificateVerification`, and `requestBody` are reset to their defaults when their key is absent from `PUT /api/v0/monitors/{id}`. `dualstack` keeps its stored value. The behavior of an absent key must be checked for each new field.
- **`Cache-Control: no-cache` is added on creation** when `headers` is absent or `null`. On update, an absent or `null` `headers` preserves the live headers. Only `[]` clears them.
- **Header values are returned unmasked** by both the list and the single-monitor endpoints, so they can be compared.
- **Header order and name casing are preserved** as sent.
- **`null` is the same as an absent key** for `warning` and `critical`.
- **`evaluateBackwardMinutes` is absent from the response when it was never set**, and is reported when it is set to the default. A query monitor without it uses 0, and an expression monitor 2.
- **`scopes` and `excludeScopes` do not keep their order**, and a role is returned as `service: role`. An unknown service or role is answered with 400, and a duplicate with 500.
- **`alertStatusOnGone` keeps its stored value when it is absent from an update**, unlike the other fields, so the operator always writes it.
- **`trainingPeriodFrom` is cleared when it is absent from an update**, so the operator sends the live value back while the CR omits it. A time in the future is answered with 400.
- **The `query` of a query monitor and the `metric` of a service or host metric monitor cannot be changed.** An update that changes one is answered with 400 and `cannot change target.`
- **Unknown keys are accepted** and are missing from the response, so a successful write does not show that a field is supported.
- **`maxCheckAttempts` is always reported**, as `1` when it was never set.
- **An unset `dualstack` is absent from the response** rather than reported as `ipv4`. When it is set, both the list and the single-monitor endpoints report it.

The client library does not necessarily cover the API: `dualstack` was missing from `mackerel-client-go` and from the public documentation when it was introduced on 2026-04-22.
To find such fields, inspect the keys that `GET /api/v0/monitors/{id}` returns for a monitor that uses them.

### 9.2 Agent injector

Verified on kind with Kubernetes 1.37.0 (October 2026).

- With a real API key, the agent registered a host and posted `container.cpu.*`, `container.memory.*`, and `interface.eth0.*` metrics. Deleting the Pod retired the host.
- A Pod with `automountServiceAccountToken: false` still received the token, CA, and namespace through the injected volume.
- With a missing Secret, the Pod reached `2/2 Running` and only the agent kept retrying. Before `optional: true` was added, the Pod stayed in `CreateContainerConfigError`.
