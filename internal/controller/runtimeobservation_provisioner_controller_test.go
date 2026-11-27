package controller

import (
	"context"

	platformv1alpha1 "github.com/RonaldLePape/idp-controller/api/v1alpha1"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/types"
	ctrl "sigs.k8s.io/controller-runtime"
)

var _ = Describe("RuntimeObservation provisioner", func() {
	It("creates a RuntimeObservation for an ArmoniKDeployment", func() {
		ctx := context.Background()

		const (
			environmentName = "runtime-observation-test-environment"
			deploymentName  = "runtime-observation-test-deployment"
			deploymentNS    = "runtime-observation-test-namespace"
		)

		By("creating an ArmoniKDeployment")

		deployment := newArmoniKDeployment(
			deploymentName,
			environmentName,
			deploymentNS,
		)
		deployment.Object["spec"].(map[string]interface{})["version"] = "0.1.7"

		Expect(k8sClient.Create(ctx, deployment)).To(Succeed())

		// ArmoniKDeployment exposes status as a subresource. Simulate the
		// Composition Function publishing the intended control-plane namespace.
		currentDeployment := newArmoniKDeploymentObject()
		Expect(
			k8sClient.Get(
				ctx,
				types.NamespacedName{Name: deploymentName},
				currentDeployment,
			),
		).To(Succeed())

		Expect(
			unstructured.SetNestedField(
				currentDeployment.Object,
				deploymentNS,
				"status",
				"controlPlane",
				"namespace",
			),
		).To(Succeed())

		Expect(k8sClient.Status().Update(ctx, currentDeployment)).To(Succeed())

		DeferCleanup(func() {
			current := newArmoniKDeploymentObject()
			if err := k8sClient.Get(
				ctx,
				types.NamespacedName{Name: deploymentName},
				current,
			); err == nil {
				_ = k8sClient.Delete(ctx, current)
			}

			observation := &platformv1alpha1.RuntimeObservation{}
			if err := k8sClient.Get(
				ctx,
				types.NamespacedName{Name: deploymentName},
				observation,
			); err == nil {
				_ = k8sClient.Delete(ctx, observation)
			}
		})

		By("reconciling the Deployment runtime observation")

		reconciler := &RuntimeObservationProvisionerReconciler{
			Client: k8sClient,
		}

		_, err := reconciler.Reconcile(
			ctx,
			ctrl.Request{
				NamespacedName: types.NamespacedName{
					Name: deploymentName,
				},
			},
		)
		Expect(err).NotTo(HaveOccurred())

		By("verifying the RuntimeObservation")

		observation := &platformv1alpha1.RuntimeObservation{}
		Expect(
			k8sClient.Get(
				ctx,
				types.NamespacedName{Name: deploymentName},
				observation,
			),
		).To(Succeed())

		Expect(observation.Spec.EnvironmentRef.Name).To(Equal(environmentName))
		Expect(observation.Spec.RequirementsRef.Name).To(Equal("armonik-runtime"))

		Expect(observation.Spec.Parameters).To(Equal(map[string]string{
			"deploymentName":      deploymentName,
			"deploymentNamespace": deploymentNS,
		}))

		Expect(observation.OwnerReferences).To(HaveLen(1))

		owner := observation.OwnerReferences[0]
		Expect(owner.APIVersion).To(Equal("platform.ronald.dev/v1alpha1"))
		Expect(owner.Kind).To(Equal("ArmoniKDeployment"))
		Expect(owner.Name).To(Equal(deploymentName))
		Expect(owner.UID).To(Equal(currentDeployment.GetUID()))
		Expect(owner.Controller).NotTo(BeNil())
		Expect(*owner.Controller).To(BeTrue())
		Expect(owner.BlockOwnerDeletion).NotTo(BeNil())
		Expect(*owner.BlockOwnerDeletion).To(BeTrue())
	})

	It("updates an existing RuntimeObservation when the Deployment changes", func() {
		ctx := context.Background()

		const (
			environmentName = "runtime-observation-update-environment"
			deploymentName  = "runtime-observation-update-deployment"
			deploymentNS    = "runtime-observation-update-namespace"
		)

		deployment := newArmoniKDeployment(
			deploymentName,
			environmentName,
			deploymentNS,
		)
		deployment.Object["spec"].(map[string]interface{})["version"] = "0.1.7"

		Expect(k8sClient.Create(ctx, deployment)).To(Succeed())

		currentDeployment := newArmoniKDeploymentObject()
		Expect(
			k8sClient.Get(
				ctx,
				types.NamespacedName{Name: deploymentName},
				currentDeployment,
			),
		).To(Succeed())

		Expect(
			unstructured.SetNestedField(
				currentDeployment.Object,
				deploymentNS,
				"status",
				"controlPlane",
				"namespace",
			),
		).To(Succeed())

		Expect(k8sClient.Status().Update(ctx, currentDeployment)).To(Succeed())

		observation := &platformv1alpha1.RuntimeObservation{
			ObjectMeta: metav1.ObjectMeta{
				Name: deploymentName,
			},
			Spec: platformv1alpha1.RuntimeObservationSpec{
				EnvironmentRef: platformv1alpha1.EnvironmentReference{
					Name: "old-environment",
				},
				RequirementsRef: platformv1alpha1.RuntimeRequirementsReference{
					Name: "old-requirements",
				},
				Parameters: map[string]string{
					"deploymentName":      deploymentName,
					"deploymentNamespace": "old-namespace",
				},
			},
		}

		Expect(k8sClient.Create(ctx, observation)).To(Succeed())

		DeferCleanup(func() {
			current := newArmoniKDeploymentObject()
			if err := k8sClient.Get(
				ctx,
				types.NamespacedName{Name: deploymentName},
				current,
			); err == nil {
				_ = k8sClient.Delete(ctx, current)
			}

			currentObservation := &platformv1alpha1.RuntimeObservation{}
			if err := k8sClient.Get(
				ctx,
				types.NamespacedName{Name: deploymentName},
				currentObservation,
			); err == nil {
				_ = k8sClient.Delete(ctx, currentObservation)
			}
		})

		reconciler := &RuntimeObservationProvisionerReconciler{
			Client: k8sClient,
		}

		_, err := reconciler.Reconcile(
			ctx,
			ctrl.Request{
				NamespacedName: types.NamespacedName{
					Name: deploymentName,
				},
			},
		)
		Expect(err).NotTo(HaveOccurred())

		currentObservation := &platformv1alpha1.RuntimeObservation{}
		Expect(
			k8sClient.Get(
				ctx,
				types.NamespacedName{Name: deploymentName},
				currentObservation,
			),
		).To(Succeed())

		Expect(currentObservation.Spec.EnvironmentRef.Name).To(Equal(environmentName))
		Expect(currentObservation.Spec.RequirementsRef.Name).To(Equal(armonikRuntimeRequirementsName))
		Expect(currentObservation.Spec.Parameters).To(Equal(map[string]string{
			"deploymentName":      deploymentName,
			"deploymentNamespace": deploymentNS,
		}))
		Expect(currentObservation.OwnerReferences).To(HaveLen(1))

		owner := currentObservation.OwnerReferences[0]
		Expect(owner.APIVersion).To(Equal("platform.ronald.dev/v1alpha1"))
		Expect(owner.Kind).To(Equal("ArmoniKDeployment"))
		Expect(owner.Name).To(Equal(deploymentName))
		Expect(owner.UID).To(Equal(currentDeployment.GetUID()))
		Expect(owner.Controller).NotTo(BeNil())
		Expect(*owner.Controller).To(BeTrue())
		Expect(owner.BlockOwnerDeletion).NotTo(BeNil())
		Expect(*owner.BlockOwnerDeletion).To(BeTrue())
	})

	It("does not update a RuntimeObservation that is already up to date", func() {
		ctx := context.Background()

		const (
			environmentName = "runtime-observation-idempotent-environment"
			deploymentName  = "runtime-observation-idempotent-deployment"
			deploymentNS    = "runtime-observation-idempotent-namespace"
		)

		deployment := newArmoniKDeployment(
			deploymentName,
			environmentName,
			deploymentNS,
		)
		deployment.Object["spec"].(map[string]interface{})["version"] = "0.1.7"

		Expect(k8sClient.Create(ctx, deployment)).To(Succeed())

		currentDeployment := newArmoniKDeploymentObject()
		Expect(
			k8sClient.Get(
				ctx,
				types.NamespacedName{Name: deploymentName},
				currentDeployment,
			),
		).To(Succeed())

		Expect(
			unstructured.SetNestedField(
				currentDeployment.Object,
				deploymentNS,
				"status",
				"controlPlane",
				"namespace",
			),
		).To(Succeed())

		Expect(k8sClient.Status().Update(ctx, currentDeployment)).To(Succeed())

		DeferCleanup(func() {
			current := newArmoniKDeploymentObject()
			if err := k8sClient.Get(
				ctx,
				types.NamespacedName{Name: deploymentName},
				current,
			); err == nil {
				_ = k8sClient.Delete(ctx, current)
			}

			observation := &platformv1alpha1.RuntimeObservation{}
			if err := k8sClient.Get(
				ctx,
				types.NamespacedName{Name: deploymentName},
				observation,
			); err == nil {
				_ = k8sClient.Delete(ctx, observation)
			}
		})

		reconciler := &RuntimeObservationProvisionerReconciler{
			Client: k8sClient,
		}

		request := ctrl.Request{
			NamespacedName: types.NamespacedName{
				Name: deploymentName,
			},
		}

		By("creating the RuntimeObservation during the first reconciliation")

		_, err := reconciler.Reconcile(ctx, request)
		Expect(err).NotTo(HaveOccurred())

		observation := &platformv1alpha1.RuntimeObservation{}
		Expect(
			k8sClient.Get(
				ctx,
				types.NamespacedName{Name: deploymentName},
				observation,
			),
		).To(Succeed())

		resourceVersion := observation.ResourceVersion

		By("reconciling the already correct RuntimeObservation")

		_, err = reconciler.Reconcile(ctx, request)
		Expect(err).NotTo(HaveOccurred())

		currentObservation := &platformv1alpha1.RuntimeObservation{}
		Expect(
			k8sClient.Get(
				ctx,
				types.NamespacedName{Name: deploymentName},
				currentObservation,
			),
		).To(Succeed())

		Expect(currentObservation.ResourceVersion).To(Equal(resourceVersion))
	})
})
