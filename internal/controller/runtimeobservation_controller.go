package controller

import (
	"context"
	"fmt"
	"time"

	platformv1alpha1 "github.com/RonaldLePape/idp-controller/api/v1alpha1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/types"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

const (
	runtimeObservationBootstrapRequeueAfter = 10 * time.Second
	runtimeObservationStableRequeueAfter    = 30 * time.Second
)

// +kubebuilder:rbac:groups=platform.ronald.dev,resources=runtimeobservations,verbs=get;list;watch
// +kubebuilder:rbac:groups=platform.ronald.dev,resources=runtimeobservations/status,verbs=get;update;patch
// +kubebuilder:rbac:groups=platform.ronald.dev,resources=runtimerequirements,verbs=get;list;watch

type RuntimeObservationReconciler struct {
	client.Client
	EnvironmentClientProvider EnvironmentClientProvider
}

func (r *RuntimeObservationReconciler) Reconcile(
	ctx context.Context,
	req ctrl.Request,
) (ctrl.Result, error) {
	observation := &platformv1alpha1.RuntimeObservation{}

	if err := r.Get(
		ctx,
		req.NamespacedName,
		observation,
	); err != nil {
		if apierrors.IsNotFound(err) {
			return ctrl.Result{}, nil
		}

		return ctrl.Result{}, fmt.Errorf(
			"get RuntimeObservation %q: %w",
			req.Name,
			err,
		)
	}

	requirements := &platformv1alpha1.RuntimeRequirements{}

	if err := r.Get(
		ctx,
		types.NamespacedName{
			Name: observation.Spec.RequirementsRef.Name,
		},
		requirements,
	); err != nil {
		return ctrl.Result{}, fmt.Errorf(
			"get RuntimeRequirements %q: %w",
			observation.Spec.RequirementsRef.Name,
			err,
		)
	}

	environment := &unstructured.Unstructured{}

	environment.SetGroupVersionKind(
		schema.GroupVersionKind{
			Group:   "platform.ronald.dev",
			Version: "v1alpha1",
			Kind:    "ArmoniKEnvironment",
		},
	)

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

	if r.EnvironmentClientProvider == nil {
		return ctrl.Result{}, fmt.Errorf(
			"environment client provider is not configured",
		)
	}

	targetClient, err :=
		r.EnvironmentClientProvider.ClientForEnvironment(
			ctx,
			environment,
		)
	if err != nil {
		message := fmt.Sprintf(
			"cannot connect to target cluster for ArmoniKEnvironment %q: %v",
			environment.GetName(),
			err,
		)

		if statusErr := r.setCondition(
			ctx,
			observation,
			metav1.ConditionFalse,
			"TargetClientFailed",
			message,
		); statusErr != nil {
			return ctrl.Result{}, statusErr
		}

		return ctrl.Result{}, fmt.Errorf("%s", message)
	}

	resources, err := resolveRuntimeRequirements(
		ctx,
		targetClient,
		requirements.Spec.Requirements,
		observation.Spec.Parameters,
	)
	if err != nil {
		message := fmt.Sprintf(
			"runtime observation failed: %v",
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
			Message:            "Runtime requirements resolved successfully",
			ObservedGeneration: observation.Generation,
		},
	)

	if err := r.Status().Patch(
		ctx,
		observation,
		client.MergeFrom(base),
	); err != nil {
		return ctrl.Result{}, fmt.Errorf(
			"update RuntimeObservation %q status: %w",
			observation.Name,
			err,
		)
	}

	requeueAfter :=
		runtimeObservationStableRequeueAfter

	if !runtimeObservationIsComplete(
		resources,
		requirements.Spec.Requirements,
	) {
		requeueAfter =
			runtimeObservationBootstrapRequeueAfter
	}

	return ctrl.Result{
		RequeueAfter: requeueAfter,
	}, nil
}

func (r *RuntimeObservationReconciler) setCondition(
	ctx context.Context,
	observation *platformv1alpha1.RuntimeObservation,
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
			"update RuntimeObservation %q condition: %w",
			observation.Name,
			err,
		)
	}

	return nil
}

func (r *RuntimeObservationReconciler) SetupWithManager(
	mgr ctrl.Manager,
) error {
	return ctrl.NewControllerManagedBy(mgr).
		For(&platformv1alpha1.RuntimeObservation{}).
		Complete(r)
}

func runtimeObservationIsComplete(
	resources map[string]platformv1alpha1.RuntimeResourceList,
	requirements []platformv1alpha1.RuntimeRequirement,
) bool {
	for _, requirement := range requirements {
		resourceList, found :=
			resources[requirement.RequirementName]

		if !found || len(resourceList.Items) == 0 {
			return false
		}
	}

	return true
}
