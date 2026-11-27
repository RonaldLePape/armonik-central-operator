package controller

import (
	"context"
	"fmt"
	"regexp"
	"sort"

	platformv1alpha1 "github.com/RonaldLePape/idp-controller/api/v1alpha1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	apiMeta "k8s.io/apimachinery/pkg/api/meta"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

var runtimeParameterPattern = regexp.MustCompile(`\$\{([A-Za-z_][A-Za-z0-9_]*)\}`)

type resolvedRuntimeRequirement struct {
	APIVersion string
	Kind       string
	Namespace  string
	Name       string
	Labels     map[string]string
}

func renderRuntimeValue(value string, parameters map[string]string) (string, error) {
	var renderErr error

	rendered := runtimeParameterPattern.ReplaceAllStringFunc(value, func(match string) string {
		if renderErr != nil {
			return match
		}

		parts := runtimeParameterPattern.FindStringSubmatch(match)
		name := parts[1]

		value, ok := parameters[name]
		if !ok {
			renderErr = fmt.Errorf("runtime parameter %q is not defined", name)
			return match
		}

		return value
	})

	if renderErr != nil {
		return "", renderErr
	}

	return rendered, nil
}

func renderRuntimeRequirement(
	requirement platformv1alpha1.RuntimeRequirement,
	parameters map[string]string,
) (resolvedRuntimeRequirement, error) {
	namespace, err := renderRuntimeValue(requirement.Namespace, parameters)
	if err != nil {
		return resolvedRuntimeRequirement{}, fmt.Errorf(
			"render namespace for requirement %q: %w",
			requirement.RequirementName,
			err,
		)
	}

	name, err := renderRuntimeValue(requirement.Match.Name, parameters)
	if err != nil {
		return resolvedRuntimeRequirement{}, fmt.Errorf(
			"render name for requirement %q: %w",
			requirement.RequirementName,
			err,
		)
	}

	labels := make(map[string]string, len(requirement.Match.Labels))
	for key, value := range requirement.Match.Labels {
		rendered, err := renderRuntimeValue(value, parameters)
		if err != nil {
			return resolvedRuntimeRequirement{}, fmt.Errorf(
				"render label %q for requirement %q: %w",
				key,
				requirement.RequirementName,
				err,
			)
		}
		labels[key] = rendered
	}

	return resolvedRuntimeRequirement{
		APIVersion: requirement.APIVersion,
		Kind:       requirement.Kind,
		Namespace:  namespace,
		Name:       name,
		Labels:     labels,
	}, nil
}

func resolveRuntimeRequirement(
	ctx context.Context,
	target client.Client,
	requirement platformv1alpha1.RuntimeRequirement,
	parameters map[string]string,
) ([]runtime.RawExtension, error) {
	resolved, err := renderRuntimeRequirement(requirement, parameters)
	if err != nil {
		return nil, err
	}

	gv, err := schema.ParseGroupVersion(resolved.APIVersion)
	if err != nil {
		return nil, fmt.Errorf(
			"parse apiVersion for requirement %q: %w",
			requirement.RequirementName,
			err,
		)
	}

	if resolved.Name != "" {
		object := &unstructured.Unstructured{}
		object.SetGroupVersionKind(gv.WithKind(resolved.Kind))

		err := target.Get(
			ctx,
			types.NamespacedName{
				Namespace: resolved.Namespace,
				Name:      resolved.Name,
			},
			object,
		)
		if apierrors.IsNotFound(err) {
			return []runtime.RawExtension{}, nil
		}
		if err != nil {
			return nil, fmt.Errorf(
				"get runtime requirement %q: %w",
				requirement.RequirementName,
				err,
			)
		}

		return []runtime.RawExtension{{Object: object}}, nil
	}

	list := &unstructured.UnstructuredList{}
	list.SetGroupVersionKind(gv.WithKind(resolved.Kind + "List"))

	options := make([]client.ListOption, 0, 2)
	if resolved.Namespace != "" {
		options = append(options, client.InNamespace(resolved.Namespace))
	}
	options = append(options, client.MatchingLabels(resolved.Labels))

	if err := target.List(ctx, list, options...); err != nil {
		if apiMeta.IsNoMatchError(err) {
			return []runtime.RawExtension{}, nil
		}

		return nil, fmt.Errorf(
			"list runtime requirement %q: %w",
			requirement.RequirementName,
			err,
		)
	}

	// Keep the published observation deterministic.
	sort.Slice(list.Items, func(i, j int) bool {
		if list.Items[i].GetNamespace() != list.Items[j].GetNamespace() {
			return list.Items[i].GetNamespace() < list.Items[j].GetNamespace()
		}
		return list.Items[i].GetName() < list.Items[j].GetName()
	})

	items := make([]runtime.RawExtension, 0, len(list.Items))
	for i := range list.Items {
		item := list.Items[i].DeepCopy()
		items = append(items, runtime.RawExtension{Object: item})
	}

	return items, nil
}

func resolveRuntimeRequirements(
	ctx context.Context,
	target client.Client,
	requirements []platformv1alpha1.RuntimeRequirement,
	parameters map[string]string,
) (map[string]platformv1alpha1.RuntimeResourceList, error) {
	resources := make(map[string]platformv1alpha1.RuntimeResourceList, len(requirements))

	for _, requirement := range requirements {
		items, err := resolveRuntimeRequirement(
			ctx,
			target,
			requirement,
			parameters,
		)
		if err != nil {
			return nil, fmt.Errorf(
				"resolve runtime requirement %q: %w",
				requirement.RequirementName,
				err,
			)
		}

		resources[requirement.RequirementName] = platformv1alpha1.RuntimeResourceList{
			Items: items,
		}
	}

	return resources, nil
}
