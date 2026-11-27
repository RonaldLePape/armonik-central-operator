package controller

import (
	"context"

	platformv1alpha1 "github.com/RonaldLePape/idp-controller/api/v1alpha1"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"k8s.io/apimachinery/pkg/types"
	ctrl "sigs.k8s.io/controller-runtime"
)

var _ = Describe("InfrastructureObservation provisioner", func() {
	It("creates an InfrastructureObservation for an ArmoniKEnvironment", func() {
		ctx := context.Background()

		const environmentName = "infrastructure-observation-test-environment"

		By("creating an ArmoniKEnvironment")

		environment := newTestArmoniKEnvironment()
		environment.SetName(environmentName)
		environment.Object["spec"].(map[string]interface{})["provider"] = "local"

		Expect(k8sClient.Create(ctx, environment)).To(Succeed())

		currentEnvironment := newArmoniKEnvironment()
		Expect(
			k8sClient.Get(
				ctx,
				types.NamespacedName{Name: environmentName},
				currentEnvironment,
			),
		).To(Succeed())

		DeferCleanup(func() {
			current := newArmoniKEnvironment()
			if err := k8sClient.Get(
				ctx,
				types.NamespacedName{Name: environmentName},
				current,
			); err == nil {
				_ = k8sClient.Delete(ctx, current)
			}

			observation := &platformv1alpha1.InfrastructureObservation{}
			if err := k8sClient.Get(
				ctx,
				types.NamespacedName{Name: environmentName},
				observation,
			); err == nil {
				_ = k8sClient.Delete(ctx, observation)
			}
		})

		By("reconciling the Environment infrastructure observation")

		reconciler := &InfrastructureObservationProvisionerReconciler{
			Client: k8sClient,
		}

		_, err := reconciler.Reconcile(
			ctx,
			ctrl.Request{
				NamespacedName: types.NamespacedName{
					Name: environmentName,
				},
			},
		)
		Expect(err).NotTo(HaveOccurred())

		By("verifying the InfrastructureObservation")

		observation := &platformv1alpha1.InfrastructureObservation{}

		Expect(
			k8sClient.Get(
				ctx,
				types.NamespacedName{Name: environmentName},
				observation,
			),
		).To(Succeed())

		Expect(observation.Spec.EnvironmentRef.Name).
			To(Equal(environmentName))

		Expect(observation.Spec.RequirementsRef.Name).
			To(Equal(armonikInfrastructureRequirementsName))

		Expect(observation.OwnerReferences).To(HaveLen(1))

		owner := observation.OwnerReferences[0]

		Expect(owner.APIVersion).
			To(Equal("platform.ronald.dev/v1alpha1"))
		Expect(owner.Kind).
			To(Equal("ArmoniKEnvironment"))
		Expect(owner.Name).
			To(Equal(environmentName))
		Expect(owner.UID).
			To(Equal(currentEnvironment.GetUID()))

		Expect(owner.Controller).NotTo(BeNil())
		Expect(*owner.Controller).To(BeTrue())

		Expect(owner.BlockOwnerDeletion).NotTo(BeNil())
		Expect(*owner.BlockOwnerDeletion).To(BeTrue())
	})

	It("updates an existing InfrastructureObservation when the Environment changes", func() {
		ctx := context.Background()

		const environmentName = "infrastructure-observation-update-environment"

		environment := newTestArmoniKEnvironment()
		environment.SetName(environmentName)
		environment.Object["spec"].(map[string]interface{})["provider"] = "local"

		Expect(k8sClient.Create(ctx, environment)).To(Succeed())

		currentEnvironment := newArmoniKEnvironment()
		Expect(
			k8sClient.Get(
				ctx,
				types.NamespacedName{Name: environmentName},
				currentEnvironment,
			),
		).To(Succeed())

		observation := &platformv1alpha1.InfrastructureObservation{
			ObjectMeta: metav1.ObjectMeta{
				Name: environmentName,
			},
			Spec: platformv1alpha1.InfrastructureObservationSpec{
				EnvironmentRef: platformv1alpha1.EnvironmentReference{
					Name: "old-environment",
				},
				RequirementsRef: platformv1alpha1.InfrastructureRequirementsReference{
					Name: "old-requirements",
				},
			},
		}

		Expect(k8sClient.Create(ctx, observation)).To(Succeed())

		DeferCleanup(func() {
			current := newArmoniKEnvironment()
			if err := k8sClient.Get(
				ctx,
				types.NamespacedName{Name: environmentName},
				current,
			); err == nil {
				_ = k8sClient.Delete(ctx, current)
			}

			currentObservation := &platformv1alpha1.InfrastructureObservation{}
			if err := k8sClient.Get(
				ctx,
				types.NamespacedName{Name: environmentName},
				currentObservation,
			); err == nil {
				_ = k8sClient.Delete(ctx, currentObservation)
			}
		})

		reconciler := &InfrastructureObservationProvisionerReconciler{
			Client: k8sClient,
		}

		_, err := reconciler.Reconcile(
			ctx,
			ctrl.Request{
				NamespacedName: types.NamespacedName{
					Name: environmentName,
				},
			},
		)
		Expect(err).NotTo(HaveOccurred())

		currentObservation := &platformv1alpha1.InfrastructureObservation{}
		Expect(
			k8sClient.Get(
				ctx,
				types.NamespacedName{Name: environmentName},
				currentObservation,
			),
		).To(Succeed())

		Expect(currentObservation.Spec.EnvironmentRef.Name).
			To(Equal(environmentName))

		Expect(currentObservation.Spec.RequirementsRef.Name).
			To(Equal(armonikInfrastructureRequirementsName))

		Expect(currentObservation.OwnerReferences).To(HaveLen(1))

		owner := currentObservation.OwnerReferences[0]

		Expect(owner.APIVersion).
			To(Equal("platform.ronald.dev/v1alpha1"))
		Expect(owner.Kind).
			To(Equal("ArmoniKEnvironment"))
		Expect(owner.Name).
			To(Equal(environmentName))
		Expect(owner.UID).
			To(Equal(currentEnvironment.GetUID()))
		Expect(owner.Controller).NotTo(BeNil())
		Expect(*owner.Controller).To(BeTrue())
		Expect(owner.BlockOwnerDeletion).NotTo(BeNil())
		Expect(*owner.BlockOwnerDeletion).To(BeTrue())
	})

	It("does not update an InfrastructureObservation that is already up to date", func() {
		ctx := context.Background()

		const environmentName = "infrastructure-observation-idempotent-environment"

		environment := newTestArmoniKEnvironment()
		environment.SetName(environmentName)
		environment.Object["spec"].(map[string]interface{})["provider"] = "local"

		Expect(k8sClient.Create(ctx, environment)).To(Succeed())

		DeferCleanup(func() {
			current := newArmoniKEnvironment()
			if err := k8sClient.Get(
				ctx,
				types.NamespacedName{Name: environmentName},
				current,
			); err == nil {
				_ = k8sClient.Delete(ctx, current)
			}

			observation := &platformv1alpha1.InfrastructureObservation{}
			if err := k8sClient.Get(
				ctx,
				types.NamespacedName{Name: environmentName},
				observation,
			); err == nil {
				_ = k8sClient.Delete(ctx, observation)
			}
		})

		reconciler := &InfrastructureObservationProvisionerReconciler{
			Client: k8sClient,
		}

		request := ctrl.Request{
			NamespacedName: types.NamespacedName{
				Name: environmentName,
			},
		}

		By("creating the InfrastructureObservation during the first reconciliation")

		_, err := reconciler.Reconcile(ctx, request)
		Expect(err).NotTo(HaveOccurred())

		observation := &platformv1alpha1.InfrastructureObservation{}
		Expect(
			k8sClient.Get(
				ctx,
				types.NamespacedName{Name: environmentName},
				observation,
			),
		).To(Succeed())

		resourceVersion := observation.ResourceVersion

		By("reconciling the already correct InfrastructureObservation")

		_, err = reconciler.Reconcile(ctx, request)
		Expect(err).NotTo(HaveOccurred())

		currentObservation := &platformv1alpha1.InfrastructureObservation{}
		Expect(
			k8sClient.Get(
				ctx,
				types.NamespacedName{Name: environmentName},
				currentObservation,
			),
		).To(Succeed())

		Expect(currentObservation.ResourceVersion).To(Equal(resourceVersion))
	})
})
