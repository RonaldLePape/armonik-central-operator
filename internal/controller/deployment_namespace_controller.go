package controller

import (
	"context"
	"fmt"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

type EnvironmentClientProvider interface {
	ClientForEnvironment(
		context.Context,
		*unstructured.Unstructured,
	) (client.Client, error)
}

// ArmoniKDeploymentNamespaceReconciler ensures that the control-plane namespace
// requested by an ArmoniKDeployment exists in its ArmoniKEnvironment target
// cluster.
type ArmoniKDeploymentNamespaceReconciler struct {
	client.Client
	Scheme                    *runtime.Scheme
	EnvironmentClientProvider EnvironmentClientProvider
}

func (r *ArmoniKDeploymentNamespaceReconciler) Reconcile(
	ctx context.Context,
	req ctrl.Request,
) (ctrl.Result, error) {
	deployment := newArmoniKDeploymentObject()
	if err := r.Get(ctx, req.NamespacedName, deployment); err != nil {
		return ctrl.Result{}, client.IgnoreNotFound(err)
	}

	environmentName, found, err := unstructured.NestedString(
		deployment.Object,
		"spec",
		"environmentRef",
		"name",
	)
	if err != nil {
		return ctrl.Result{}, err
	}
	if !found || environmentName == "" {
		return ctrl.Result{}, fmt.Errorf(
			"ArmoniKDeployment %q has no spec.environmentRef.name",
			deployment.GetName(),
		)
	}

	namespaceName, found, err := unstructured.NestedString(
		deployment.Object,
		"status",
		"controlPlane",
		"namespace",
	)
	if err != nil {
		return ctrl.Result{}, err
	}
	if !found || namespaceName == "" {
		// The Composition Function has not published the intended control-plane
		// namespace yet. There is nothing to realize in the target cluster.
		return ctrl.Result{}, nil
	}

	environment := newArmoniKEnvironment()
	if err := r.Get(
		ctx,
		types.NamespacedName{Name: environmentName},
		environment,
	); err != nil {
		return ctrl.Result{}, client.IgnoreNotFound(err)
	}

	targetClient, err := r.EnvironmentClientProvider.ClientForEnvironment(
		ctx,
		environment,
	)
	if err != nil {
		return ctrl.Result{}, err
	}

	namespace := &corev1.Namespace{}
	err = targetClient.Get(
		ctx,
		types.NamespacedName{Name: namespaceName},
		namespace,
	)
	switch {
	case err == nil:
		// Already realized in the target cluster.

	case apierrors.IsNotFound(err):
		namespace = &corev1.Namespace{
			ObjectMeta: metav1.ObjectMeta{
				Name: namespaceName,
			},
		}
		if err := targetClient.Create(ctx, namespace); err != nil {
			return ctrl.Result{}, err
		}

	default:
		return ctrl.Result{}, err
	}

	return ctrl.Result{}, nil
}

func (r *ArmoniKDeploymentNamespaceReconciler) SetupWithManager(
	mgr ctrl.Manager,
) error {
	return ctrl.NewControllerManagedBy(mgr).
		For(newArmoniKDeploymentObject()).
		Named("armonikdeploymentnamespace").
		Complete(r)
}
