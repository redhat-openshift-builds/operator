package common_test

import (
	"encoding/json"
	"path/filepath"

	"github.com/manifestival/manifestival"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"github.com/redhat-openshift-builds/operator/internal/common"
	shipwrightcommon "github.com/shipwright-io/operator/pkg/common"
	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/client-go/kubernetes/scheme"
	"k8s.io/utils/ptr"
)

var _ = Describe("Transformer", Label("transformer"), func() {
	var object *unstructured.Unstructured

	Describe("Remove RunAsUser and RunAsGroup from security context", func() {
		BeforeEach(func() {
			object = &unstructured.Unstructured{}
			deployment := &appsv1.Deployment{}
			deployment.SetGroupVersionKind(schema.GroupVersionKind{
				Group:   "apps",
				Version: "v1",
				Kind:    "Deployment",
			})
			deployment.SetName("test")
			deployment.Spec.Template.Spec.SecurityContext = &corev1.PodSecurityContext{
				RunAsUser:  ptr.To(int64(1000)),
				RunAsGroup: ptr.To(int64(1000)),
			}
			deployment.Spec.Template.Spec.Containers = []corev1.Container{
				{
					Name: "test",
					SecurityContext: &corev1.SecurityContext{
						RunAsUser:  ptr.To(int64(1000)),
						RunAsGroup: ptr.To(int64(1000)),
					},
				},
			}
			err := scheme.Scheme.Convert(deployment, object, nil)
			Expect(err).ShouldNot(HaveOccurred())
		})
		When("runAsUser and runAsGroup are set", func() {
			It("should remove runAsUser and runAsGroup", func() {
				deployment := &appsv1.Deployment{}
				err := common.RemoveRunAsUserRunAsGroup(object)
				Expect(err).ShouldNot(HaveOccurred())
				err = scheme.Scheme.Convert(object, deployment, nil)
				Expect(err).ShouldNot(HaveOccurred())
				Expect(deployment.Spec.Template.Spec.SecurityContext.RunAsUser).To(BeNil())
				Expect(deployment.Spec.Template.Spec.SecurityContext.RunAsGroup).To(BeNil())
				Expect(deployment.Spec.Template.Spec.Containers[0].SecurityContext.RunAsUser).To(BeNil())
				Expect(deployment.Spec.Template.Spec.Containers[0].SecurityContext.RunAsGroup).To(BeNil())
			})
		})
	})

	Describe("Inject annotations", func() {
		var manifest manifestival.Manifest
		var annotations map[string]string
		BeforeEach(func() {
			annotations = map[string]string{
				"test-key": "test-value",
			}
			object = &unstructured.Unstructured{}
			object.SetGroupVersionKind(schema.GroupVersionKind{
				Group:   "",
				Version: "v1",
				Kind:    "Service",
			})
			object.SetName("test")
			manifest, _ = manifestival.ManifestFrom(manifestival.Slice{*object})
		})
		When("kind is provided and it matches object's kind", func() {
			It("should return a Manifestival transformer that inject given annotations", func() {
				manifest, err := manifest.Transform(
					common.InjectAnnotations([]string{"Service"}, nil, annotations),
				)
				Expect(err).ShouldNot(HaveOccurred())
				Expect(manifest.Resources()[0].GetAnnotations()).To(Equal(annotations))
			})
		})
		When("name is provided and it matches object's name", func() {
			It("should return a Manifestival transformer that inject given annotations", func() {
				manifest, err := manifest.Transform(
					common.InjectAnnotations(nil, []string{"test"}, annotations),
				)
				Expect(err).ShouldNot(HaveOccurred())
				Expect(manifest.Resources()[0].GetAnnotations()).To(Equal(annotations))
			})
		})
		When("name and kind is provided and it matches object's both name and kind", func() {
			It("should return a Manifestival transformer that inject given annotations", func() {
				manifest, err := manifest.Transform(
					common.InjectAnnotations([]string{"Service"}, []string{"test"}, annotations),
				)
				Expect(err).ShouldNot(HaveOccurred())
				Expect(manifest.Resources()[0].GetAnnotations()).To(Equal(annotations))
			})
		})
		When("name and kind is provided and it doesn't match object's name or kind", func() {
			It("should return a Manifestival transformer that does not inject given annotations", func() {
				manifest, err := manifest.Transform(
					common.InjectAnnotations([]string{"Deployment"}, []string{"not-matching"}, annotations),
				)
				Expect(err).ShouldNot(HaveOccurred())
				Expect(manifest.Resources()[0].GetAnnotations()).To(BeNil())
			})
		})
	})

	Describe("Inject TLS Args into Container", func() {
		var deployment *appsv1.Deployment
		var manifest manifestival.Manifest

		BeforeEach(func() {
			deployment = &appsv1.Deployment{}
			deployment.SetGroupVersionKind(schema.GroupVersionKind{
				Group:   "apps",
				Version: "v1",
				Kind:    "Deployment",
			})
			deployment.SetName("test-webhook")
			deployment.Spec.Template.Spec.Containers = []corev1.Container{
				{
					Name:  "shipwright-build-webhook",
					Image: "test:latest",
					Args:  []string{"--some-arg=value"},
				},
			}
			object = &unstructured.Unstructured{}
			err := scheme.Scheme.Convert(deployment, object, nil)
			Expect(err).ShouldNot(HaveOccurred())
			manifest, _ = manifestival.ManifestFrom(manifestival.Slice{*object})
		})

		When("TLS args are provided for shipwright-build-webhook container", func() {
			It("should inject TLS flags into the container", func() {
				manifest, err := manifest.Transform(
					common.InjectTLSArgsIntoContainer("shipwright-build-webhook", "VersionTLS12", "TLS_AES_128_GCM_SHA256", ""),
				)
				Expect(err).ShouldNot(HaveOccurred())

				resultDeployment := &appsv1.Deployment{}
				err = scheme.Scheme.Convert(&manifest.Resources()[0], resultDeployment, nil)
				Expect(err).ShouldNot(HaveOccurred())

				container := resultDeployment.Spec.Template.Spec.Containers[0]
				Expect(container.Args).To(ContainElement("--tls-min-version=VersionTLS12"))
				Expect(container.Args).To(ContainElement("--tls-cipher-suites=TLS_AES_128_GCM_SHA256"))
				Expect(container.Args).To(ContainElement("--some-arg=value"))
			})
		})

		When("TLS args are provided for shared-resource-csi-driver-webhook container", func() {
			BeforeEach(func() {
				deployment.Spec.Template.Spec.Containers[0].Name = "shared-resource-csi-driver-webhook"
				object = &unstructured.Unstructured{}
				err := scheme.Scheme.Convert(deployment, object, nil)
				Expect(err).ShouldNot(HaveOccurred())
				manifest, _ = manifestival.ManifestFrom(manifestival.Slice{*object})
			})

			It("should inject TLS flags into the CSI driver webhook container", func() {
				manifest, err := manifest.Transform(
					common.InjectTLSArgsIntoContainer("shared-resource-csi-driver-webhook", "VersionTLS13", "TLS_CHACHA20_POLY1305_SHA256", ""),
				)
				Expect(err).ShouldNot(HaveOccurred())

				resultDeployment := &appsv1.Deployment{}
				err = scheme.Scheme.Convert(&manifest.Resources()[0], resultDeployment, nil)
				Expect(err).ShouldNot(HaveOccurred())

				container := resultDeployment.Spec.Template.Spec.Containers[0]
				Expect(container.Args).To(ContainElement("--tls-min-version=VersionTLS13"))
				Expect(container.Args).To(ContainElement("--tls-cipher-suites=TLS_CHACHA20_POLY1305_SHA256"))
			})
		})

		When("container already has existing TLS args", func() {
			BeforeEach(func() {
				deployment.Spec.Template.Spec.Containers[0].Args = []string{
					"--some-arg=value",
					"--tls-min-version=VersionTLS10",
					"--tls-cipher-suites=OLD_CIPHER",
					"--another-arg=test",
				}
				object = &unstructured.Unstructured{}
				err := scheme.Scheme.Convert(deployment, object, nil)
				Expect(err).ShouldNot(HaveOccurred())
				manifest, _ = manifestival.ManifestFrom(manifestival.Slice{*object})
			})

			It("should replace existing TLS args without duplicating", func() {
				manifest, err := manifest.Transform(
					common.InjectTLSArgsIntoContainer("shipwright-build-webhook", "VersionTLS12", "NEW_CIPHER", ""),
				)
				Expect(err).ShouldNot(HaveOccurred())

				resultDeployment := &appsv1.Deployment{}
				err = scheme.Scheme.Convert(&manifest.Resources()[0], resultDeployment, nil)
				Expect(err).ShouldNot(HaveOccurred())

				container := resultDeployment.Spec.Template.Spec.Containers[0]
				Expect(container.Args).To(ContainElement("--tls-min-version=VersionTLS12"))
				Expect(container.Args).To(ContainElement("--tls-cipher-suites=NEW_CIPHER"))
				Expect(container.Args).NotTo(ContainElement("--tls-min-version=VersionTLS10"))
				Expect(container.Args).NotTo(ContainElement("--tls-cipher-suites=OLD_CIPHER"))
				Expect(container.Args).To(ContainElement("--some-arg=value"))
				Expect(container.Args).To(ContainElement("--another-arg=test"))
			})
		})

		When("empty TLS values are provided", func() {
			It("should not inject empty TLS flags", func() {
				manifest, err := manifest.Transform(
					common.InjectTLSArgsIntoContainer("shipwright-build-webhook", "", "", ""),
				)
				Expect(err).ShouldNot(HaveOccurred())

				resultDeployment := &appsv1.Deployment{}
				err = scheme.Scheme.Convert(&manifest.Resources()[0], resultDeployment, nil)
				Expect(err).ShouldNot(HaveOccurred())

				container := resultDeployment.Spec.Template.Spec.Containers[0]
				Expect(container.Args).To(Equal([]string{"--some-arg=value"}))
			})
		})

		When("only minVersion is provided", func() {
			It("should inject only tls-min-version flag", func() {
				manifest, err := manifest.Transform(
					common.InjectTLSArgsIntoContainer("shipwright-build-webhook", "VersionTLS12", "", ""),
				)
				Expect(err).ShouldNot(HaveOccurred())

				resultDeployment := &appsv1.Deployment{}
				err = scheme.Scheme.Convert(&manifest.Resources()[0], resultDeployment, nil)
				Expect(err).ShouldNot(HaveOccurred())

				container := resultDeployment.Spec.Template.Spec.Containers[0]
				Expect(container.Args).To(ContainElement("--tls-min-version=VersionTLS12"))
				Expect(container.Args).NotTo(ContainElement(HavePrefix("--tls-cipher-suites=")))
			})
		})

		When("only cipherSuites is provided", func() {
			It("should inject only tls-cipher-suites flag", func() {
				manifest, err := manifest.Transform(
					common.InjectTLSArgsIntoContainer("shipwright-build-webhook", "", "TLS_AES_256_GCM_SHA384", ""),
				)
				Expect(err).ShouldNot(HaveOccurred())

				resultDeployment := &appsv1.Deployment{}
				err = scheme.Scheme.Convert(&manifest.Resources()[0], resultDeployment, nil)
				Expect(err).ShouldNot(HaveOccurred())

				container := resultDeployment.Spec.Template.Spec.Containers[0]
				Expect(container.Args).To(ContainElement("--tls-cipher-suites=TLS_AES_256_GCM_SHA384"))
				Expect(container.Args).NotTo(ContainElement(HavePrefix("--tls-min-version=")))
			})
		})

		When("curves are provided", func() {
			It("should inject tls-curve-preferences flag", func() {
				manifest, err := manifest.Transform(
					common.InjectTLSArgsIntoContainer("shipwright-build-webhook", "VersionTLS12", "TLS_ECDHE_RSA_WITH_AES_128_GCM_SHA256", "x25519,secp256r1"),
				)
				Expect(err).ShouldNot(HaveOccurred())

				resultDeployment := &appsv1.Deployment{}
				err = scheme.Scheme.Convert(&manifest.Resources()[0], resultDeployment, nil)
				Expect(err).ShouldNot(HaveOccurred())

				container := resultDeployment.Spec.Template.Spec.Containers[0]
				Expect(container.Args).To(ContainElement("--tls-min-version=VersionTLS12"))
				Expect(container.Args).To(ContainElement("--tls-cipher-suites=TLS_ECDHE_RSA_WITH_AES_128_GCM_SHA256"))
				Expect(container.Args).To(ContainElement("--tls-curve-preferences=x25519,secp256r1"))
			})
		})

		When("deployment has multiple containers", func() {
			BeforeEach(func() {
				deployment.Spec.Template.Spec.Containers = []corev1.Container{
					{
						Name:  "other-container",
						Image: "other:latest",
						Args:  []string{"--other-arg=value"},
					},
					{
						Name:  "shipwright-build-webhook",
						Image: "webhook:latest",
						Args:  []string{"--webhook-arg=value"},
					},
					{
						Name:  "sidecar",
						Image: "sidecar:latest",
						Args:  []string{"--sidecar-arg=value"},
					},
				}
				object = &unstructured.Unstructured{}
				err := scheme.Scheme.Convert(deployment, object, nil)
				Expect(err).ShouldNot(HaveOccurred())
				manifest, _ = manifestival.ManifestFrom(manifestival.Slice{*object})
			})

			It("should inject TLS flags only into the named container", func() {
				manifest, err := manifest.Transform(
					common.InjectTLSArgsIntoContainer("shipwright-build-webhook", "VersionTLS12", "TLS_AES_128_GCM_SHA256", ""),
				)
				Expect(err).ShouldNot(HaveOccurred())

				resultDeployment := &appsv1.Deployment{}
				err = scheme.Scheme.Convert(&manifest.Resources()[0], resultDeployment, nil)
				Expect(err).ShouldNot(HaveOccurred())

				// Other container should not have TLS args
				Expect(resultDeployment.Spec.Template.Spec.Containers[0].Args).To(Equal([]string{"--other-arg=value"}))

				// Target container should have TLS args
				webhookContainer := resultDeployment.Spec.Template.Spec.Containers[1]
				Expect(webhookContainer.Args).To(ContainElement("--tls-min-version=VersionTLS12"))
				Expect(webhookContainer.Args).To(ContainElement("--tls-cipher-suites=TLS_AES_128_GCM_SHA256"))
				Expect(webhookContainer.Args).To(ContainElement("--webhook-arg=value"))

				// Sidecar should not have TLS args
				Expect(resultDeployment.Spec.Template.Spec.Containers[2].Args).To(Equal([]string{"--sidecar-arg=value"}))
			})
		})

		When("container name does not match", func() {
			It("should not modify any container", func() {
				manifest, err := manifest.Transform(
					common.InjectTLSArgsIntoContainer("non-existent-container", "VersionTLS12", "TLS_AES_128_GCM_SHA256", ""),
				)
				Expect(err).ShouldNot(HaveOccurred())

				resultDeployment := &appsv1.Deployment{}
				err = scheme.Scheme.Convert(&manifest.Resources()[0], resultDeployment, nil)
				Expect(err).ShouldNot(HaveOccurred())

				container := resultDeployment.Spec.Template.Spec.Containers[0]
				Expect(container.Args).To(Equal([]string{"--some-arg=value"}))
			})
		})

		When("resource is not a Deployment", func() {
			BeforeEach(func() {
				service := &corev1.Service{}
				service.SetGroupVersionKind(schema.GroupVersionKind{
					Group:   "",
					Version: "v1",
					Kind:    "Service",
				})
				service.SetName("test-service")
				object = &unstructured.Unstructured{}
				err := scheme.Scheme.Convert(service, object, nil)
				Expect(err).ShouldNot(HaveOccurred())
				manifest, _ = manifestival.ManifestFrom(manifestival.Slice{*object})
			})

			It("should skip non-Deployment resources", func() {
				manifest, err := manifest.Transform(
					common.InjectTLSArgsIntoContainer("shipwright-build-webhook", "VersionTLS12", "TLS_AES_128_GCM_SHA256", ""),
				)
				Expect(err).ShouldNot(HaveOccurred())
				Expect(manifest.Resources()[0].GetKind()).To(Equal("Service"))
			})
		})

	})
})

var _ = Describe("InjectContainerImages", Label("transformer"), func() {
	images := map[string]string{
		"app":     "registry.example.com/app@sha256:new",
		"sidecar": "",
	}

	toUnstructured := func(object any) *unstructured.Unstructured {
		u := &unstructured.Unstructured{}
		Expect(scheme.Scheme.Convert(object, u, nil)).To(Succeed())
		return u
	}

	containers := func() []corev1.Container {
		return []corev1.Container{
			{Name: "app", Image: "registry.example.com/app@sha256:old"},
			{Name: "sidecar", Image: "registry.example.com/sidecar@sha256:old"},
			{Name: "other", Image: "registry.example.com/other@sha256:old"},
		}
	}

	It("should set the image of a named container in a Deployment", func() {
		deployment := &appsv1.Deployment{}
		deployment.SetGroupVersionKind(schema.GroupVersionKind{Group: "apps", Version: "v1", Kind: "Deployment"})
		deployment.Spec.Template.Spec.Containers = containers()
		object := toUnstructured(deployment)

		Expect(common.InjectContainerImages(images)(object)).To(Succeed())

		result := &appsv1.Deployment{}
		Expect(scheme.Scheme.Convert(object, result, nil)).To(Succeed())
		Expect(result.Spec.Template.Spec.Containers[0].Image).To(Equal("registry.example.com/app@sha256:new"))
	})

	It("should set the image of a named container in a DaemonSet", func() {
		daemonSet := &appsv1.DaemonSet{}
		daemonSet.SetGroupVersionKind(schema.GroupVersionKind{Group: "apps", Version: "v1", Kind: "DaemonSet"})
		daemonSet.Spec.Template.Spec.Containers = containers()
		object := toUnstructured(daemonSet)

		Expect(common.InjectContainerImages(images)(object)).To(Succeed())

		result := &appsv1.DaemonSet{}
		Expect(scheme.Scheme.Convert(object, result, nil)).To(Succeed())
		Expect(result.Spec.Template.Spec.Containers[0].Image).To(Equal("registry.example.com/app@sha256:new"))
	})

	It("should keep the image when the entry is empty or the container is not listed", func() {
		deployment := &appsv1.Deployment{}
		deployment.SetGroupVersionKind(schema.GroupVersionKind{Group: "apps", Version: "v1", Kind: "Deployment"})
		deployment.Spec.Template.Spec.Containers = containers()
		object := toUnstructured(deployment)

		Expect(common.InjectContainerImages(images)(object)).To(Succeed())

		result := &appsv1.Deployment{}
		Expect(scheme.Scheme.Convert(object, result, nil)).To(Succeed())
		Expect(result.Spec.Template.Spec.Containers[1].Image).To(Equal("registry.example.com/sidecar@sha256:old"))
		Expect(result.Spec.Template.Spec.Containers[2].Image).To(Equal("registry.example.com/other@sha256:old"))
	})

	It("should leave other kinds untouched", func() {
		service := &corev1.Service{}
		service.SetGroupVersionKind(schema.GroupVersionKind{Version: "v1", Kind: "Service"})
		service.SetName("svc")
		object := toUnstructured(service)
		before := object.DeepCopy()

		Expect(common.InjectContainerImages(images)(object)).To(Succeed())
		Expect(object).To(Equal(before))
	})
})

var _ = Describe("TruncateCRDDescriptions", Label("transformer"), func() {
	newCRD := func(name string) *unstructured.Unstructured {
		return &unstructured.Unstructured{Object: map[string]any{
			"apiVersion": "apiextensions.k8s.io/v1",
			"kind":       "CustomResourceDefinition",
			"metadata":   map[string]any{"name": name},
			"spec": map[string]any{
				"description": "a very long description at the top of the spec",
				"versions": []any{
					map[string]any{"schema": map[string]any{"properties": map[string]any{
						// A schema property that is itself called "description" is a map, not text.
						"description": map[string]any{"type": "string", "description": "describes the description property"},
						"unicode":     map[string]any{"description": "ééééééééééééééééééé"},
					}}},
				},
			},
		}}
	}

	It("should truncate descriptions at any depth in the named CRD", func() {
		crd := newCRD("buildruns.shipwright.io")
		Expect(common.TruncateCRDDescriptions(10, "buildruns.shipwright.io")(crd)).To(Succeed())

		spec := crd.Object["spec"].(map[string]any)
		Expect(spec["description"]).To(Equal("a very lon"))
		props := spec["versions"].([]any)[0].(map[string]any)["schema"].(map[string]any)["properties"].(map[string]any)
		Expect(props["description"].(map[string]any)["description"]).To(Equal("describes "))
		Expect(props["description"].(map[string]any)["type"]).To(Equal("string"))
	})

	It("should not split multi-byte characters", func() {
		crd := newCRD("buildruns.shipwright.io")
		Expect(common.TruncateCRDDescriptions(5, "buildruns.shipwright.io")(crd)).To(Succeed())

		props := crd.Object["spec"].(map[string]any)["versions"].([]any)[0].(map[string]any)["schema"].(map[string]any)["properties"].(map[string]any)
		Expect(props["unicode"].(map[string]any)["description"]).To(Equal("ééééé"))
	})

	It("should leave other CRDs and other kinds alone", func() {
		other := newCRD("builds.shipwright.io")
		before := other.DeepCopy()
		Expect(common.TruncateCRDDescriptions(10, "buildruns.shipwright.io")(other)).To(Succeed())
		Expect(other).To(Equal(before))

		deployment := &unstructured.Unstructured{Object: map[string]any{
			"apiVersion": "apps/v1", "kind": "Deployment",
			"metadata": map[string]any{"name": "buildruns.shipwright.io"},
			"spec":     map[string]any{"description": "kept in full"},
		}}
		Expect(common.TruncateCRDDescriptions(3, "buildruns.shipwright.io")(deployment)).To(Succeed())
		Expect(deployment.Object["spec"].(map[string]any)["description"]).To(Equal("kept in full"))
	})
})

// The API server limits all annotations on an object to 262144 bytes, and applying a CRD client-side stores a
// copy of the CRD in the last-applied annotation. The Shipwright CRDs have been growing with every release, so
// this fails before a bump ships a CRD that the cluster would reject.
var _ = Describe("Shipwright CRD size", Label("transformer"), func() {
	const annotationLimit = 262144
	const headroom = 12000 // room for the other annotations and for growth

	It("should keep every CRD under the annotation limit after truncation", func() {
		manifest, err := manifestival.NewManifest(filepath.Join("..", "..", "config", "shipwright", "build", "release"))
		Expect(err).NotTo(HaveOccurred())

		// The same truncations the operator applies: ours first, then the Shipwright operator's own.
		transformed, err := manifest.Transform(
			common.TruncateCRDDescriptions(common.ShipwrightBuildRunCRDDescriptionMaxLength, common.ShipwrightBuildRunCRDName),
			shipwrightcommon.TruncateCRDFieldTransformer("description", 50),
		)
		Expect(err).NotTo(HaveOccurred())

		checked := 0
		for _, resource := range transformed.Resources() {
			if resource.GetKind() != "CustomResourceDefinition" {
				continue
			}
			encoded, err := json.Marshal(resource.Object)
			Expect(err).NotTo(HaveOccurred())
			Expect(len(encoded)).To(BeNumerically("<", annotationLimit-headroom),
				"CRD %s is %d bytes; it must stay well under the %d byte annotation limit", resource.GetName(), len(encoded), annotationLimit)
			checked++
		}
		Expect(checked).To(BeNumerically(">=", len(common.ShipwrightBuildCRDNames)))
	})
})
