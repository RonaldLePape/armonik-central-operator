/*
Copyright 2026.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

package v1alpha1

import (
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

// ArmoniKGitopsSynchronizerSpec defines the desired state of
// ArmoniKGitopsSynchronizer.
type ArmoniKGitopsSynchronizerSpec struct {
	// Application is the Argo CD Application to synchronize.
	// +kubebuilder:validation:MinLength=1
	Application string `json:"application"`

	// RequestedRevision is the Git revision that must be synchronized.
	// It will normally contain the merge commit SHA produced by the
	// GitOps workflow.
	// +kubebuilder:validation:MinLength=1
	RequestedRevision string `json:"requestedRevision"`

	// RequestID identifies the platform request that triggered the
	// synchronization.
	// +optional
	RequestID string `json:"requestId,omitempty"`
}

// ArmoniKGitopsSynchronizerStatus defines the observed state of
// ArmoniKGitopsSynchronizer.
type ArmoniKGitopsSynchronizerStatus struct {
	// ObservedRevision is the last Git revision successfully synchronized.
	// +optional
	ObservedRevision string `json:"observedRevision,omitempty"`

	// LastAttemptedRevision is the Git revision used by the latest
	// synchronization attempt.
	// +optional
	LastAttemptedRevision string `json:"lastAttemptedRevision,omitempty"`

	// Phase summarizes the current synchronization lifecycle.
	// +kubebuilder:validation:Enum=Idle;Synchronizing;Synced;Failed
	// +optional
	Phase string `json:"phase,omitempty"`

	// Message contains a human-readable summary of the latest
	// synchronization result.
	// +optional
	Message string `json:"message,omitempty"`

	// LastSyncTime is the time of the latest successful synchronization.
	// +optional
	LastSyncTime *metav1.Time `json:"lastSyncTime,omitempty"`
}

// +kubebuilder:object:root=true
// +kubebuilder:subresource:status
// +kubebuilder:resource:scope=Cluster,shortName=ags
// +kubebuilder:printcolumn:name="Application",type=string,JSONPath=`.spec.application`
// +kubebuilder:printcolumn:name="Requested",type=string,JSONPath=`.spec.requestedRevision`
// +kubebuilder:printcolumn:name="Observed",type=string,JSONPath=`.status.observedRevision`
// +kubebuilder:printcolumn:name="Phase",type=string,JSONPath=`.status.phase`
// +kubebuilder:printcolumn:name="Age",type=date,JSONPath=`.metadata.creationTimestamp`

// ArmoniKGitopsSynchronizer represents the GitOps synchronization intent
// for an Argo CD Application.
type ArmoniKGitopsSynchronizer struct {
	metav1.TypeMeta `json:",inline"`

	metav1.ObjectMeta `json:"metadata,omitzero"`

	Spec ArmoniKGitopsSynchronizerSpec `json:"spec"`

	// +optional
	Status ArmoniKGitopsSynchronizerStatus `json:"status,omitzero"`
}

// +kubebuilder:object:root=true

// ArmoniKGitopsSynchronizerList contains a list of
// ArmoniKGitopsSynchronizer.
type ArmoniKGitopsSynchronizerList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitzero"`
	Items           []ArmoniKGitopsSynchronizer `json:"items"`
}

func init() {
	SchemeBuilder.Register(
		&ArmoniKGitopsSynchronizer{},
		&ArmoniKGitopsSynchronizerList{},
	)
}
