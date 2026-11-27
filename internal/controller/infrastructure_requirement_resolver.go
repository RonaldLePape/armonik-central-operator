package controller

import (
	"context"

	platformv1alpha1 "github.com/RonaldLePape/idp-controller/api/v1alpha1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
)

// InfrastructureRequirementResolver resolves cloud-agnostic infrastructure
// requirements for one ArmoniKEnvironment.
//
// Provider-specific implementations are responsible for translating the
// generic requirements to the underlying infrastructure API.
type InfrastructureRequirementResolver interface {
	Resolve(
		ctx context.Context,
		environment *unstructured.Unstructured,
		requirements []platformv1alpha1.InfrastructureRequirement,
		parameters map[string]string,
	) (map[string]platformv1alpha1.InfrastructureResourceList, error)
}
