package controller

import (
	"context"
	"fmt"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

var argoCDApplicationGVK = schema.GroupVersionKind{
	Group:   "argoproj.io",
	Version: "v1alpha1",
	Kind:    "Application",
}

type ArgoCDKubernetesClient struct {
	Client    client.Client
	Namespace string
}

func NewArgoCDKubernetesClient(
	k8sClient client.Client,
	namespace string,
) *ArgoCDKubernetesClient {
	return &ArgoCDKubernetesClient{
		Client:    k8sClient,
		Namespace: namespace,
	}
}

func (c *ArgoCDKubernetesClient) RequestSync(
	ctx context.Context,
	application string,
	revision string,
) error {
	app := &unstructured.Unstructured{}
	app.SetGroupVersionKind(argoCDApplicationGVK)

	if err := c.Client.Get(
		ctx,
		types.NamespacedName{
			Name:      application,
			Namespace: c.Namespace,
		},
		app,
	); err != nil {
		return fmt.Errorf(
			"get Argo CD application %q: %w",
			application,
			err,
		)
	}

	original := app.DeepCopy()

	app.Object["operation"] = map[string]interface{}{
		"sync": map[string]interface{}{
			"revision": revision,
		},
	}

	if err := c.Client.Patch(
		ctx,
		app,
		client.MergeFrom(original),
	); err != nil {
		return fmt.Errorf(
			"request synchronization of Argo CD application %q to revision %q: %w",
			application,
			revision,
			err,
		)
	}

	return nil
}

func (c *ArgoCDKubernetesClient) GetStatus(
	ctx context.Context,
	application string,
) (ArgoCDApplicationStatus, error) {
	app := &unstructured.Unstructured{}
	app.SetGroupVersionKind(argoCDApplicationGVK)

	if err := c.Client.Get(
		ctx,
		types.NamespacedName{
			Name:      application,
			Namespace: c.Namespace,
		},
		app,
	); err != nil {
		return ArgoCDApplicationStatus{}, fmt.Errorf(
			"get Argo CD application %q: %w",
			application,
			err,
		)
	}

	operationPhase, _, err := unstructured.NestedString(
		app.Object,
		"status",
		"operationState",
		"phase",
	)
	if err != nil {
		return ArgoCDApplicationStatus{}, err
	}

	operationRevision, _, err := unstructured.NestedString(
		app.Object,
		"status",
		"operationState",
		"operation",
		"sync",
		"revision",
	)
	if err != nil {
		return ArgoCDApplicationStatus{}, err
	}

	syncRevision, _, err := unstructured.NestedString(
		app.Object,
		"status",
		"sync",
		"revision",
	)
	if err != nil {
		return ArgoCDApplicationStatus{}, err
	}

	message, _, err := unstructured.NestedString(
		app.Object,
		"status",
		"operationState",
		"message",
	)
	if err != nil {
		return ArgoCDApplicationStatus{}, err
	}

	return ArgoCDApplicationStatus{
		OperationPhase:    operationPhase,
		OperationRevision: operationRevision,
		SyncRevision:      syncRevision,
		Message:           message,
	}, nil
}
