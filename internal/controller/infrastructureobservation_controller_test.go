package controller

import (
	"context"

	platformv1alpha1 "github.com/RonaldLePape/idp-controller/api/v1alpha1"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/types"
	ctrl "sigs.k8s.io/controller-runtime"
)

type fakeInfrastructureRequirementResolver struct {
	resources map[string]platformv1alpha1.InfrastructureResourceList
	err       error
}

func (r *fakeInfrastructureRequirementResolver) Resolve(
	_ context.Context,
	_ *unstructured.Unstructured,
	_ []platformv1alpha1.InfrastructureRequirement,
	_ map[string]string,
) (map[string]platformv1alpha1.InfrastructureResourceList, error) {
	return r.resources, r.err
}

var _ = Describe("InfrastructureObservation controller", func() {
	It("publishes resources returned by the infrastructure resolver", func() {
		ctx := context.Background()

		const (
			environmentName  = "infrastructure-controller-environment"
			requirementsName = "infrastructure-controller-requirements"
			observationName  = "infrastructure-controller-observation"
		)

		environment := newTestArmoniKEnvironment()
		environment.SetName(environmentName)
		environment.Object["spec"].(map[string]interface{})["provider"] = "local"

		Expect(k8sClient.Create(ctx, environment)).To(Succeed())

		requirements := &platformv1alpha1.InfrastructureRequirements{
			ObjectMeta: metav1.ObjectMeta{
				Name: requirementsName,
			},
			Spec: platformv1alpha1.InfrastructureRequirementsSpec{
				Requirements: []platformv1alpha1.InfrastructureRequirement{
					{
						RequirementName: "clusterSecurityGroup",
						ResourceType:    "SecurityGroup",
						Role:            "ClusterSecurityGroup",
					},
				},
			},
		}

		Expect(k8sClient.Create(ctx, requirements)).To(Succeed())

		observation := &platformv1alpha1.InfrastructureObservation{
			ObjectMeta: metav1.ObjectMeta{
				Name: observationName,
			},
			Spec: platformv1alpha1.InfrastructureObservationSpec{
				EnvironmentRef: platformv1alpha1.EnvironmentReference{
					Name: environmentName,
				},
				RequirementsRef: platformv1alpha1.InfrastructureRequirementsReference{
					Name: requirementsName,
				},
			},
		}

		Expect(k8sClient.Create(ctx, observation)).To(Succeed())

		DeferCleanup(func() {
			_ = k8sClient.Delete(ctx, observation)
			_ = k8sClient.Delete(ctx, requirements)
			_ = k8sClient.Delete(ctx, environment)
		})

		resolver := &fakeInfrastructureRequirementResolver{
			resources: map[string]platformv1alpha1.InfrastructureResourceList{
				"clusterSecurityGroup": {
					Items: []platformv1alpha1.InfrastructureResource{
						{
							Provider:     "test",
							ResourceType: "SecurityGroup",
							Role:         "ClusterSecurityGroup",
							ID:           "sg-test",
							Ownership:    "Confirmed",
						},
					},
				},
			},
		}

		reconciler := &InfrastructureObservationReconciler{
			Client: k8sClient,
			ResolverProvider: &InfrastructureRequirementResolverRegistry{
				Resolvers: map[string]InfrastructureRequirementResolver{
					"local": resolver,
				},
			},
		}

		result, err := reconciler.Reconcile(
			ctx,
			ctrl.Request{
				NamespacedName: types.NamespacedName{
					Name: observationName,
				},
			},
		)

		Expect(err).NotTo(HaveOccurred())
		Expect(result.RequeueAfter).
			To(Equal(infrastructureObservationStableRequeueAfter))

		current := &platformv1alpha1.InfrastructureObservation{}

		Expect(
			k8sClient.Get(
				ctx,
				types.NamespacedName{Name: observationName},
				current,
			),
		).To(Succeed())

		resourceList, found :=
			current.Status.Resources["clusterSecurityGroup"]

		Expect(found).To(BeTrue())
		Expect(resourceList.Items).To(HaveLen(1))

		resource := resourceList.Items[0]

		Expect(resource.Provider).To(Equal("test"))
		Expect(resource.ResourceType).To(Equal("SecurityGroup"))
		Expect(resource.Role).To(Equal("ClusterSecurityGroup"))
		Expect(resource.ID).To(Equal("sg-test"))
		Expect(resource.Ownership).To(Equal("Confirmed"))

		ready := meta.FindStatusCondition(
			current.Status.Conditions,
			"Ready",
		)

		Expect(ready).NotTo(BeNil())
		Expect(ready.Status).To(Equal(metav1.ConditionTrue))
		Expect(ready.Reason).To(Equal("ObservationSucceeded"))
	})
})
