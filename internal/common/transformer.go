package common

import (
	"slices"
	"strings"

	"github.com/manifestival/manifestival"
	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/client-go/kubernetes/scheme"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"
)

// RemoveRunAsUserRunAsGroup is a Manifestival transformer function that removes runAsUser and runAsGroup
// from a Deployment container's security context
func RemoveRunAsUserRunAsGroup(object *unstructured.Unstructured) error {
	if object.GetKind() != "Deployment" {
		return nil
	}

	deployment := &appsv1.Deployment{}
	if err := scheme.Scheme.Convert(object, deployment, nil); err != nil {
		return err
	}

	deployment.Spec.Template.Spec.SecurityContext.RunAsUser = nil
	deployment.Spec.Template.Spec.SecurityContext.RunAsGroup = nil

	for _, container := range deployment.Spec.Template.Spec.Containers {
		container.SecurityContext.RunAsUser = nil
		container.SecurityContext.RunAsGroup = nil
	}

	return scheme.Scheme.Convert(deployment, object, nil)
}

// InjectAnnotations is a Manifestival transformer to add given annotations in resources of provided Kinds.
func InjectAnnotations(kinds, names []string, annotations map[string]string) manifestival.Transformer {
	return func(object *unstructured.Unstructured) error {
		if len(kinds) > 0 && !slices.Contains(kinds, object.GetKind()) {
			return nil
		}
		if len(names) > 0 && !slices.Contains(names, object.GetName()) {
			return nil
		}
		object.SetAnnotations(annotations)

		return nil
	}
}

// InjectFinalizer appends finalizer to the passed resources metadata.
func InjectFinalizer(finalizer string) manifestival.Transformer {
	return func(u *unstructured.Unstructured) error {
		finalizers := u.GetFinalizers()
		if !controllerutil.ContainsFinalizer(u, finalizer) {
			finalizers = append(finalizers, finalizer)
			u.SetFinalizers(finalizers)
		}
		return nil
	}
}

// InjectTLSArgsIntoContainer injects --tls-min-version and --tls-cipher-suites flags into a named container.
// Removes any existing TLS args before injecting new ones.
// Works on any Deployment that has a container with the specified name.
func InjectTLSArgsIntoContainer(containerName, minVersion, cipherSuites, curves string) manifestival.Transformer {
	return func(u *unstructured.Unstructured) error {
		if u.GetKind() != "Deployment" {
			return nil
		}

		deploy := &appsv1.Deployment{}
		if err := scheme.Scheme.Convert(u, deploy, nil); err != nil {
			return err
		}

		for i, container := range deploy.Spec.Template.Spec.Containers {
			if container.Name == containerName {
				// Remove existing TLS args
				args := filterOutTLSArgs(container.Args)

				// Inject new TLS args if provided
				if minVersion != "" {
					args = append(args, "--tls-min-version="+minVersion)
				}
				if cipherSuites != "" {
					args = append(args, "--tls-cipher-suites="+cipherSuites)
				}
				if curves != "" {
					args = append(args, "--tls-curve-preferences="+curves)
				}

				deploy.Spec.Template.Spec.Containers[i].Args = args
				break
			}
		}

		return scheme.Scheme.Convert(deploy, u, nil)
	}
}

// filterOutTLSArgs removes --tls-min-version, --tls-cipher-suites, and --tls-curve-preferences from args list
func filterOutTLSArgs(args []string) []string {
	filtered := make([]string, 0, len(args))
	for _, arg := range args {
		if !strings.HasPrefix(arg, "--tls-min-version=") &&
			!strings.HasPrefix(arg, "--tls-cipher-suites=") &&
			!strings.HasPrefix(arg, "--tls-curve-preferences=") {
			filtered = append(filtered, arg)
		}
	}
	return filtered
}

// InjectContainerImages is a Manifestival transformer that sets the image of containers in Deployments and
// DaemonSets. The images map is keyed by container name. Containers without an entry, or with an empty
// image, keep the image from the manifest. Init containers are not changed.
func InjectContainerImages(images map[string]string) manifestival.Transformer {
	setImages := func(containers []corev1.Container) {
		for i := range containers {
			if image := images[containers[i].Name]; image != "" {
				containers[i].Image = image
			}
		}
	}

	return func(u *unstructured.Unstructured) error {
		switch u.GetKind() {
		case "Deployment":
			deployment := &appsv1.Deployment{}
			if err := scheme.Scheme.Convert(u, deployment, nil); err != nil {
				return err
			}
			setImages(deployment.Spec.Template.Spec.Containers)
			return scheme.Scheme.Convert(deployment, u, nil)
		case "DaemonSet":
			daemonSet := &appsv1.DaemonSet{}
			if err := scheme.Scheme.Convert(u, daemonSet, nil); err != nil {
				return err
			}
			setImages(daemonSet.Spec.Template.Spec.Containers)
			return scheme.Scheme.Convert(daemonSet, u, nil)
		}
		return nil
	}
}

// TruncateCRDDescriptions is a Manifestival transformer that truncates every "description" string in the named
// CustomResourceDefinitions to maxLength characters. Other CRDs are left alone.
func TruncateCRDDescriptions(maxLength int, crdNames ...string) manifestival.Transformer {
	return func(u *unstructured.Unstructured) error {
		if u.GetKind() != "CustomResourceDefinition" || !slices.Contains(crdNames, u.GetName()) {
			return nil
		}
		truncateDescriptions(u.Object, maxLength)
		return nil
	}
}

// truncateDescriptions walks a decoded manifest and shortens every "description" string. It cuts on
// character boundaries so that multi-byte characters are never split.
func truncateDescriptions(node any, maxLength int) {
	switch value := node.(type) {
	case map[string]any:
		for key, child := range value {
			if description, ok := child.(string); ok && key == "description" {
				if runes := []rune(description); len(runes) > maxLength {
					value[key] = string(runes[:maxLength])
				}
				continue
			}
			truncateDescriptions(child, maxLength)
		}
	case []any:
		for _, child := range value {
			truncateDescriptions(child, maxLength)
		}
	}
}
