package v1alpha1

import (
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

// InfrastructureRequirement describes one class of infrastructure resources
// to observe for an environment.
//
// ResourceType and Role express platform intent rather than provider-specific
// implementation details. A provider-specific resolver is responsible for
// translating them to the underlying cloud API.
type InfrastructureRequirement struct {
	// RequirementName is the stable key under which resolved resources are
	// published in InfrastructureObservation.status.resources.
	// +kubebuilder:validation:MinLength=1
	RequirementName string `json:"requirementName"`

	// ResourceType identifies the generic infrastructure resource class to
	// observe, for example SecurityGroup, NetworkInterface or LoadBalancer.
	// +kubebuilder:validation:MinLength=1
	ResourceType string `json:"resourceType"`

	// Role describes the functional role of the resource in the environment,
	// for example ClusterSecurityGroup or ClusterWorkloadNetwork.
	// +kubebuilder:validation:MinLength=1
	Role string `json:"role"`
}

// InfrastructureRequirementsSpec defines a reusable recipe describing which
// infrastructure resources must be observed for an environment.
type InfrastructureRequirementsSpec struct {
	// +listType=map
	// +listMapKey=requirementName
	Requirements []InfrastructureRequirement `json:"requirements"`
}

// InfrastructureRequirements defines a reusable, cloud-agnostic set of
// infrastructure resource requirements.
//
// +kubebuilder:object:root=true
// +kubebuilder:resource:scope=Cluster,shortName=irq
type InfrastructureRequirements struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitzero"`

	Spec InfrastructureRequirementsSpec `json:"spec"`
}

// +kubebuilder:object:root=true

// InfrastructureRequirementsList contains a list of InfrastructureRequirements.
type InfrastructureRequirementsList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitzero"`
	Items           []InfrastructureRequirements `json:"items"`
}

func init() {
	SchemeBuilder.Register(
		&InfrastructureRequirements{},
		&InfrastructureRequirementsList{},
	)
}
