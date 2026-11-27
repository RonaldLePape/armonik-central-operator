package controller

import (
	"context"

	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/types"
	ctrl "sigs.k8s.io/controller-runtime"
)

type fakeEnvironmentClientProvider struct {
	targetClient client.Client
}

func (p *fakeEnvironmentClientProvider) ClientForEnvironment(
	_ context.Context,
	_ *unstructured.Unstructured,
) (client.Client, error) {
	return p.targetClient, nil
}

var _ = Describe("ArmoniKDeployment namespace controller", func() {
	It("ensures the Deployment namespace in the target Environment", func() {
		ctx := context.Background()

		const (
			environmentName = "namespace-target-test-environment"
			deploymentName  = "namespace-target-test-deployment"
			deploymentNS    = "namespace-target-test-deployment"
		)

		By("creating a local Environment")

		environment := newTestArmoniKEnvironment()
		environment.SetName(environmentName)
		spec := environment.Object["spec"].(map[string]interface{})
		spec["provider"] = "local"

		Expect(k8sClient.Create(ctx, environment)).To(Succeed())

		DeferCleanup(func() {
			current := newTestArmoniKEnvironment()
			if err := k8sClient.Get(
				ctx,
				types.NamespacedName{Name: environmentName},
				current,
			); err == nil {
				_ = k8sClient.Delete(ctx, current)
			}
		})

		By("creating an ArmoniKDeployment whose control-plane namespace has been published")

		deployment := newArmoniKDeployment(
			deploymentName,
			environmentName,
			deploymentNS,
		)
		deployment.Object["spec"].(map[string]interface{})["version"] = "0.1.7"

		Expect(k8sClient.Create(ctx, deployment)).To(Succeed())

		// ArmoniKDeployment exposes a status subresource. The API server does not
		// persist status supplied on Create, so simulate the Composition Function
		// publishing the intended control-plane namespace.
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
		})

		By("reconciling the Deployment target namespace")

		reconciler := &ArmoniKDeploymentNamespaceReconciler{
			Client: k8sClient,
			EnvironmentClientProvider: &EnvironmentClientFactory{
				Client:     k8sClient,
				RESTConfig: cfg,
				Scheme:     k8sClient.Scheme(),
			},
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

		By("verifying that the namespace exists in the target cluster")

		namespace := &corev1.Namespace{}
		Expect(
			k8sClient.Get(
				ctx,
				types.NamespacedName{Name: deploymentNS},
				namespace,
			),
		).To(Succeed())

		DeferCleanup(func() {
			_ = k8sClient.Delete(ctx, namespace)
		})

	})

	It("creates the namespace in the target cluster and not in the management cluster", func() {
		ctx := context.Background()

		const (
			environmentName = "namespace-routing-test-environment"
			deploymentName  = "namespace-routing-test-deployment"
			deploymentNS    = "namespace-routing-test-deployment"
		)

		By("creating the Environment in the management cluster")

		environment := newTestArmoniKEnvironment()
		environment.SetName(environmentName)
		spec := environment.Object["spec"].(map[string]interface{})
		spec["provider"] = "local"

		Expect(k8sClient.Create(ctx, environment)).To(Succeed())

		DeferCleanup(func() {
			current := newTestArmoniKEnvironment()
			if err := k8sClient.Get(
				ctx,
				types.NamespacedName{Name: environmentName},
				current,
			); err == nil {
				_ = k8sClient.Delete(ctx, current)
			}
		})

		By("creating the Deployment in the management cluster")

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
		})

		By("providing a Kubernetes client distinct from the management client")

		targetClient := fake.NewClientBuilder().
			WithScheme(k8sClient.Scheme()).
			Build()

		reconciler := &ArmoniKDeploymentNamespaceReconciler{
			Client: k8sClient,
			EnvironmentClientProvider: &fakeEnvironmentClientProvider{
				targetClient: targetClient,
			},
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

		By("verifying that the namespace exists in the target cluster")

		targetNamespace := &corev1.Namespace{}
		Expect(
			targetClient.Get(
				ctx,
				types.NamespacedName{Name: deploymentNS},
				targetNamespace,
			),
		).To(Succeed())

		By("verifying that the namespace was not created in the management cluster")

		managementNamespace := &corev1.Namespace{}
		err = k8sClient.Get(
			ctx,
			types.NamespacedName{Name: deploymentNS},
			managementNamespace,
		)
		Expect(apierrors.IsNotFound(err)).To(BeTrue())
	})

})
