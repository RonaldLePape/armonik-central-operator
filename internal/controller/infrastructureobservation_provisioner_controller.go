package controller

import (
	"context"
	"fmt"

	platformv1alpha1 "github.com/RonaldLePape/idp-controller/api/v1alpha1"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"
)

const armonikInfrastructureRequirementsName = "armonik-environment-infrastructure"

// +kubebuilder:rbac:groups=platform.ronald.dev,resources=armonikenvironments,verbs=get;list;watch
// +kubebuilder:rbac:groups=platform.ronald.dev,resources=infrastructureobservations,verbs=get;list;watch;create;update;patch

// InfrastructureObservationProvisionerReconciler ensures that every
// ArmoniKEnvironment has an InfrastructureObservation.
type InfrastructureObservationProvisionerReconciler struct {
	client.Client
}

func (r *InfrastructureObservationProvisionerReconciler) Reconcile(
	ctx context.Context,
	req ctrl.Request,
) (ctrl.Result, error) {
	environment := newArmoniKEnvironment()

	if err := r.Get(
		ctx,
		req.NamespacedName,
		environment,
	); err != nil {
		return ctrl.Result{}, client.IgnoreNotFound(err)
	}

	observation := &platformv1alpha1.InfrastructureObservation{}

	err := r.Get(
		ctx,
		types.NamespacedName{Name: environment.GetName()},
		observation,
	)

	switch {
	case err == nil:
		base := observation.DeepCopy()

		observation.Spec.EnvironmentRef =
			platformv1alpha1.EnvironmentReference{
				Name: environment.GetName(),
			}

		observation.Spec.RequirementsRef =
			platformv1alpha1.InfrastructureRequirementsReference{
				Name: armonikInfrastructureRequirementsName,
			}

		if err := controllerutil.SetControllerReference(
			environment,
			observation,
			r.Scheme(),
		); err != nil {
			return ctrl.Result{}, fmt.Errorf(
				"set ArmoniKEnvironment owner reference on InfrastructureObservation %q: %w",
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
				"update InfrastructureObservation %q: %w",
				observation.Name,
				err,
			)
		}

		return ctrl.Result{}, nil

	case apierrors.IsNotFound(err):
		observation = &platformv1alpha1.InfrastructureObservation{
			ObjectMeta: metav1.ObjectMeta{
				Name: environment.GetName(),
			},
			Spec: platformv1alpha1.InfrastructureObservationSpec{
				EnvironmentRef: platformv1alpha1.EnvironmentReference{
					Name: environment.GetName(),
				},
				RequirementsRef: platformv1alpha1.InfrastructureRequirementsReference{
					Name: armonikInfrastructureRequirementsName,
				},
			},
		}

		if err := controllerutil.SetControllerReference(
			environment,
			observation,
			r.Scheme(),
		); err != nil {
			return ctrl.Result{}, fmt.Errorf(
				"set ArmoniKEnvironment owner reference on InfrastructureObservation %q: %w",
				observation.Name,
				err,
			)
		}

		if err := r.Create(ctx, observation); err != nil {
			return ctrl.Result{}, fmt.Errorf(
				"create InfrastructureObservation %q: %w",
				observation.Name,
				err,
			)
		}

	default:
		return ctrl.Result{}, err
	}

	return ctrl.Result{}, nil
}

func (r *InfrastructureObservationProvisionerReconciler) SetupWithManager(
	mgr ctrl.Manager,
) error {
	return ctrl.NewControllerManagedBy(mgr).
		For(newArmoniKEnvironment()).
		Named("infrastructureobservationprovisioner").
		Complete(r)
}
