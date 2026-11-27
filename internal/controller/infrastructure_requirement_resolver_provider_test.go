package controller

import (
	"context"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("InfrastructureRequirementResolverRegistry", func() {
	It("selects the resolver matching the environment provider", func() {
		environment := newTestArmoniKEnvironment()
		environment.SetName("resolver-provider-test")
		environment.Object["spec"].(map[string]interface{})["provider"] = "local"

		localResolver := &LocalInfrastructureRequirementResolver{}

		registry := &InfrastructureRequirementResolverRegistry{
			Resolvers: map[string]InfrastructureRequirementResolver{
				"local": localResolver,
			},
		}

		resolver, err := registry.ResolverForEnvironment(
			context.Background(),
			environment,
		)

		Expect(err).NotTo(HaveOccurred())
		Expect(resolver).To(BeIdenticalTo(localResolver))
	})

	It("rejects an unconfigured provider", func() {
		environment := newTestArmoniKEnvironment()
		environment.SetName("resolver-provider-unknown")
		environment.Object["spec"].(map[string]interface{})["provider"] =
			"future-cloud"

		registry := &InfrastructureRequirementResolverRegistry{
			Resolvers: map[string]InfrastructureRequirementResolver{
				"local": &LocalInfrastructureRequirementResolver{},
			},
		}

		_, err := registry.ResolverForEnvironment(
			context.Background(),
			environment,
		)

		Expect(err).To(HaveOccurred())
		Expect(err.Error()).To(ContainSubstring(
			`infrastructure resolver for provider "future-cloud" is not configured`,
		))
	})
})
