package controller

import (
	"context"
	"errors"
	"strings"
	"testing"

	platformv1alpha1 "github.com/RonaldLePape/idp-controller/api/v1alpha1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
)

type fakeRuntimeObservationEnvironmentClientProvider struct {
	target client.Client

	called          bool
	environmentName string
}

func (p *fakeRuntimeObservationEnvironmentClientProvider) ClientForEnvironment(
	_ context.Context,
	environment *unstructured.Unstructured,
) (client.Client, error) {
	p.called = true
	p.environmentName = environment.GetName()
	return p.target, nil
}

func TestRuntimeObservationReconcilerObservesTargetCluster(t *testing.T) {
	ctx := context.Background()

	scheme := runtime.NewScheme()
	if err := platformv1alpha1.AddToScheme(scheme); err != nil {
		t.Fatal(err)
	}
	if err := corev1.AddToScheme(scheme); err != nil {
		t.Fatal(err)
	}

	observation := &platformv1alpha1.RuntimeObservation{
		TypeMeta: metav1.TypeMeta{
			APIVersion: "platform.ronald.dev/v1alpha1",
			Kind:       "RuntimeObservation",
		},
		ObjectMeta: metav1.ObjectMeta{
			Name: "deployment-a",
		},
		Spec: platformv1alpha1.RuntimeObservationSpec{
			EnvironmentRef: platformv1alpha1.EnvironmentReference{
				Name: "environment-a",
			},
			RequirementsRef: platformv1alpha1.RuntimeRequirementsReference{
				Name: "test-runtime",
			},
			Parameters: map[string]string{
				"deploymentNamespace": "deployment-a",
			},
		},
	}

	requirements := &platformv1alpha1.RuntimeRequirements{
		TypeMeta: metav1.TypeMeta{
			APIVersion: "platform.ronald.dev/v1alpha1",
			Kind:       "RuntimeRequirements",
		},
		ObjectMeta: metav1.ObjectMeta{
			Name: "test-runtime",
		},
		Spec: platformv1alpha1.RuntimeRequirementsSpec{
			Requirements: []platformv1alpha1.RuntimeRequirement{
				{
					RequirementName: "runtime-config",
					APIVersion:      "v1",
					Kind:            "ConfigMap",
					Namespace:       "${deploymentNamespace}",
					Match: platformv1alpha1.RuntimeRequirementMatch{
						Name: "runtime-only",
					},
				},
			},
		},
	}

	environment := &unstructured.Unstructured{
		Object: map[string]any{
			"apiVersion": "platform.ronald.dev/v1alpha1",
			"kind":       "ArmoniKEnvironment",
			"metadata": map[string]any{
				"name": "environment-a",
			},
			"spec": map[string]any{
				"target": map[string]any{
					"provider": "local",
				},
			},
		},
	}

	// Management cluster contains the observation recipe and environment,
	// but deliberately does NOT contain the runtime-only ConfigMap.
	managementClient := fake.NewClientBuilder().
		WithScheme(scheme).
		WithStatusSubresource(&platformv1alpha1.RuntimeObservation{}).
		WithObjects(
			observation,
			requirements,
			environment,
		).
		Build()

	// Target cluster contains the resource we want to observe.
	targetClient := fake.NewClientBuilder().
		WithScheme(scheme).
		WithObjects(
			&corev1.ConfigMap{
				ObjectMeta: metav1.ObjectMeta{
					Name:      "runtime-only",
					Namespace: "deployment-a",
				},
				Data: map[string]string{
					"origin": "target-cluster",
				},
			},
		).
		Build()

	provider := &fakeRuntimeObservationEnvironmentClientProvider{
		target: targetClient,
	}

	reconciler := &RuntimeObservationReconciler{
		Client:                    managementClient,
		EnvironmentClientProvider: provider,
	}

	result, err := reconciler.Reconcile(
		ctx,
		ctrl.Request{
			NamespacedName: types.NamespacedName{
				Name: "deployment-a",
			},
		},
	)
	if err != nil {
		t.Fatalf("Reconcile() error = %v", err)
	}

	if result.RequeueAfter != runtimeObservationStableRequeueAfter {
		t.Fatalf(
			"Reconcile() RequeueAfter = %v, want %v",
			result.RequeueAfter,
			runtimeObservationStableRequeueAfter,
		)
	}

	if !provider.called {
		t.Fatal("EnvironmentClientProvider.ClientForEnvironment() was not called")
	}

	if provider.environmentName != "environment-a" {
		t.Fatalf(
			"provider environment = %q, want %q",
			provider.environmentName,
			"environment-a",
		)
	}

	got := &platformv1alpha1.RuntimeObservation{}
	if err := managementClient.Get(
		ctx,
		types.NamespacedName{Name: "deployment-a"},
		got,
	); err != nil {
		t.Fatalf("get reconciled RuntimeObservation: %v", err)
	}

	resourceList, ok := got.Status.Resources["runtime-config"]
	if !ok {
		t.Fatal(`status.resources["runtime-config"] is missing`)
	}

	if len(resourceList.Items) != 1 {
		t.Fatalf(
			`status.resources["runtime-config"].items = %d, want 1`,
			len(resourceList.Items),
		)
	}

	raw := resourceList.Items[0]

	resource := &unstructured.Unstructured{}
	if raw.Object != nil {
		var ok bool
		resource, ok = raw.Object.(*unstructured.Unstructured)
		if !ok {
			t.Fatalf(
				"observed resource type = %T, want *unstructured.Unstructured",
				raw.Object,
			)
		}
	} else {
		if len(raw.Raw) == 0 {
			t.Fatal("observed RawExtension contains neither Object nor Raw")
		}

		if err := resource.UnmarshalJSON(raw.Raw); err != nil {
			t.Fatalf("decode observed RawExtension: %v", err)
		}
	}

	if resource.GetName() != "runtime-only" {
		t.Fatalf(
			"observed resource name = %q, want %q",
			resource.GetName(),
			"runtime-only",
		)
	}

	origin, found, err := unstructured.NestedString(
		resource.Object,
		"data",
		"origin",
	)
	if err != nil {
		t.Fatalf("read observed ConfigMap data.origin: %v", err)
	}
	if !found || origin != "target-cluster" {
		t.Fatalf(
			"observed data.origin = %q, found=%v; want target-cluster",
			origin,
			found,
		)
	}

	ready := findRuntimeObservationCondition(got.Status.Conditions, "Ready")
	if ready == nil {
		t.Fatal("Ready condition is missing")
	}
	if ready.Status != metav1.ConditionTrue {
		t.Fatalf("Ready status = %q, want True", ready.Status)
	}
	if ready.Reason != "ObservationSucceeded" {
		t.Fatalf(
			"Ready reason = %q, want ObservationSucceeded",
			ready.Reason,
		)
	}
}

type failingRuntimeObservationEnvironmentClientProvider struct {
	err error
}

func (p *failingRuntimeObservationEnvironmentClientProvider) ClientForEnvironment(
	_ context.Context,
	_ *unstructured.Unstructured,
) (client.Client, error) {
	return nil, p.err
}

func TestRuntimeObservationReconcilerReportsTargetClientFailure(t *testing.T) {
	ctx := context.Background()

	scheme := runtime.NewScheme()
	if err := platformv1alpha1.AddToScheme(scheme); err != nil {
		t.Fatal(err)
	}

	observation := &platformv1alpha1.RuntimeObservation{
		ObjectMeta: metav1.ObjectMeta{
			Name: "deployment-a",
		},
		Spec: platformv1alpha1.RuntimeObservationSpec{
			EnvironmentRef: platformv1alpha1.EnvironmentReference{
				Name: "environment-a",
			},
			RequirementsRef: platformv1alpha1.RuntimeRequirementsReference{
				Name: "test-runtime",
			},
		},
	}

	requirements := &platformv1alpha1.RuntimeRequirements{
		ObjectMeta: metav1.ObjectMeta{
			Name: "test-runtime",
		},
	}

	environment := &unstructured.Unstructured{
		Object: map[string]any{
			"apiVersion": "platform.ronald.dev/v1alpha1",
			"kind":       "ArmoniKEnvironment",
			"metadata": map[string]any{
				"name": "environment-a",
			},
		},
	}

	managementClient := fake.NewClientBuilder().
		WithScheme(scheme).
		WithStatusSubresource(&platformv1alpha1.RuntimeObservation{}).
		WithObjects(
			observation,
			requirements,
			environment,
		).
		Build()

	reconciler := &RuntimeObservationReconciler{
		Client: managementClient,
		EnvironmentClientProvider: &failingRuntimeObservationEnvironmentClientProvider{
			err: errors.New("EKS unavailable"),
		},
	}

	_, err := reconciler.Reconcile(
		ctx,
		ctrl.Request{
			NamespacedName: types.NamespacedName{
				Name: "deployment-a",
			},
		},
	)
	if err == nil {
		t.Fatal("Reconcile() error = nil, want target client error")
	}

	got := &platformv1alpha1.RuntimeObservation{}
	if err := managementClient.Get(
		ctx,
		types.NamespacedName{Name: "deployment-a"},
		got,
	); err != nil {
		t.Fatalf("get reconciled RuntimeObservation: %v", err)
	}

	ready := findRuntimeObservationCondition(got.Status.Conditions, "Ready")
	if ready == nil {
		t.Fatal("Ready condition is missing")
	}

	if ready.Status != metav1.ConditionFalse {
		t.Fatalf("Ready status = %q, want False", ready.Status)
	}

	if ready.Reason != "TargetClientFailed" {
		t.Fatalf(
			"Ready reason = %q, want TargetClientFailed",
			ready.Reason,
		)
	}

	if ready.Message == "" {
		t.Fatal("Ready message is empty")
	}

	if !strings.Contains(ready.Message, "EKS unavailable") {
		t.Fatalf(
			"Ready message = %q, want it to contain %q",
			ready.Message,
			"EKS unavailable",
		)
	}
}

func TestRuntimeObservationReconcilerRequeuesQuicklyWhenNoResourcesAreObserved(t *testing.T) {
	ctx := context.Background()

	scheme := runtime.NewScheme()
	if err := platformv1alpha1.AddToScheme(scheme); err != nil {
		t.Fatal(err)
	}
	if err := corev1.AddToScheme(scheme); err != nil {
		t.Fatal(err)
	}

	observation := &platformv1alpha1.RuntimeObservation{
		TypeMeta: metav1.TypeMeta{
			APIVersion: "platform.ronald.dev/v1alpha1",
			Kind:       "RuntimeObservation",
		},
		ObjectMeta: metav1.ObjectMeta{
			Name: "deployment-a",
		},
		Spec: platformv1alpha1.RuntimeObservationSpec{
			EnvironmentRef: platformv1alpha1.EnvironmentReference{
				Name: "environment-a",
			},
			RequirementsRef: platformv1alpha1.RuntimeRequirementsReference{
				Name: "test-runtime",
			},
			Parameters: map[string]string{
				"deploymentNamespace": "deployment-a",
			},
		},
	}

	requirements := &platformv1alpha1.RuntimeRequirements{
		TypeMeta: metav1.TypeMeta{
			APIVersion: "platform.ronald.dev/v1alpha1",
			Kind:       "RuntimeRequirements",
		},
		ObjectMeta: metav1.ObjectMeta{
			Name: "test-runtime",
		},
		Spec: platformv1alpha1.RuntimeRequirementsSpec{
			Requirements: []platformv1alpha1.RuntimeRequirement{
				{
					RequirementName: "runtime-config",
					APIVersion:      "v1",
					Kind:            "ConfigMap",
					Namespace:       "${deploymentNamespace}",
					Match: platformv1alpha1.RuntimeRequirementMatch{
						Name: "runtime-only",
					},
				},
			},
		},
	}

	environment := &unstructured.Unstructured{
		Object: map[string]any{
			"apiVersion": "platform.ronald.dev/v1alpha1",
			"kind":       "ArmoniKEnvironment",
			"metadata": map[string]any{
				"name": "environment-a",
			},
		},
	}

	managementClient := fake.NewClientBuilder().
		WithScheme(scheme).
		WithStatusSubresource(&platformv1alpha1.RuntimeObservation{}).
		WithObjects(
			observation,
			requirements,
			environment,
		).
		Build()

	targetClient := fake.NewClientBuilder().
		WithScheme(scheme).
		Build()

	provider := &fakeRuntimeObservationEnvironmentClientProvider{
		target: targetClient,
	}

	reconciler := &RuntimeObservationReconciler{
		Client:                    managementClient,
		EnvironmentClientProvider: provider,
	}

	result, err := reconciler.Reconcile(
		ctx,
		ctrl.Request{
			NamespacedName: types.NamespacedName{
				Name: "deployment-a",
			},
		},
	)
	if err != nil {
		t.Fatalf("Reconcile() error = %v", err)
	}

	if result.RequeueAfter != runtimeObservationBootstrapRequeueAfter {
		t.Fatalf(
			"Reconcile() RequeueAfter = %v, want %v",
			result.RequeueAfter,
			runtimeObservationBootstrapRequeueAfter,
		)
	}

	got := &platformv1alpha1.RuntimeObservation{}
	if err := managementClient.Get(
		ctx,
		types.NamespacedName{Name: "deployment-a"},
		got,
	); err != nil {
		t.Fatalf("get reconciled RuntimeObservation: %v", err)
	}

	resourceList, ok := got.Status.Resources["runtime-config"]
	if !ok {
		t.Fatal(`status.resources["runtime-config"] is missing`)
	}

	if len(resourceList.Items) != 0 {
		t.Fatalf(
			`status.resources["runtime-config"].items = %d, want 0`,
			len(resourceList.Items),
		)
	}

	ready := findRuntimeObservationCondition(got.Status.Conditions, "Ready")
	if ready == nil {
		t.Fatal("Ready condition is missing")
	}
	if ready.Status != metav1.ConditionTrue {
		t.Fatalf("Ready status = %q, want True", ready.Status)
	}
}

func findRuntimeObservationCondition(
	conditions []metav1.Condition,
	conditionType string,
) *metav1.Condition {
	for i := range conditions {
		if conditions[i].Type == conditionType {
			return &conditions[i]
		}
	}
	return nil
}
