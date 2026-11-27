package v1alpha1

import (
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

// InfrastructureRequirementsReference identifies the reusable infrastructure
// requirements recipe used by an InfrastructureObservation.
type InfrastructureRequirementsReference struct {
	Name string `json:"name"`
}

// InfrastructureResource is a provider-neutral representation of one observed
// infrastructure resource.
//
// Provider-specific details that are useful for diagnostics but do not belong
// in the generic model are published through Attributes.
type InfrastructureResource struct {
	// Provider identifies the cloud provider that reported the resource,
	// for example aws, azure or gcp.
	// +kubebuilder:validation:MinLength=1
	Provider string `json:"provider"`

	// ResourceType identifies the generic infrastructure resource class.
	// +kubebuilder:validation:MinLength=1
	ResourceType string `json:"resourceType"`

	// Role describes the functional role of the resource in the environment.
	// +kubebuilder:validation:MinLength=1
	Role string `json:"role"`

	// ID is the provider-assigned resource identifier.
	// +kubebuilder:validation:MinLength=1
	ID string `json:"id"`

	// Ownership describes the confidence with which the resource is associated
	// with the observed environment.
	// +optional
	Ownership string `json:"ownership,omitempty"`

	// Attributes contains provider-specific diagnostic information that does
	// not belong in the cloud-agnostic resource model.
	// +optional
	Attributes map[string]string `json:"attributes,omitempty"`
}

// InfrastructureResourceList contains infrastructure resources resolved for
// one infrastructure requirement.
type InfrastructureResourceList struct {
	Items []InfrastructureResource `json:"items,omitempty"`
}

// InfrastructureObservationSpec describes one execution of an
// InfrastructureRequirements recipe against an environment.
type InfrastructureObservationSpec struct {
	EnvironmentRef EnvironmentReference `json:"environmentRef"`

	RequirementsRef InfrastructureRequirementsReference `json:"requirementsRef"`

	// Parameters are available to provider-specific resolvers when a reusable
	// infrastructure requirements recipe needs environment-specific values.
	// +optional
	Parameters map[string]string `json:"parameters,omitempty"`
}

// InfrastructureObservationStatus contains infrastructure resources observed
// for an environment.
type InfrastructureObservationStatus struct {
	// Resources are keyed by InfrastructureRequirement.requirementName.
	// +optional
	Resources map[string]InfrastructureResourceList `json:"resources,omitempty"`

	// +listType=map
	// +listMapKey=type
	// +optional
	Conditions []metav1.Condition `json:"conditions,omitempty"`
}

// InfrastructureObservation requests observation of infrastructure resources
// associated with an environment.
//
// +kubebuilder:object:root=true
// +kubebuilder:subresource:status
// +kubebuilder:resource:scope=Cluster,shortName=iobs
type InfrastructureObservation struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitzero"`

	Spec InfrastructureObservationSpec `json:"spec"`

	// +optional
	Status InfrastructureObservationStatus `json:"status,omitzero"`
}

// +kubebuilder:object:root=true

// InfrastructureObservationList contains a list of InfrastructureObservation.
type InfrastructureObservationList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitzero"`
	Items           []InfrastructureObservation `json:"items"`
}

func init() {
	SchemeBuilder.Register(
		&InfrastructureObservation{},
		&InfrastructureObservationList{},
	)
}
