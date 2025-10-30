# openproject-mcp-operator

Kubebuilder-generated Kubernetes operator that manages
**OpenProjectMCP** custom resources. One CR maps to one MCP server
Deployment + Service + ServiceAccount, all owned by the CR so deletion
cascades cleanly.

Companion to [openproject-mcp](https://github.com/csye7125-CloudJourney/openproject-mcp).

## Status

Alpha (`v1alpha1`). Spec and Status field shapes may change before `v1`.

## Custom resource

```yaml
apiVersion: apps.csye7125.cloud/v1alpha1
kind: OpenProjectMCP
metadata:
  name: my-mcp
  namespace: default
spec:
  replicas: 2
  image: gsst3ja/openproject-mcp:0.1.0
  openProjectURL: https://openproject.example.com
  openProjectAPIKeySecretRef:
    name: openproject-api-key   # must contain key "api-key"
  kafkaBootstrap: kafka.kafka.svc.cluster.local:9092  # optional
```

Printer columns (`kubectl get opmcp`):

| Column     | Source                          |
|------------|---------------------------------|
| Phase      | `.status.phase`                 |
| Replicas   | `.spec.replicas`                |
| Available  | `.status.availableReplicas`     |
| Image      | `.spec.image` (wide only)       |
| Age        | `.metadata.creationTimestamp`   |

Short name: `opmcp`.

## Spec reference

| Field                          | Type                          | Required | Default | Description                                                          |
|--------------------------------|-------------------------------|----------|---------|----------------------------------------------------------------------|
| `replicas`                     | integer                       | no       | 1       | Number of MCP server pods.                                           |
| `image`                        | string                        | yes      | -       | Container image reference for the MCP server.                        |
| `openProjectURL`               | string                        | yes      | -       | Base URL of the OpenProject instance.                                |
| `openProjectAPIKeySecretRef`   | LocalObjectReference          | yes      | -       | Secret in same namespace with a key `api-key`.                       |
| `kafkaBootstrap`               | string                        | no       | `""`    | Kafka bootstrap servers; empty disables the producer.                |

## Status reference

| Field                | Type                 | Description                                              |
|----------------------|----------------------|----------------------------------------------------------|
| `phase`              | string               | `Pending` \| `Ready` \| `Failed`.                        |
| `availableReplicas`  | integer              | Replicas reported ready by the underlying Deployment.    |
| `observedGeneration` | integer              | Generation last seen by the controller.                  |
| `conditions`         | []metav1.Condition   | `Available` and `Progressing` types.                     |

## Install

### Helm

```bash
helm install opmcp-operator helm/openproject-mcp-operator/ \
  --namespace openproject-mcp-system --create-namespace
```

Chart values of note:

| Key                     | Default                              |
|-------------------------|--------------------------------------|
| `image.repository`      | `csye7125-CloudJourney/openproject-mcp-operator`   |
| `image.tag`             | `""` (falls back to chart appVersion)|
| `installCRDs`           | `true`                               |
| `manager.leaderElect`   | `true`                               |
| `resources.limits.cpu`  | `500m`                               |

### Manual

```bash
make install      # apply CRD
make deploy IMG=csye7125-CloudJourney/openproject-mcp-operator:0.1.0
kubectl apply -f config/samples/apps_v1alpha1_openprojectmcp.yaml
```

## Development

Prereqs: Go 1.22+, kubebuilder 4.x, docker buildx, kubectl.

```bash
make generate     # deepcopy + zz_generated
make manifests    # CRD + RBAC YAML
make test         # go test ./...
make run          # run against current kubeconfig context
```

### Tests

Unit tests live in `internal/controller/openprojectmcp_controller_test.go`
and run against `sigs.k8s.io/controller-runtime/pkg/client/fake`. No
envtest binaries required. Coverage:

- new CR creates Deployment + Service + ServiceAccount with owner refs
- spec mutation propagates to the Deployment
- deleted CR is a no-op (NotFound treated as already-cleaned)
- missing API-key Secret marks the CR `Failed`
- Deployment ready -> CR phase flips to `Ready`
- repeated reconciles are idempotent (no duplicate children)

Run them with `go test ./internal/controller/...`.

## Layout

```
api/v1alpha1/                 # CRD types (OpenProjectMCPSpec / Status)
cmd/main.go                   # operator entrypoint (kubebuilder-generated)
config/                       # kustomize bases - CRD, RBAC, manager, samples
internal/controller/          # reconcile loop + resource builders + tests
helm/openproject-mcp-operator # helm chart for installing the operator
Dockerfile                    # distroless multi-arch buildx
Jenkinsfile                   # CI pipeline (test, buildx, trivy, helm package)
VERSION                       # semver source, bumped manually
```

## Related repos

- [openproject-mcp](https://github.com/csye7125-CloudJourney/openproject-mcp) - the MCP server image this operator deploys
- [openproject-mcp-manifests](https://github.com/csye7125-CloudJourney/openproject-mcp-manifests) - GitOps target watched by ArgoCD
