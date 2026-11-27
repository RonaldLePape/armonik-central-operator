/*
Copyright 2026.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

package controller

import (
	"context"
	"fmt"
	"time"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/log"

	platformv1alpha1 "github.com/RonaldLePape/idp-controller/api/v1alpha1"
)

const gitOpsSyncRequeueAfter = 2 * time.Second

// ArmoniKGitopsSynchronizerReconciler reconciles an
// ArmoniKGitopsSynchronizer object.
type ArmoniKGitopsSynchronizerReconciler struct {
	client.Client
	Scheme *runtime.Scheme

	ArgoCD ArgoCDClient
}

// +kubebuilder:rbac:groups=platform.ronald.dev,resources=armonikgitopssynchronizers,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups=platform.ronald.dev,resources=armonikgitopssynchronizers/status,verbs=get;update;patch
// +kubebuilder:rbac:groups=platform.ronald.dev,resources=armonikgitopssynchronizers/finalizers,verbs=update

func (r *ArmoniKGitopsSynchronizerReconciler) Reconcile(
	ctx context.Context,
	req ctrl.Request,
) (ctrl.Result, error) {
	logger := log.FromContext(ctx)

	var synchronizer platformv1alpha1.ArmoniKGitopsSynchronizer

	if err := r.Get(ctx, req.NamespacedName, &synchronizer); err != nil {
		if apierrors.IsNotFound(err) {
			return ctrl.Result{}, nil
		}

		return ctrl.Result{}, err
	}

	requestedRevision := synchronizer.Spec.RequestedRevision
	observedRevision := synchronizer.Status.ObservedRevision

	logger.Info(
		"reconciling ArmoniK GitOps synchronization",
		"application", synchronizer.Spec.Application,
		"requestedRevision", requestedRevision,
		"observedRevision", observedRevision,
		"phase", synchronizer.Status.Phase,
	)

	/*
	 * Desired state already reached.
	 */
	if requestedRevision == observedRevision {
		return ctrl.Result{}, nil
	}

	if r.ArgoCD == nil {
		return ctrl.Result{}, fmt.Errorf(
			"Argo CD client is not configured",
		)
	}

	/*
	 * Observe the current Argo CD Application state first.
	 */
	argoStatus, err := r.ArgoCD.GetStatus(
		ctx,
		synchronizer.Spec.Application,
	)
	if err != nil {
		return ctrl.Result{}, fmt.Errorf(
			"get Argo CD application status: %w",
			err,
		)
	}

	logger.Info(
		"observed Argo CD application status",
		"application", synchronizer.Spec.Application,
		"operationPhase", argoStatus.OperationPhase,
		"operationRevision", argoStatus.OperationRevision,
		"syncRevision", argoStatus.SyncRevision,
	)

	/*
	 * Argo CD has successfully synchronized the requested revision.
	 *
	 * This is the ONLY place where observedRevision is advanced.
	 */
	if argoStatus.OperationPhase == "Succeeded" &&
		argoStatus.SyncRevision == requestedRevision {
		now := metav1.Now()

		synchronizer.Status.ObservedRevision = requestedRevision
		synchronizer.Status.LastAttemptedRevision = requestedRevision
		synchronizer.Status.Phase = "Synced"
		synchronizer.Status.Message = fmt.Sprintf(
			"Application %q synchronized successfully to revision %q",
			synchronizer.Spec.Application,
			requestedRevision,
		)
		synchronizer.Status.LastSyncTime = &now

		if err := r.Status().Update(ctx, &synchronizer); err != nil {
			return ctrl.Result{}, err
		}

		logger.Info(
			"Argo CD synchronization completed",
			"application", synchronizer.Spec.Application,
			"revision", requestedRevision,
		)

		return ctrl.Result{}, nil
	}

	/*
	 * Argo CD is currently processing the requested revision.
	 */
	if argoStatus.OperationRevision == requestedRevision &&
		argoStatus.OperationPhase == "Running" {
		synchronizer.Status.Phase = "Synchronizing"
		synchronizer.Status.LastAttemptedRevision = requestedRevision

		if argoStatus.Message != "" {
			synchronizer.Status.Message = argoStatus.Message
		} else {
			synchronizer.Status.Message = fmt.Sprintf(
				"Synchronizing application %q to revision %q",
				synchronizer.Spec.Application,
				requestedRevision,
			)
		}

		if err := r.Status().Update(ctx, &synchronizer); err != nil {
			return ctrl.Result{}, err
		}

		return ctrl.Result{
			RequeueAfter: gitOpsSyncRequeueAfter,
		}, nil
	}

	/*
	 * Argo CD attempted the requested revision but failed.
	 */
	if argoStatus.OperationRevision == requestedRevision &&
		(argoStatus.OperationPhase == "Failed" ||
			argoStatus.OperationPhase == "Error") {
		synchronizer.Status.Phase = "Failed"
		synchronizer.Status.LastAttemptedRevision = requestedRevision

		if argoStatus.Message != "" {
			synchronizer.Status.Message = argoStatus.Message
		} else {
			synchronizer.Status.Message = fmt.Sprintf(
				"Synchronization of application %q to revision %q failed",
				synchronizer.Spec.Application,
				requestedRevision,
			)
		}

		if err := r.Status().Update(ctx, &synchronizer); err != nil {
			return ctrl.Result{}, err
		}

		return ctrl.Result{}, nil
	}

	/*
	 * No Argo CD operation currently corresponds to the requested revision.
	 * Ask Argo CD to start one.
	 */
	if err := r.ArgoCD.RequestSync(
		ctx,
		synchronizer.Spec.Application,
		requestedRevision,
	); err != nil {
		synchronizer.Status.Phase = "Failed"
		synchronizer.Status.LastAttemptedRevision = requestedRevision
		synchronizer.Status.Message = fmt.Sprintf(
			"Unable to request Argo CD synchronization: %v",
			err,
		)

		if updateErr := r.Status().Update(
			ctx,
			&synchronizer,
		); updateErr != nil {
			return ctrl.Result{}, updateErr
		}

		return ctrl.Result{}, err
	}

	synchronizer.Status.Phase = "Synchronizing"
	synchronizer.Status.LastAttemptedRevision = requestedRevision
	synchronizer.Status.Message = fmt.Sprintf(
		"Synchronization of application %q to revision %q requested",
		synchronizer.Spec.Application,
		requestedRevision,
	)

	if err := r.Status().Update(ctx, &synchronizer); err != nil {
		return ctrl.Result{}, err
	}

	logger.Info(
		"Argo CD synchronization requested",
		"application", synchronizer.Spec.Application,
		"revision", requestedRevision,
	)

	return ctrl.Result{
		RequeueAfter: gitOpsSyncRequeueAfter,
	}, nil
}

func (r *ArmoniKGitopsSynchronizerReconciler) SetupWithManager(
	mgr ctrl.Manager,
) error {
	return ctrl.NewControllerManagedBy(mgr).
		For(&platformv1alpha1.ArmoniKGitopsSynchronizer{}).
		Named("armonikgitopssynchronizer").
		Complete(r)
}
