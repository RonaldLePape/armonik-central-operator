package v1alpha1

import (
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
)

// RuntimeRequirementsReference identifies the reusable requirements recipe.
type RuntimeRequirementsReference struct {
	Name string `json:"name"`
}

// RuntimeResourceList contains the Kubernetes resources resolved for one
// runtime requirement.
type RuntimeResourceList struct {
	Items []runtime.RawExtension `json:"items,omitempty"`
}

// RuntimeObservationSpec describes one execution of a RuntimeRequirements
// recipe against an environment's Kubernetes cluster.
type RuntimeObservationSpec struct {
	EnvironmentRef EnvironmentReference `json:"environmentRef"`

	RequirementsRef RuntimeRequirementsReference `json:"requirementsRef"`

	// Parameters are substituted into supported fields of runtime requirements.
	// +optional
	Parameters map[string]string `json:"parameters,omitempty"`
}

// RuntimeObservationStatus contains resources observed in the target cluster.
type RuntimeObservationStatus struct {
	// Resources are keyed by RuntimeRequirement.requirementName.
	// +optional
	Resources map[string]RuntimeResourceList `json:"resources,omitempty"`

	// +listType=map
	// +listMapKey=type
	// +optional
	Conditions []metav1.Condition `json:"conditions,omitempty"`
}

// RuntimeObservation requests observation of Kubernetes resources in an
// environment's runtime cluster.
//
// +kubebuilder:object:root=true
// +kubebuilder:subresource:status
// +kubebuilder:resource:scope=Cluster,shortName=robs
type RuntimeObservation struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitzero"`

	Spec RuntimeObservationSpec `json:"spec"`

	// +optional
	Status RuntimeObservationStatus `json:"status,omitzero"`
}

// +kubebuilder:object:root=true

// RuntimeObservationList contains a list of RuntimeObservation.
type RuntimeObservationList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitzero"`
	Items           []RuntimeObservation `json:"items"`
}

func init() {
	SchemeBuilder.Register(&RuntimeObservation{}, &RuntimeObservationList{})
}
