package common

import "path/filepath"

const (
	OpenShiftBuildFinalizerName   = "operator.openshift.io/openshiftbuilds"
	OpenShiftBuildOperatorCRDName = "openshiftbuilds.operator.openshift.io"
	OpenShiftBuildResourceName    = "cluster"
	OpenShiftBuildNamespaceName   = "openshift-builds"
)

const (
	ShipwrightBuildOperatorCRDName         = "shipwrightbuilds.operator.shipwright.io"
	ShipwrightBuildManifestPathEnv         = "SHIPWRIGHT_BUILD_MANIFEST_PATH"
	ShipwrightBuildStrategyManifestPathEnv = "SHIPWRIGHT_BUILD_STRATEGY_MANIFEST_PATH"
	ShipwrightWebhookServiceName           = "shp-build-webhook"
	ShipwrightWebhookCertSecretName        = "shipwright-build-webhook-cert"
)

const (
	// ShipwrightBuildRunCRDName is the largest Shipwright CRD. Applying it client-side stores a copy of it in the
	// last-applied annotation, which the API server limits to 262144 bytes in total.
	ShipwrightBuildRunCRDName = "buildruns.shipwright.io"
	// ShipwrightBuildRunCRDDescriptionMaxLength is how far the descriptions in the BuildRun CRD are truncated.
	// The Shipwright operator already truncates every CRD to 50 characters, which leaves the v0.22.0 BuildRun
	// CRD at about 271 KB, over the limit. 30 characters brings it to about 229 KB.
	ShipwrightBuildRunCRDDescriptionMaxLength = 30
)

var (
	ShipwrightBuildManifestPath         = filepath.Join("config", "shipwright", "build", "release")
	ShipwrightBuildStrategyManifestPath = filepath.Join("config", "shipwright", "build", "strategy")
	ShipwrightBuildCRDNames             = []string{
		"builds.shipwright.io",
		"buildruns.shipwright.io",
		"buildstrategies.shipwright.io",
		"clusterbuildstrategies.shipwright.io",
	}
)

var (
	SharedResourceManifestPath = filepath.Join("config", "sharedresource")
)

// Environment variables on the operator Deployment that carry the Shared Resource operand images.
// The manifests in config/sharedresource only hold placeholders, so a new operand image only needs a
// new Deployment env value in the CSV and not a new operator image.
const (
	SharedResourceImageControllerEnv          = "IMAGE_SHARED_RESOURCE_CONTROLLER"
	SharedResourceImageNodeDriverRegistrarEnv = "IMAGE_SHARED_RESOURCE_NODE_DRIVER_REGISTRAR"
	SharedResourceImageWebhookEnv             = "IMAGE_SHARED_RESOURCE_WEBHOOK"
)

var (
	NetworkPolicyManifestPath = filepath.Join("config", "networkpolicies")
)

var (
	CurrentNamespaceName string
)
