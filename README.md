# ArmoniK Central Operator

A Kubernetes-native operator written in Go and developed with **Kubebuilder 4.14.0** and **controller-runtime** to support ArmoniK Central, an Internal Developer Platform (IDP) for managing ArmoniK environments and deployments.

The operator implements platform-specific reconciliation, GitOps synchronization, multi-cluster coordination, declarative infrastructure and runtime observation, and platform lifecycle management.

> **Repository scope:** This repository contains a curated subset of the complete operator source code, published for technical review and architectural understanding. Six of the eleven reconciler implementations are included. The remaining implementation is private. This is not a standalone buildable or deployable distribution.

## Architecture

ArmoniK Central combines complementary Kubernetes-native technologies:

| Component | Responsibility |
| --- | --- |
| Backstage | Developer portal and self-service interface |
| Argo CD | GitOps reconciliation of desired configuration |
| Crossplane | Infrastructure provisioning and managed-resource lifecycle |
| ArmoniK Central Operator | Platform-specific reconciliation, coordination and observation |
| Target Kubernetes clusters | Application execution and runtime resources |

```mermaid
flowchart TD
    B[Backstage developer portal] --> G[GitOps repository]
    G --> A[Argo CD]
    A --> K[Management cluster API]
    K --> C[Crossplane]
    K --> O[ArmoniK Central Operator]
    C --> I[Cloud infrastructure / EKS]
    O --> A
    O --> I
    O --> T[Target Kubernetes clusters]
    I --- T
    O --> S[Observation status]
    S --> K
```

This is a conceptual view of responsibilities, not an installation topology. The operator complements Crossplane and Argo CD rather than replacing their reconciliation engines.

## Operator capabilities and public repository scope

The complete operator contains eleven reconcilers. The table below describes their functional responsibilities and identifies which implementations are available in this repository. Descriptions of private components are intentionally high-level.

| Reconciler | Responsibility | Public implementation |
| --- | --- | --- |
| GitOps Synchronizer | Coordinates Argo CD synchronization against a requested Git revision and tracks progress, observed revisions and failures. | Included |
| Deployment Namespace | Ensures that the namespace associated with a deployment exists in the appropriate target Kubernetes cluster. | Included |
| Infrastructure Observation | Resolves infrastructure requirements using provider-specific discovery and publishes observed resources and conditions. | Included |
| Infrastructure Observation Provisioner | Creates and maintains InfrastructureObservation objects associated with platform environments. | Included |
| Runtime Observation | Observes Kubernetes resources in target clusters using reusable, parameterized selectors and publishes runtime state. | Included |
| Runtime Observation Provisioner | Creates and maintains RuntimeObservation objects associated with application deployments. | Included |
| Environment Connectivity | Coordinates connectivity between the management cluster and target Kubernetes environments. | Not included |
| Environment Helm Access | Manages the access configuration required for Helm-based deployments into target environments. | Not included |
| Management Plane | Reconciles management plane configuration and supports identity mechanisms used for infrastructure interactions. | Not included |
| Platform Service Bindings | Coordinates platform service provisioning, ownership, readiness, release management and promotion. | Not included |
| Environment Usage | Tracks environment lifecycle and infrastructure usage for ArmoniK-as-a-Service accounting and billing. | Not included |

“Not included” describes source availability, not missing functionality or test coverage.

## Declarative observation model

The operator separates **what must be observed** from **what has actually been observed**. Requirements are reusable recipes; Observation resources associate a recipe with a particular environment and expose results through Kubernetes status subresources.

```mermaid
flowchart LR
    E[ArmoniKEnvironment] --> IP[Infrastructure Observation Provisioner]
    IP --> IO[InfrastructureObservation]
    IR[InfrastructureRequirements] --> IO
    IO --> IC[Infrastructure Observation Reconciler]
    IC --> R[Provider resolver registry]
    R --> AWS[AWS resolver]
    R --> L[Local resolver]
    AWS --> API[AWS APIs]
    IC --> ST[Observed infrastructure and conditions]
```

Infrastructure requirements express provider-neutral resource types and functional roles. The AWS resolver translates those requirements into discovery operations for EKS security groups, workload network interfaces, Classic Load Balancers and ingress security groups. Provider-specific details are represented as attributes, alongside resource identifiers and ownership information. The resolver registry separates provider selection from discovery implementation.

```mermaid
flowchart LR
    D[ArmoniKDeployment] --> RP[Runtime Observation Provisioner]
    RP --> RO[RuntimeObservation]
    RR[RuntimeRequirements] --> RO
    RO --> RC[Runtime Observation Reconciler]
    RC --> S[Parameterized resource selectors]
    S --> K[Target Kubernetes API]
    RC --> ST[Observed resources and conditions]
```

Runtime requirements specify API version, kind, namespace and a name or label selector. Parameter substitution makes recipes reusable across deployments. Kubernetes resources can be represented dynamically using `runtime.RawExtension`, without defining a dedicated Go structure for every observed resource kind.

Observation is distinct from provisioning: discovering a cloud resource does not make it a Crossplane Managed Resource or transfer ownership of its lifecycle to the operator. Observed infrastructure identifiers can support operational diagnostics and decommissioning checks.

## GitOps synchronization

```mermaid
sequenceDiagram
    participant P as Platform request
    participant S as GitOps Synchronizer
    participant A as Argo CD Application
    P->>S: Requested Git revision
    S->>A: Read status / request synchronization
    A-->>S: Synchronization progress and result
    S-->>P: Phase and observed revision
```

The synchronization resource distinguishes requested, attempted and successfully observed revisions. The reconciler avoids unnecessary synchronization when a revision is already observed, tracks ongoing operations and preserves the previous observed revision when synchronization fails.

## Source code guide

The following guide covers all 38 technical files in the public snapshot. Original package and module references are retained to preserve the context of the complete project.

### GitOps synchronization

| File | Responsibility |
| --- | --- |
| [`argocd_kubernetes_client.go`](internal/controller/argocd_kubernetes_client.go) | Kubernetes API adapter for requesting Argo CD Application synchronization and retrieving its status using unstructured resources. |
| [`argocd_synchronizer.go`](internal/controller/argocd_synchronizer.go) | Defines the Argo CD client interface and application status model, separating reconciliation from the concrete client. |
| [`armonikgitopssynchronizer_controller.go`](internal/controller/armonikgitopssynchronizer_controller.go) | Reconciles synchronization intent, revision tracking and synchronization phases; registers the controller with the manager. |

### Deployment namespace management

| File | Responsibility |
| --- | --- |
| [`deployment_namespace_controller.go`](internal/controller/deployment_namespace_controller.go) | Ensures deployment namespaces in target environments using an injected environment client provider. |

### Infrastructure observation

| File | Responsibility |
| --- | --- |
| [`infrastructure_requirement_resolver.go`](internal/controller/infrastructure_requirement_resolver.go) | Defines the common interface for resolving provider-neutral infrastructure requirements. |
| [`infrastructure_requirement_resolver_provider.go`](internal/controller/infrastructure_requirement_resolver_provider.go) | Registers and selects infrastructure resolvers according to the environment provider. |
| [`aws_infrastructure_requirement_resolver.go`](internal/controller/aws_infrastructure_requirement_resolver.go) | Discovers EKS-related security groups, workload ENIs, Classic Load Balancers and ingress security groups through AWS SDK clients. Exposes client interfaces and factories for testability. |
| [`local_infrastructure_requirement_resolver.go`](internal/controller/local_infrastructure_requirement_resolver.go) | Supplies the local-environment implementation of the infrastructure resolver contract. |
| [`infrastructureobservation_controller.go`](internal/controller/infrastructureobservation_controller.go) | Reconciles infrastructure observations, publishes discovered resources, evaluates completeness and maintains Kubernetes conditions. |
| [`infrastructureobservation_provisioner_controller.go`](internal/controller/infrastructureobservation_provisioner_controller.go) | Creates and updates environment-associated InfrastructureObservation objects using the reusable infrastructure requirements recipe. |

### Runtime observation

| File | Responsibility |
| --- | --- |
| [`runtime_requirement_resolver.go`](internal/controller/runtime_requirement_resolver.go) | Renders parameterized requirements and resolves Kubernetes objects dynamically by name or label selectors. |
| [`runtimeobservation_controller.go`](internal/controller/runtimeobservation_controller.go) | Reconciles observations against target clusters, tracks completeness and publishes resources and conditions. |
| [`runtimeobservation_provisioner_controller.go`](internal/controller/runtimeobservation_provisioner_controller.go) | Creates and maintains deployment-associated RuntimeObservation objects and their requirements references. |

### Go API definitions

| File | Responsibility |
| --- | --- |
| [`groupversion_info.go`](api/v1alpha1/groupversion_info.go) | Defines the `platform.ronald.dev/v1alpha1` group/version and Kubernetes scheme registration helpers. |
| [`armonikgitopssynchronizer_types.go`](api/v1alpha1/armonikgitopssynchronizer_types.go) | Defines synchronization intent, requested and observed revisions, phases and status. |
| [`infrastructurerequirements_types.go`](api/v1alpha1/infrastructurerequirements_types.go) | Defines reusable provider-neutral infrastructure requirements by resource type and functional role. |
| [`infrastructureobservation_types.go`](api/v1alpha1/infrastructureobservation_types.go) | Defines environment-specific observation requests, resource identifiers, ownership, attributes and conditions. |
| [`runtimerequirements_types.go`](api/v1alpha1/runtimerequirements_types.go) | Defines reusable runtime selectors, including name/label matching and CEL validation. |
| [`runtimeobservation_types.go`](api/v1alpha1/runtimeobservation_types.go) | Defines runtime observation requests and dynamically represented Kubernetes results. |

### Custom Resource Definitions

The published API surface combines two complementary resource models:

- **Crossplane Composite Resources:** ArmoniKEnvironment and ArmoniKDeployment, originating from Crossplane Composite Resource Definitions (XRDs).
- **Kubebuilder Custom Resources:** five operator-specific CRDs generated using controller-gen v0.20.1.

This combination allows the operator to complement Crossplane's declarative infrastructure management with dedicated platform reconciliation and observation capabilities.

All seven published platform CRDs are cluster-scoped and use the `platform.ronald.dev` API group. Environment and deployment CRDs are provided as API contracts; their presence does not imply that every controller consuming them is included.

| File | Responsibility |
| --- | --- |
| [`ArmoniKEnvironment`](config/crd/bases/platform.ronald.dev_armonikenvironment.yaml) | Schema for platform environments, including target infrastructure configuration. |
| [`ArmoniKDeployment`](config/crd/bases/platform.ronald.dev_armonikdeployment.yaml) | Schema for application deployment intent and associated state. |
| [`ArmoniKGitopsSynchronizer`](config/crd/bases/platform.ronald.dev_armonikgitopssynchronizers.yaml) | Schema for revision-based GitOps synchronization (`ags`). |
| [`InfrastructureRequirements`](config/crd/bases/platform.ronald.dev_infrastructurerequirements.yaml) | Schema for reusable infrastructure discovery recipes (`irq`). |
| [`InfrastructureObservation`](config/crd/bases/platform.ronald.dev_infrastructureobservations.yaml) | Schema for infrastructure discovery requests and results (`iobs`). |
| [`RuntimeRequirements`](config/crd/bases/platform.ronald.dev_runtimerequirements.yaml) | Schema for parameterized Kubernetes resource selectors (`rrq`). |
| [`RuntimeObservation`](config/crd/bases/platform.ronald.dev_runtimeobservations.yaml) | Schema for runtime discovery requests and observed Kubernetes resources (`robs`). |

### YAML examples

| File | Responsibility |
| --- | --- |
| [`platform_v1alpha1_armonikgitopssynchronizer.yaml`](config/samples/platform_v1alpha1_armonikgitopssynchronizer.yaml) | Illustrates a request to synchronize an Argo CD Application to a specified Git revision. |
| [`platform_v1alpha1_infrastructurerequirements.yaml`](config/samples/platform_v1alpha1_infrastructurerequirements.yaml) | Illustrates a reusable requirement for discovery of a cluster security group. |
| [`platform_v1alpha1_infrastructureobservation.yaml`](config/samples/platform_v1alpha1_infrastructureobservation.yaml) | Illustrates an observation referencing an environment and a requirements recipe. |

These are illustrative manifests, not a complete deployment procedure.

### Test files

| File | Scenarios represented | Focus |
| --- | ---: | --- |
| [`armonikgitopssynchronizer_controller_test.go`](internal/controller/armonikgitopssynchronizer_controller_test.go) | 6 | Revision tracking, idempotence, synchronization progress and failure handling. |
| [`deployment_namespace_controller_test.go`](internal/controller/deployment_namespace_controller_test.go) | 2 | Namespace creation and correct target-cluster placement. |
| [`aws_infrastructure_requirement_resolver_test.go`](internal/controller/aws_infrastructure_requirement_resolver_test.go) | 4 | EKS security groups, workload ENIs, Classic ELBs and ingress security groups. |
| [`infrastructure_requirement_resolver_provider_test.go`](internal/controller/infrastructure_requirement_resolver_provider_test.go) | 2 | Provider selection and rejection of unconfigured providers. |
| [`infrastructureobservation_controller_test.go`](internal/controller/infrastructureobservation_controller_test.go) | 1 | Publication of resources returned by the infrastructure resolver. |
| [`infrastructureobservation_provisioner_controller_test.go`](internal/controller/infrastructureobservation_provisioner_controller_test.go) | 3 | Observation creation, updates and no-op reconciliation when already current. |
| [`runtime_requirement_resolver_test.go`](internal/controller/runtime_requirement_resolver_test.go) | 8 | Name and label selection, parameter handling, absent resources, unknown kinds and errors. |
| [`runtimeobservation_controller_test.go`](internal/controller/runtimeobservation_controller_test.go) | 3 | Target-cluster observation, client failures and requeue behavior. |
| [`runtimeobservation_provisioner_controller_test.go`](internal/controller/runtimeobservation_provisioner_controller_test.go) | 3 | Observation creation, updates and idempotence. |

## Engineering and testing quality

### Complete operator vs. public subset

The following measurements describe the source inventory captured on **November 27, 2026**, including the working-tree implementation at that date.

| Metric | Complete operator | Public subset |
| --- | ---: | ---: |
| Go files | 100 | 28 |
| Go source files (excluding tests) | 54 | 19 |
| Go source lines (excluding tests) | 10,567 | 2,876 |
| Go test files | 46 | 9 |
| Go test lines | 14,938 | 3,033 |
| **Total Go lines** | **25,505** | **5,909** |
| Go test functions | 117 | 11 |
| Ginkgo specifications | 122 | 21 |
| Kubernetes reconcilers | 11 | 6 |
| Platform CRDs | 9 | 7 |

Approximately 23% of the complete Go source and test lines are represented in this repository. The complete project also contains a third-party Crossplane Helm Release CRD, excluded from the platform CRD count.

Test code represents approximately 58.6% of the complete project's Go lines. The public snapshot contains 32 statically identified test functions and Ginkgo specifications across its nine test files.

**Measurement notes:** These are physical source-line counts, including comments, blank lines and generated Go code where present. Test functions and Ginkgo specifications are reported separately because Go entry points for Ginkgo suites can otherwise be double-counted. The figures are static inventory measurements, not executed test totals, pass rates or test coverage percentages.

### Engineering practices

- **Kubernetes reconciliation:** controllers work toward desired state and publish observed state rather than relying solely on imperative workflows.
- **Idempotence:** repeated reconciliation should avoid unnecessary changes; observation provisioners and GitOps synchronization include explicit tests for this behavior.
- **Dependency injection:** interfaces and client factories separate controller logic from AWS and Argo CD interactions.
- **Provider abstraction:** provider-specific infrastructure discovery is isolated behind a shared contract.
- **Multi-cluster separation:** deployment namespace and runtime operations target the appropriate environment instead of assuming the management cluster is the workload cluster.
- **Declarative APIs:** Kubebuilder markers, Kubernetes conditions, status subresources, CEL validation and custom printer columns describe and expose resource contracts.
- **Failure handling:** selected tests exercise unavailable resources, client failures, unsupported providers and synchronization errors.

- **Owner references:** observation resources are associated with their parent environments and deployments using Kubernetes-native ownership mechanisms.
- **Adaptive reconciliation:** observation controllers adjust their reconciliation intervals according to observation completeness.
- **API pagination and deterministic ordering:** AWS discovery handles paginated responses, while runtime discovery sorts observed resources.
- **Test isolation:** simulated AWS and Argo CD clients and Kubernetes fake clients allow controller behavior to be tested independently of external infrastructure.

### Snapshot validation and limitations

The extracted technical snapshot was checked with `gofmt`, YAML parsing and Gitleaks. All ten YAML files parsed successfully, no Go formatting or parsing issues were reported, and Gitleaks reported no detected secrets. These checks are not a complete security audit or a functional test run.

The original manager entry point, complete generated code, private components, build configuration and shared test harness are intentionally omitted. Some published files depend on those omitted components. Consequently, the tests shown here document real test scenarios from the complete project but are not provided as an independently runnable suite. No standalone build or test execution is claimed for this repository.

## Technology stack

Versions are taken from the complete project's Kubebuilder configuration and Go module declaration at the snapshot date.

| Technology | Version / role |
| --- | --- |
| [Go](https://go.dev/) | 1.25.7 |
| [Kubebuilder](https://book.kubebuilder.io/) | 4.14.0; Go layout v4 |
| [controller-runtime](https://github.com/kubernetes-sigs/controller-runtime) | 0.23.3 |
| Kubernetes Go libraries | 0.35.0 |
| AWS SDK for Go | v2 (core module 1.48.0) |
| [Ginkgo](https://onsi.github.io/ginkgo/) | 2.27.2 |
| [Gomega](https://onsi.github.io/gomega/) | 1.38.2 |
| Testify | 1.11.1 |
| Crossplane | Infrastructure lifecycle management |
| Argo CD | GitOps reconciliation |

## Related repository

- [armonik-central-gitops](https://github.com/RonaldLePape/armonik-central-gitops) — companion public GitOps snapshot, providing additional platform architecture and declarative infrastructure context.

## Source code availability and licensing

This repository is a selective source-code publication for technical review. The complete operator implementation is not distributed here. Existing copyright and Apache 2.0 notices in individual files are retained and apply to those files as indicated. Publication of this subset does not imply that the complete operator is open source.

## Author

**Ronald Le Pape** — [GitHub](https://github.com/RonaldLePape)

Project focus: Platform Engineering, Kubernetes-native automation, GitOps, infrastructure as code and Go-based operator development.

