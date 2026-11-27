package v1alpha1

import (
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

// RuntimeRequirementMatch describes how a Kubernetes resource is selected.
// Exactly one of Name or Labels must be specified.
// +kubebuilder:validation:XValidation:rule="(has(self.name) && !has(self.labels)) || (!has(self.name) && has(self.labels))",message="exactly one of name or labels must be specified"
type RuntimeRequirementMatch struct {
	// Name selects exactly one resource by name.
	// +optional
	Name string `json:"name,omitempty"`

	// Labels selects all resources matching these labels.
	// An empty map selects all resources of the requested kind in the namespace.
	// +optional
	Labels map[string]string `json:"labels,omitempty"`
}

// RuntimeRequirement describes one class of Kubernetes resources to observe
// in a target runtime cluster.
type RuntimeRequirement struct {
	// RequirementName is the stable key under which resolved resources are
	// published in RuntimeObservation.status.resources.
	// +kubebuilder:validation:MinLength=1
	RequirementName string `json:"requirementName"`

	// APIVersion is the Kubernetes API version of the resource.
	// +kubebuilder:validation:MinLength=1
	APIVersion string `json:"apiVersion"`

	// Kind is the Kubernetes kind of the resource.
	// +kubebuilder:validation:MinLength=1
	Kind string `json:"kind"`

	// Namespace is the namespace in the target cluster.
	// It may contain supported parameter substitutions.
	// +optional
	Namespace string `json:"namespace,omitempty"`

	Match RuntimeRequirementMatch `json:"match"`
}

// RuntimeRequirementsSpec defines a reusable recipe describing which
// Kubernetes resources must be observed in a target runtime cluster.
type RuntimeRequirementsSpec struct {
	// +listType=map
	// +listMapKey=requirementName
	Requirements []RuntimeRequirement `json:"requirements"`
}

// RuntimeRequirements defines a reusable set of runtime resource selectors.
//
// +kubebuilder:object:root=true
// +kubebuilder:resource:scope=Cluster,shortName=rrq
type RuntimeRequirements struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitzero"`

	Spec RuntimeRequirementsSpec `json:"spec"`
}

// +kubebuilder:object:root=true

// RuntimeRequirementsList contains a list of RuntimeRequirements.
type RuntimeRequirementsList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitzero"`
	Items           []RuntimeRequirements `json:"items"`
}

func init() {
	SchemeBuilder.Register(&RuntimeRequirements{}, &RuntimeRequirementsList{})
}
