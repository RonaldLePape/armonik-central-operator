package controller

import (
	"context"
	"fmt"
	"testing"

	platformv1alpha1 "github.com/RonaldLePape/idp-controller/api/v1alpha1"
	corev1 "k8s.io/api/core/v1"
	apiMeta "k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
)

type noMatchListClient struct {
	client.Client
}

func (c *noMatchListClient) List(
	ctx context.Context,
	list client.ObjectList,
	opts ...client.ListOption,
) error {
	return &apiMeta.NoKindMatchError{
		GroupKind: schema.GroupKind{
			Group: "keda.sh",
			Kind:  "ScaledObject",
		},
		SearchedVersions: []string{"v1alpha1"},
	}
}

type failingListClient struct {
	client.Client
}

func (c *failingListClient) List(
	ctx context.Context,
	list client.ObjectList,
	opts ...client.ListOption,
) error {
	return fmt.Errorf("target cluster unavailable")
}

func TestResolveRuntimeRequirementByName(t *testing.T) {
	scheme := runtime.NewScheme()
	if err := corev1.AddToScheme(scheme); err != nil {
		t.Fatal(err)
	}

	target := fake.NewClientBuilder().
		WithScheme(scheme).
		WithObjects(&corev1.ConfigMap{
			ObjectMeta: metav1.ObjectMeta{
				Name:      "deployment-a-config",
				Namespace: "deployment-a",
			},
		}).
		Build()

	requirement := platformv1alpha1.RuntimeRequirement{
		RequirementName: "config",
		APIVersion:      "v1",
		Kind:            "ConfigMap",
		Namespace:       "${deploymentNamespace}",
		Match: platformv1alpha1.RuntimeRequirementMatch{
			Name: "${deploymentName}-config",
		},
	}

	items, err := resolveRuntimeRequirement(
		context.Background(),
		target,
		requirement,
		map[string]string{
			"deploymentName":      "deployment-a",
			"deploymentNamespace": "deployment-a",
		},
	)
	if err != nil {
		t.Fatalf("resolveRuntimeRequirement() error = %v", err)
	}

	if len(items) != 1 {
		t.Fatalf("got %d items, want 1", len(items))
	}

	if got := items[0].Object.(*unstructured.Unstructured).GetName(); got != "deployment-a-config" {
		t.Fatalf("got name %q, want %q", got, "deployment-a-config")
	}
}

func TestResolveRuntimeRequirementByLabels(t *testing.T) {
	scheme := runtime.NewScheme()
	if err := corev1.AddToScheme(scheme); err != nil {
		t.Fatal(err)
	}

	target := fake.NewClientBuilder().
		WithScheme(scheme).
		WithObjects(
			&corev1.ConfigMap{
				ObjectMeta: metav1.ObjectMeta{
					Name:      "b",
					Namespace: "runtime",
					Labels:    map[string]string{"part": "compute"},
				},
			},
			&corev1.ConfigMap{
				ObjectMeta: metav1.ObjectMeta{
					Name:      "a",
					Namespace: "runtime",
					Labels:    map[string]string{"part": "compute"},
				},
			},
			&corev1.ConfigMap{
				ObjectMeta: metav1.ObjectMeta{
					Name:      "ignored",
					Namespace: "runtime",
					Labels:    map[string]string{"part": "other"},
				},
			},
		).
		Build()

	requirement := platformv1alpha1.RuntimeRequirement{
		RequirementName: "compute",
		APIVersion:      "v1",
		Kind:            "ConfigMap",
		Namespace:       "runtime",
		Match: platformv1alpha1.RuntimeRequirementMatch{
			Labels: map[string]string{"part": "compute"},
		},
	}

	items, err := resolveRuntimeRequirement(
		context.Background(),
		target,
		requirement,
		nil,
	)
	if err != nil {
		t.Fatalf("resolveRuntimeRequirement() error = %v", err)
	}

	if len(items) != 2 {
		t.Fatalf("got %d items, want 2", len(items))
	}

	if got := items[0].Object.(*unstructured.Unstructured).GetName(); got != "a" {
		t.Fatalf("first item = %q, want a", got)
	}
	if got := items[1].Object.(*unstructured.Unstructured).GetName(); got != "b" {
		t.Fatalf("second item = %q, want b", got)
	}
}

func TestResolveRuntimeRequirementEmptyLabelsListsAll(t *testing.T) {
	scheme := runtime.NewScheme()
	if err := corev1.AddToScheme(scheme); err != nil {
		t.Fatal(err)
	}

	target := fake.NewClientBuilder().
		WithScheme(scheme).
		WithObjects(
			&corev1.ConfigMap{
				ObjectMeta: metav1.ObjectMeta{Name: "a", Namespace: "runtime"},
			},
			&corev1.ConfigMap{
				ObjectMeta: metav1.ObjectMeta{Name: "b", Namespace: "runtime"},
			},
		).
		Build()

	requirement := platformv1alpha1.RuntimeRequirement{
		RequirementName: "all",
		APIVersion:      "v1",
		Kind:            "ConfigMap",
		Namespace:       "runtime",
		Match: platformv1alpha1.RuntimeRequirementMatch{
			Labels: map[string]string{},
		},
	}

	items, err := resolveRuntimeRequirement(context.Background(), target, requirement, nil)
	if err != nil {
		t.Fatalf("resolveRuntimeRequirement() error = %v", err)
	}

	if len(items) != 2 {
		t.Fatalf("got %d items, want 2", len(items))
	}
}

func TestResolveRuntimeRequirementNotFoundIsEmpty(t *testing.T) {
	scheme := runtime.NewScheme()
	if err := corev1.AddToScheme(scheme); err != nil {
		t.Fatal(err)
	}

	target := fake.NewClientBuilder().WithScheme(scheme).Build()

	requirement := platformv1alpha1.RuntimeRequirement{
		RequirementName: "missing",
		APIVersion:      "v1",
		Kind:            "ConfigMap",
		Namespace:       "runtime",
		Match: platformv1alpha1.RuntimeRequirementMatch{
			Name: "does-not-exist",
		},
	}

	items, err := resolveRuntimeRequirement(context.Background(), target, requirement, nil)
	if err != nil {
		t.Fatalf("resolveRuntimeRequirement() error = %v", err)
	}

	if len(items) != 0 {
		t.Fatalf("got %d items, want 0", len(items))
	}
}

func TestRenderRuntimeRequirementMissingParameter(t *testing.T) {
	requirement := platformv1alpha1.RuntimeRequirement{
		RequirementName: "config",
		APIVersion:      "v1",
		Kind:            "ConfigMap",
		Namespace:       "${deploymentNamespace}",
		Match: platformv1alpha1.RuntimeRequirementMatch{
			Name: "${deploymentName}-config",
		},
	}

	_, err := renderRuntimeRequirement(
		requirement,
		map[string]string{
			"deploymentNamespace": "runtime",
		},
	)

	if err == nil {
		t.Fatal("renderRuntimeRequirement() error = nil, want missing parameter error")
	}
}

func TestResolveRuntimeRequirements(t *testing.T) {
	scheme := runtime.NewScheme()
	if err := corev1.AddToScheme(scheme); err != nil {
		t.Fatal(err)
	}

	target := fake.NewClientBuilder().
		WithScheme(scheme).
		WithObjects(
			&corev1.ConfigMap{
				ObjectMeta: metav1.ObjectMeta{
					Name:      "deployment-a-config",
					Namespace: "deployment-a",
				},
			},
			&corev1.ConfigMap{
				ObjectMeta: metav1.ObjectMeta{
					Name:      "worker-a",
					Namespace: "deployment-a",
					Labels:    map[string]string{"part": "compute"},
				},
			},
			&corev1.ConfigMap{
				ObjectMeta: metav1.ObjectMeta{
					Name:      "worker-b",
					Namespace: "deployment-a",
					Labels:    map[string]string{"part": "compute"},
				},
			},
		).
		Build()

	requirements := []platformv1alpha1.RuntimeRequirement{
		{
			RequirementName: "config",
			APIVersion:      "v1",
			Kind:            "ConfigMap",
			Namespace:       "${deploymentNamespace}",
			Match: platformv1alpha1.RuntimeRequirementMatch{
				Name: "${deploymentName}-config",
			},
		},
		{
			RequirementName: "compute",
			APIVersion:      "v1",
			Kind:            "ConfigMap",
			Namespace:       "${deploymentNamespace}",
			Match: platformv1alpha1.RuntimeRequirementMatch{
				Labels: map[string]string{"part": "compute"},
			},
		},
		{
			RequirementName: "missing",
			APIVersion:      "v1",
			Kind:            "ConfigMap",
			Namespace:       "${deploymentNamespace}",
			Match: platformv1alpha1.RuntimeRequirementMatch{
				Name: "not-there",
			},
		},
	}

	resources, err := resolveRuntimeRequirements(
		context.Background(),
		target,
		requirements,
		map[string]string{
			"deploymentName":      "deployment-a",
			"deploymentNamespace": "deployment-a",
		},
	)
	if err != nil {
		t.Fatalf("resolveRuntimeRequirements() error = %v", err)
	}

	if got := len(resources["config"].Items); got != 1 {
		t.Fatalf("config items = %d, want 1", got)
	}

	if got := len(resources["compute"].Items); got != 2 {
		t.Fatalf("compute items = %d, want 2", got)
	}

	if got := len(resources["missing"].Items); got != 0 {
		t.Fatalf("missing items = %d, want 0", got)
	}
}

func TestResolveRuntimeRequirementUnknownKindIsEmpty(t *testing.T) {
	scheme := runtime.NewScheme()
	if err := corev1.AddToScheme(scheme); err != nil {
		t.Fatal(err)
	}

	baseClient := fake.NewClientBuilder().
		WithScheme(scheme).
		Build()

	target := &noMatchListClient{
		Client: baseClient,
	}

	requirement := platformv1alpha1.RuntimeRequirement{
		RequirementName: "compute-scaledobjects",
		APIVersion:      "keda.sh/v1alpha1",
		Kind:            "ScaledObject",
		Namespace:       "runtime",
		Match: platformv1alpha1.RuntimeRequirementMatch{
			Labels: map[string]string{
				"app.kubernetes.io/part-of": "compute-plane",
			},
		},
	}

	items, err := resolveRuntimeRequirement(
		context.Background(),
		target,
		requirement,
		nil,
	)
	if err != nil {
		t.Fatalf("resolveRuntimeRequirement() error = %v, want nil", err)
	}

	if len(items) != 0 {
		t.Fatalf("got %d items, want 0", len(items))
	}
}

func TestResolveRuntimeRequirementListErrorIsReturned(t *testing.T) {
	scheme := runtime.NewScheme()
	if err := corev1.AddToScheme(scheme); err != nil {
		t.Fatal(err)
	}

	baseClient := fake.NewClientBuilder().
		WithScheme(scheme).
		Build()

	target := &failingListClient{
		Client: baseClient,
	}

	requirement := platformv1alpha1.RuntimeRequirement{
		RequirementName: "compute",
		APIVersion:      "apps/v1",
		Kind:            "Deployment",
		Namespace:       "runtime",
		Match: platformv1alpha1.RuntimeRequirementMatch{
			Labels: map[string]string{
				"app.kubernetes.io/part-of": "compute-plane",
			},
		},
	}

	_, err := resolveRuntimeRequirement(
		context.Background(),
		target,
		requirement,
		nil,
	)
	if err == nil {
		t.Fatal("resolveRuntimeRequirement() error = nil, want error")
	}

	want := `list runtime requirement "compute": target cluster unavailable`
	if err.Error() != want {
		t.Fatalf(
			"resolveRuntimeRequirement() error = %q, want %q",
			err.Error(),
			want,
		)
	}
}
