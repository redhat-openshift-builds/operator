package sharedresource_test

import (
	"path/filepath"

	"github.com/manifestival/manifestival"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	operatorv1alpha1 "github.com/redhat-openshift-builds/operator/api/v1alpha1"
	"github.com/redhat-openshift-builds/operator/internal/common"
	"github.com/redhat-openshift-builds/operator/internal/sharedresource"
	appsv1 "k8s.io/api/apps/v1"
	"k8s.io/client-go/kubernetes/scheme"
)

var _ = Describe("Operand images from environment", Label("sharedresource", "images"), func() {
	When("all image variables are set", func() {
		It("should map each variable to its container", func() {
			GinkgoT().Setenv(common.SharedResourceImageControllerEnv, "registry.example.com/driver@sha256:1")
			GinkgoT().Setenv(common.SharedResourceImageNodeDriverRegistrarEnv, "registry.example.com/registrar@sha256:2")
			GinkgoT().Setenv(common.SharedResourceImageWebhookEnv, "registry.example.com/webhook@sha256:3")

			images, missing := sharedresource.OperandImagesFromEnv()

			Expect(images).To(Equal(map[string]string{
				"shared-resource-csi-driver":         "registry.example.com/driver@sha256:1",
				"node-driver-registrar":              "registry.example.com/registrar@sha256:2",
				"shared-resource-csi-driver-webhook": "registry.example.com/webhook@sha256:3",
			}))
			Expect(missing).To(BeEmpty())
		})
	})

	When("some variables are unset or empty", func() {
		It("should report them and omit their images", func() {
			GinkgoT().Setenv(common.SharedResourceImageControllerEnv, "registry.example.com/driver@sha256:1")
			GinkgoT().Setenv(common.SharedResourceImageNodeDriverRegistrarEnv, "")
			GinkgoT().Setenv(common.SharedResourceImageWebhookEnv, "")

			images, missing := sharedresource.OperandImagesFromEnv()

			Expect(images).To(Equal(map[string]string{"shared-resource-csi-driver": "registry.example.com/driver@sha256:1"}))
			Expect(missing).To(Equal([]string{
				common.SharedResourceImageNodeDriverRegistrarEnv,
				common.SharedResourceImageWebhookEnv,
			}))
		})
	})

	// Runs the image transformer over the shipped manifests, so a renamed container in
	// config/sharedresource is caught here instead of silently keeping a stale image.
	It("should override the images in the shipped manifests", func() {
		GinkgoT().Setenv(common.SharedResourceImageControllerEnv, "registry.example.com/driver@sha256:1")
		GinkgoT().Setenv(common.SharedResourceImageNodeDriverRegistrarEnv, "registry.example.com/registrar@sha256:2")
		GinkgoT().Setenv(common.SharedResourceImageWebhookEnv, "registry.example.com/webhook@sha256:3")

		manifest, err := manifestival.NewManifest(filepath.Join("..", "..", "config", "sharedresource"))
		Expect(err).NotTo(HaveOccurred())
		images, _ := sharedresource.OperandImagesFromEnv()
		transformed, err := manifest.Transform(common.InjectContainerImages(images))
		Expect(err).NotTo(HaveOccurred())

		got := map[string]string{}
		for _, resource := range transformed.Resources() {
			switch resource.GetKind() {
			case "DaemonSet":
				daemonSet := &appsv1.DaemonSet{}
				Expect(scheme.Scheme.Convert(&resource, daemonSet, nil)).To(Succeed())
				for _, c := range daemonSet.Spec.Template.Spec.Containers {
					got[c.Name] = c.Image
				}
			case "Deployment":
				deployment := &appsv1.Deployment{}
				Expect(scheme.Scheme.Convert(&resource, deployment, nil)).To(Succeed())
				for _, c := range deployment.Spec.Template.Spec.Containers {
					got[c.Name] = c.Image
				}
			}
		}

		for container, image := range images {
			Expect(got).To(HaveKeyWithValue(container, image))
		}
	})

	When("an image variable is unset", func() {
		It("should refuse to reconcile and name the missing variables", func(ctx SpecContext) {
			GinkgoT().Setenv(common.SharedResourceImageControllerEnv, "registry.example.com/driver@sha256:1")
			GinkgoT().Setenv(common.SharedResourceImageNodeDriverRegistrarEnv, "")
			GinkgoT().Setenv(common.SharedResourceImageWebhookEnv, "")

			owner := &operatorv1alpha1.OpenShiftBuild{
				Spec: operatorv1alpha1.OpenShiftBuildSpec{
					SharedResource: &operatorv1alpha1.SharedResource{State: operatorv1alpha1.Enabled},
				},
			}
			err := (&sharedresource.SharedResource{}).Reconcile(ctx, owner)

			Expect(err).To(MatchError(ContainSubstring(common.SharedResourceImageNodeDriverRegistrarEnv)))
			Expect(err).To(MatchError(ContainSubstring(common.SharedResourceImageWebhookEnv)))
			Expect(err).NotTo(MatchError(ContainSubstring(common.SharedResourceImageControllerEnv)))
		})
	})

	// Release automation bumps every file that holds an image digest. A digest in config/sharedresource would
	// bring back an operator rebuild on each bump, so the manifests may only carry placeholders.
	It("should keep placeholders, not pinned images, in the shipped manifests", func() {
		manifest, err := manifestival.NewManifest(filepath.Join("..", "..", "config", "sharedresource"))
		Expect(err).NotTo(HaveOccurred())

		var images []string
		for _, resource := range manifest.Resources() {
			switch resource.GetKind() {
			case "DaemonSet":
				daemonSet := &appsv1.DaemonSet{}
				Expect(scheme.Scheme.Convert(&resource, daemonSet, nil)).To(Succeed())
				for _, c := range daemonSet.Spec.Template.Spec.Containers {
					images = append(images, c.Image)
				}
			case "Deployment":
				deployment := &appsv1.Deployment{}
				Expect(scheme.Scheme.Convert(&resource, deployment, nil)).To(Succeed())
				for _, c := range deployment.Spec.Template.Spec.Containers {
					images = append(images, c.Image)
				}
			}
		}

		Expect(images).To(HaveLen(3))
		for _, image := range images {
			Expect(image).To(HavePrefix("placeholder.invalid/"))
			Expect(image).NotTo(ContainSubstring("@sha256:"))
		}
	})
})
