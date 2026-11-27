package controller

import (
	"context"

	platformv1alpha1 "github.com/RonaldLePape/idp-controller/api/v1alpha1"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
)

// LocalInfrastructureRequirementResolver resolves infrastructure requirements
// for environments backed by the management cluster.
//
// Local environments have no external cloud infrastructure to report, so each
// requirement is considered successfully observed with an empty resource list.
type LocalInfrastructureRequirementResolver struct{}

func (r *LocalInfrastructureRequirementResolver) Resolve(
	_ context.Context,
	_ *unstructured.Unstructured,
	requirements []platformv1alpha1.InfrastructureRequirement,
	_ map[string]string,
) (map[string]platformv1alpha1.InfrastructureResourceList, error) {
	resources := make(
		map[string]platformv1alpha1.InfrastructureResourceList,
		len(requirements),
	)

	for _, requirement := range requirements {
		resources[requirement.RequirementName] =
			platformv1alpha1.InfrastructureResourceList{}
	}

	return resources, nil
}
