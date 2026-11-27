package controller

import (
	"context"
	"fmt"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
)

// InfrastructureRequirementResolverProvider selects the infrastructure
// resolver appropriate for an ArmoniKEnvironment.
type InfrastructureRequirementResolverProvider interface {
	ResolverForEnvironment(
		ctx context.Context,
		environment *unstructured.Unstructured,
	) (InfrastructureRequirementResolver, error)
}

// InfrastructureRequirementResolverRegistry selects resolvers by the
// ArmoniKEnvironment spec.provider value.
type InfrastructureRequirementResolverRegistry struct {
	Resolvers map[string]InfrastructureRequirementResolver
}

func (r *InfrastructureRequirementResolverRegistry) ResolverForEnvironment(
	_ context.Context,
	environment *unstructured.Unstructured,
) (InfrastructureRequirementResolver, error) {
	provider, found, err := unstructured.NestedString(
		environment.Object,
		"spec",
		"provider",
	)
	if err != nil {
		return nil, fmt.Errorf(
			"read provider for ArmoniKEnvironment %q: %w",
			environment.GetName(),
			err,
		)
	}

	if !found || provider == "" {
		return nil, fmt.Errorf(
			"ArmoniKEnvironment %q does not define spec.provider",
			environment.GetName(),
		)
	}

	resolver, found := r.Resolvers[provider]
	if !found {
		return nil, fmt.Errorf(
			"infrastructure resolver for provider %q is not configured",
			provider,
		)
	}

	return resolver, nil
}
