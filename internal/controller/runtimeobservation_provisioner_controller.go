package controller

import (
	"context"
	"fmt"

	platformv1alpha1 "github.com/RonaldLePape/idp-controller/api/v1alpha1"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/types"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"
)

const armonikRuntimeRequirementsName = "armonik-runtime"

// +kubebuilder:rbac:groups=platform.ronald.dev,resources=armonikdeployments,verbs=get;list;watch
// +kubebuilder:rbac:groups=platform.ronald.dev,resources=runtimeobservations,verbs=get;list;watch;create;update;patch

// RuntimeObservationProvisionerReconciler ensures that every ArmoniKDeployment
// whose control-plane namespace has been published has a RuntimeObservation.
type RuntimeObservationProvisionerReconciler struct {
	client.Client
}

func (r *RuntimeObservationProvisionerReconciler) Reconcile(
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
		// The Composition Function has not published the intended
		// control-plane namespace yet.
		return ctrl.Result{}, nil
	}

	observation := &platformv1alpha1.RuntimeObservation{}
	err = r.Get(
		ctx,
		types.NamespacedName{Name: deployment.GetName()},
		observation,
	)

	switch {
	case err == nil:
		base := observation.DeepCopy()

		observation.Spec.EnvironmentRef =
			platformv1alpha1.EnvironmentReference{
				Name: environmentName,
			}

		observation.Spec.RequirementsRef =
			platformv1alpha1.RuntimeRequirementsReference{
				Name: armonikRuntimeRequirementsName,
			}

		observation.Spec.Parameters = map[string]string{
			"deploymentName":      deployment.GetName(),
			"deploymentNamespace": namespaceName,
		}

		if err := controllerutil.SetControllerReference(
			deployment,
			observation,
			r.Scheme(),
		); err != nil {
			return ctrl.Result{}, fmt.Errorf(
				"set ArmoniKDeployment owner reference on RuntimeObservation %q: %w",
				observation.Name,
				err,
			)
		}

		if err := r.Patch(
			ctx,
			observation,
			client.MergeFrom(base),
		); err != nil {
			return ctrl.Result{}, fmt.Errorf(
				"update RuntimeObservation %q: %w",
				observation.Name,
				err,
			)
		}

		return ctrl.Result{}, nil

	case apierrors.IsNotFound(err):
		observation = &platformv1alpha1.RuntimeObservation{
			ObjectMeta: metav1.ObjectMeta{
				Name: deployment.GetName(),
			},
			Spec: platformv1alpha1.RuntimeObservationSpec{
				EnvironmentRef: platformv1alpha1.EnvironmentReference{
					Name: environmentName,
				},
				RequirementsRef: platformv1alpha1.RuntimeRequirementsReference{
					Name: armonikRuntimeRequirementsName,
				},
				Parameters: map[string]string{
					"deploymentName":      deployment.GetName(),
					"deploymentNamespace": namespaceName,
				},
			},
		}

		if err := controllerutil.SetControllerReference(
			deployment,
			observation,
			r.Scheme(),
		); err != nil {
			return ctrl.Result{}, fmt.Errorf(
				"set ArmoniKDeployment owner reference on RuntimeObservation %q: %w",
				observation.Name,
				err,
			)
		}

		if err := r.Create(ctx, observation); err != nil {
			return ctrl.Result{}, fmt.Errorf(
				"create RuntimeObservation %q: %w",
				observation.Name,
				err,
			)
		}

	default:
		return ctrl.Result{}, err
	}

	return ctrl.Result{}, nil
}

func (r *RuntimeObservationProvisionerReconciler) SetupWithManager(
	mgr ctrl.Manager,
) error {
	return ctrl.NewControllerManagedBy(mgr).
		For(newArmoniKDeploymentObject()).
		Named("runtimeobservationprovisioner").
		Complete(r)
}
