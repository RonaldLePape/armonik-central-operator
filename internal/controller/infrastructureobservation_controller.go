package controller

import (
	"context"
	"fmt"
	"time"

	platformv1alpha1 "github.com/RonaldLePape/idp-controller/api/v1alpha1"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

const (
	infrastructureObservationBootstrapRequeueAfter = 10 * time.Second
	infrastructureObservationStableRequeueAfter    = 30 * time.Second
)

// +kubebuilder:rbac:groups=platform.ronald.dev,resources=infrastructureobservations,verbs=get;list;watch
// +kubebuilder:rbac:groups=platform.ronald.dev,resources=infrastructureobservations/status,verbs=get;update;patch
// +kubebuilder:rbac:groups=platform.ronald.dev,resources=infrastructurerequirements,verbs=get;list;watch
// +kubebuilder:rbac:groups=platform.ronald.dev,resources=armonikenvironments,verbs=get;list;watch

type InfrastructureObservationReconciler struct {
	client.Client
	ResolverProvider InfrastructureRequirementResolverProvider
}

func (r *InfrastructureObservationReconciler) Reconcile(
	ctx context.Context,
	req ctrl.Request,
) (ctrl.Result, error) {
	observation := &platformv1alpha1.InfrastructureObservation{}

	if err := r.Get(
		ctx,
		req.NamespacedName,
		observation,
	); err != nil {
		if apierrors.IsNotFound(err) {
			return ctrl.Result{}, nil
		}

		return ctrl.Result{}, fmt.Errorf(
			"get InfrastructureObservation %q: %w",
			req.Name,
			err,
		)
	}

	requirements := &platformv1alpha1.InfrastructureRequirements{}

	if err := r.Get(
		ctx,
		types.NamespacedName{
			Name: observation.Spec.RequirementsRef.Name,
		},
		requirements,
	); err != nil {
		return ctrl.Result{}, fmt.Errorf(
			"get InfrastructureRequirements %q: %w",
			observation.Spec.RequirementsRef.Name,
			err,
		)
	}

	environment := newArmoniKEnvironment()

	if err := r.Get(
		ctx,
		types.NamespacedName{
			Name: observation.Spec.EnvironmentRef.Name,
		},
		environment,
	); err != nil {
		return ctrl.Result{}, fmt.Errorf(
			"get ArmoniKEnvironment %q: %w",
			observation.Spec.EnvironmentRef.Name,
			err,
		)
	}

	if r.ResolverProvider == nil {
		return ctrl.Result{}, fmt.Errorf(
			"infrastructure requirement resolver provider is not configured",
		)
	}

	resolver, err := r.ResolverProvider.ResolverForEnvironment(
		ctx,
		environment,
	)
	if err != nil {
		message := fmt.Sprintf(
			"infrastructure resolver selection failed: %v",
			err,
		)

		if statusErr := r.setCondition(
			ctx,
			observation,
			metav1.ConditionFalse,
			"ResolverSelectionFailed",
			message,
		); statusErr != nil {
			return ctrl.Result{}, statusErr
		}

		return ctrl.Result{}, fmt.Errorf("%s", message)
	}

	resources, err := resolver.Resolve(
		ctx,
		environment,
		requirements.Spec.Requirements,
		observation.Spec.Parameters,
	)
	if err != nil {
		message := fmt.Sprintf(
			"infrastructure observation failed: %v",
			err,
		)

		if statusErr := r.setCondition(
			ctx,
			observation,
			metav1.ConditionFalse,
			"ObservationFailed",
			message,
		); statusErr != nil {
			return ctrl.Result{}, statusErr
		}

		return ctrl.Result{}, fmt.Errorf("%s", message)
	}

	base := observation.DeepCopy()

	observation.Status.Resources = resources

	meta.SetStatusCondition(
		&observation.Status.Conditions,
		metav1.Condition{
			Type:               "Ready",
			Status:             metav1.ConditionTrue,
			Reason:             "ObservationSucceeded",
			Message:            "Infrastructure requirements resolved successfully",
			ObservedGeneration: observation.Generation,
		},
	)

	if err := r.Status().Patch(
		ctx,
		observation,
		client.MergeFrom(base),
	); err != nil {
		return ctrl.Result{}, fmt.Errorf(
			"update InfrastructureObservation %q status: %w",
			observation.Name,
			err,
		)
	}

	requeueAfter := infrastructureObservationStableRequeueAfter

	if !infrastructureObservationIsComplete(
		resources,
		requirements.Spec.Requirements,
	) {
		requeueAfter = infrastructureObservationBootstrapRequeueAfter
	}

	return ctrl.Result{
		RequeueAfter: requeueAfter,
	}, nil
}

func (r *InfrastructureObservationReconciler) setCondition(
	ctx context.Context,
	observation *platformv1alpha1.InfrastructureObservation,
	status metav1.ConditionStatus,
	reason string,
	message string,
) error {
	base := observation.DeepCopy()

	meta.SetStatusCondition(
		&observation.Status.Conditions,
		metav1.Condition{
			Type:               "Ready",
			Status:             status,
			Reason:             reason,
			Message:            message,
			ObservedGeneration: observation.Generation,
		},
	)

	if err := r.Status().Patch(
		ctx,
		observation,
		client.MergeFrom(base),
	); err != nil {
		return fmt.Errorf(
			"update InfrastructureObservation %q condition: %w",
			observation.Name,
			err,
		)
	}

	return nil
}

func (r *InfrastructureObservationReconciler) SetupWithManager(
	mgr ctrl.Manager,
) error {
	return ctrl.NewControllerManagedBy(mgr).
		For(&platformv1alpha1.InfrastructureObservation{}).
		Named("infrastructureobservation").
		Complete(r)
}

func infrastructureObservationIsComplete(
	resources map[string]platformv1alpha1.InfrastructureResourceList,
	requirements []platformv1alpha1.InfrastructureRequirement,
) bool {
	for _, requirement := range requirements {
		if _, found := resources[requirement.RequirementName]; !found {
			return false
		}
	}

	return true
}
