package controller

import (
	"context"
	"fmt"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	ctrl "sigs.k8s.io/controller-runtime"

	platformv1alpha1 "github.com/RonaldLePape/idp-controller/api/v1alpha1"
)

type fakeArgoCDClient struct {
	status ArgoCDApplicationStatus

	getStatusErr     error
	requestSyncErr   error
	getStatusCalls   int
	requestSyncCalls int

	application string
	revision    string
}

func (f *fakeArgoCDClient) GetStatus(
	_ context.Context,
	application string,
) (ArgoCDApplicationStatus, error) {
	f.getStatusCalls++
	f.application = application

	return f.status, f.getStatusErr
}

func (f *fakeArgoCDClient) RequestSync(
	_ context.Context,
	application string,
	revision string,
) error {
	f.requestSyncCalls++
	f.application = application
	f.revision = revision

	return f.requestSyncErr
}

var _ = Describe("ArmoniKGitopsSynchronizer Controller", func() {
	ctx := context.Background()

	AfterEach(func() {
		var synchronizers platformv1alpha1.ArmoniKGitopsSynchronizerList

		Expect(
			k8sClient.List(ctx, &synchronizers),
		).To(Succeed())

		for i := range synchronizers.Items {
			Expect(
				k8sClient.Delete(ctx, &synchronizers.Items[i]),
			).To(Succeed())
		}
	})

	It("should publish a successfully synchronized revision as observed", func() {
		namespacedName := types.NamespacedName{
			Name: "gitops-sync-success",
		}

		synchronizer := &platformv1alpha1.ArmoniKGitopsSynchronizer{
			ObjectMeta: metav1.ObjectMeta{
				Name: namespacedName.Name,
			},
			Spec: platformv1alpha1.ArmoniKGitopsSynchronizerSpec{
				Application:       "armonik",
				RequestedRevision: "abc123",
				RequestID:         "request-001",
			},
		}

		Expect(
			k8sClient.Create(ctx, synchronizer),
		).To(Succeed())

		argocd := &fakeArgoCDClient{
			status: ArgoCDApplicationStatus{
				OperationPhase:    "Succeeded",
				OperationRevision: "abc123",
				SyncRevision:      "abc123",
				Message:           "successfully synced",
			},
		}

		reconciler := &ArmoniKGitopsSynchronizerReconciler{
			Client: k8sClient,
			ArgoCD: argocd,
		}

		_, err := reconciler.Reconcile(
			ctx,
			ctrl.Request{
				NamespacedName: namespacedName,
			},
		)
		Expect(err).NotTo(HaveOccurred())

		Expect(argocd.getStatusCalls).To(Equal(1))
		Expect(argocd.requestSyncCalls).To(Equal(0))

		observed := &platformv1alpha1.ArmoniKGitopsSynchronizer{}

		Expect(
			k8sClient.Get(ctx, namespacedName, observed),
		).To(Succeed())

		Expect(observed.Status.Phase).To(Equal("Synced"))
		Expect(
			observed.Status.LastAttemptedRevision,
		).To(Equal("abc123"))
		Expect(
			observed.Status.ObservedRevision,
		).To(Equal("abc123"))
		Expect(observed.Status.LastSyncTime).NotTo(BeNil())
	})

	It("should do nothing when the requested revision is already observed", func() {
		namespacedName := types.NamespacedName{
			Name: "gitops-sync-already-observed",
		}

		synchronizer := &platformv1alpha1.ArmoniKGitopsSynchronizer{
			ObjectMeta: metav1.ObjectMeta{
				Name: namespacedName.Name,
			},
			Spec: platformv1alpha1.ArmoniKGitopsSynchronizerSpec{
				Application:       "armonik",
				RequestedRevision: "abc123",
			},
		}

		Expect(
			k8sClient.Create(ctx, synchronizer),
		).To(Succeed())

		synchronizer.Status.ObservedRevision = "abc123"
		synchronizer.Status.LastAttemptedRevision = "abc123"
		synchronizer.Status.Phase = "Synced"

		Expect(
			k8sClient.Status().Update(ctx, synchronizer),
		).To(Succeed())

		resourceVersion := synchronizer.ResourceVersion

		argocd := &fakeArgoCDClient{}

		reconciler := &ArmoniKGitopsSynchronizerReconciler{
			Client: k8sClient,
			ArgoCD: argocd,
		}

		_, err := reconciler.Reconcile(
			ctx,
			ctrl.Request{
				NamespacedName: namespacedName,
			},
		)
		Expect(err).NotTo(HaveOccurred())

		Expect(argocd.getStatusCalls).To(Equal(0))
		Expect(argocd.requestSyncCalls).To(Equal(0))

		observed := &platformv1alpha1.ArmoniKGitopsSynchronizer{}

		Expect(
			k8sClient.Get(ctx, namespacedName, observed),
		).To(Succeed())

		Expect(observed.Status.Phase).To(Equal("Synced"))
		Expect(
			observed.Status.ObservedRevision,
		).To(Equal("abc123"))
		Expect(
			observed.ResourceVersion,
		).To(Equal(resourceVersion))
	})

	It("should request synchronization when Argo CD is not processing the requested revision", func() {
		namespacedName := types.NamespacedName{
			Name: "gitops-sync-request",
		}

		synchronizer := &platformv1alpha1.ArmoniKGitopsSynchronizer{
			ObjectMeta: metav1.ObjectMeta{
				Name: namespacedName.Name,
			},
			Spec: platformv1alpha1.ArmoniKGitopsSynchronizerSpec{
				Application:       "armonik",
				RequestedRevision: "def456",
				RequestID:         "request-002",
			},
		}

		Expect(
			k8sClient.Create(ctx, synchronizer),
		).To(Succeed())

		synchronizer.Status.ObservedRevision = "abc123"
		synchronizer.Status.LastAttemptedRevision = "abc123"
		synchronizer.Status.Phase = "Synced"

		Expect(
			k8sClient.Status().Update(ctx, synchronizer),
		).To(Succeed())

		argocd := &fakeArgoCDClient{
			status: ArgoCDApplicationStatus{
				OperationPhase:    "Succeeded",
				OperationRevision: "abc123",
				SyncRevision:      "abc123",
			},
		}

		reconciler := &ArmoniKGitopsSynchronizerReconciler{
			Client: k8sClient,
			ArgoCD: argocd,
		}

		result, err := reconciler.Reconcile(
			ctx,
			ctrl.Request{
				NamespacedName: namespacedName,
			},
		)
		Expect(err).NotTo(HaveOccurred())

		Expect(argocd.getStatusCalls).To(Equal(1))
		Expect(argocd.requestSyncCalls).To(Equal(1))
		Expect(argocd.application).To(Equal("armonik"))
		Expect(argocd.revision).To(Equal("def456"))
		Expect(result.RequeueAfter).To(Equal(gitOpsSyncRequeueAfter))

		observed := &platformv1alpha1.ArmoniKGitopsSynchronizer{}

		Expect(
			k8sClient.Get(ctx, namespacedName, observed),
		).To(Succeed())

		Expect(observed.Status.Phase).To(Equal("Synchronizing"))
		Expect(
			observed.Status.LastAttemptedRevision,
		).To(Equal("def456"))

		/*
		 * The previous successful revision must remain observed.
		 */
		Expect(
			observed.Status.ObservedRevision,
		).To(Equal("abc123"))
	})

	It("should keep synchronizing while Argo CD is processing the requested revision", func() {
		namespacedName := types.NamespacedName{
			Name: "gitops-sync-running",
		}

		synchronizer := &platformv1alpha1.ArmoniKGitopsSynchronizer{
			ObjectMeta: metav1.ObjectMeta{
				Name: namespacedName.Name,
			},
			Spec: platformv1alpha1.ArmoniKGitopsSynchronizerSpec{
				Application:       "armonik",
				RequestedRevision: "def456",
			},
		}

		Expect(
			k8sClient.Create(ctx, synchronizer),
		).To(Succeed())

		argocd := &fakeArgoCDClient{
			status: ArgoCDApplicationStatus{
				OperationPhase:    "Running",
				OperationRevision: "def456",
				SyncRevision:      "abc123",
				Message:           "sync running",
			},
		}

		reconciler := &ArmoniKGitopsSynchronizerReconciler{
			Client: k8sClient,
			ArgoCD: argocd,
		}

		result, err := reconciler.Reconcile(
			ctx,
			ctrl.Request{
				NamespacedName: namespacedName,
			},
		)
		Expect(err).NotTo(HaveOccurred())

		Expect(argocd.getStatusCalls).To(Equal(1))
		Expect(argocd.requestSyncCalls).To(Equal(0))
		Expect(result.RequeueAfter).To(Equal(gitOpsSyncRequeueAfter))

		observed := &platformv1alpha1.ArmoniKGitopsSynchronizer{}

		Expect(
			k8sClient.Get(ctx, namespacedName, observed),
		).To(Succeed())

		Expect(observed.Status.Phase).To(Equal("Synchronizing"))
		Expect(
			observed.Status.LastAttemptedRevision,
		).To(Equal("def456"))
		Expect(
			observed.Status.ObservedRevision,
		).To(BeEmpty())
	})

	It("should preserve the previous observed revision when Argo CD reports failure", func() {
		namespacedName := types.NamespacedName{
			Name: "gitops-sync-failure",
		}

		synchronizer := &platformv1alpha1.ArmoniKGitopsSynchronizer{
			ObjectMeta: metav1.ObjectMeta{
				Name: namespacedName.Name,
			},
			Spec: platformv1alpha1.ArmoniKGitopsSynchronizerSpec{
				Application:       "armonik",
				RequestedRevision: "def456",
			},
		}

		Expect(
			k8sClient.Create(ctx, synchronizer),
		).To(Succeed())

		synchronizer.Status.ObservedRevision = "abc123"
		synchronizer.Status.LastAttemptedRevision = "abc123"
		synchronizer.Status.Phase = "Synced"

		Expect(
			k8sClient.Status().Update(ctx, synchronizer),
		).To(Succeed())

		argocd := &fakeArgoCDClient{
			status: ArgoCDApplicationStatus{
				OperationPhase:    "Failed",
				OperationRevision: "def456",
				SyncRevision:      "abc123",
				Message:           "sync failed",
			},
		}

		reconciler := &ArmoniKGitopsSynchronizerReconciler{
			Client: k8sClient,
			ArgoCD: argocd,
		}

		_, err := reconciler.Reconcile(
			ctx,
			ctrl.Request{
				NamespacedName: namespacedName,
			},
		)
		Expect(err).NotTo(HaveOccurred())

		Expect(argocd.getStatusCalls).To(Equal(1))
		Expect(argocd.requestSyncCalls).To(Equal(0))

		observed := &platformv1alpha1.ArmoniKGitopsSynchronizer{}

		Expect(
			k8sClient.Get(ctx, namespacedName, observed),
		).To(Succeed())

		Expect(observed.Status.Phase).To(Equal("Failed"))
		Expect(
			observed.Status.LastAttemptedRevision,
		).To(Equal("def456"))
		Expect(
			observed.Status.ObservedRevision,
		).To(Equal("abc123"))
	})

	It("should report an error when requesting synchronization fails", func() {
		namespacedName := types.NamespacedName{
			Name: "gitops-sync-request-failure",
		}

		synchronizer := &platformv1alpha1.ArmoniKGitopsSynchronizer{
			ObjectMeta: metav1.ObjectMeta{
				Name: namespacedName.Name,
			},
			Spec: platformv1alpha1.ArmoniKGitopsSynchronizerSpec{
				Application:       "armonik",
				RequestedRevision: "def456",
			},
		}

		Expect(
			k8sClient.Create(ctx, synchronizer),
		).To(Succeed())

		argocd := &fakeArgoCDClient{
			requestSyncErr: fmt.Errorf("Argo CD unavailable"),
		}

		reconciler := &ArmoniKGitopsSynchronizerReconciler{
			Client: k8sClient,
			ArgoCD: argocd,
		}

		_, err := reconciler.Reconcile(
			ctx,
			ctrl.Request{
				NamespacedName: namespacedName,
			},
		)
		Expect(err).To(HaveOccurred())

		Expect(argocd.getStatusCalls).To(Equal(1))
		Expect(argocd.requestSyncCalls).To(Equal(1))

		observed := &platformv1alpha1.ArmoniKGitopsSynchronizer{}

		Expect(
			k8sClient.Get(ctx, namespacedName, observed),
		).To(Succeed())

		Expect(observed.Status.Phase).To(Equal("Failed"))
		Expect(
			observed.Status.LastAttemptedRevision,
		).To(Equal("def456"))
		Expect(
			observed.Status.ObservedRevision,
		).To(BeEmpty())
	})
})
