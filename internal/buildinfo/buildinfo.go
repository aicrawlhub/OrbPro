// Package buildinfo holds values stamped in at build time with -ldflags -X.
//
// Example (see Makefile and .github/workflows/build.yml):
//
//	-X github.com/Artificial-Unintellegence/OrbPro/internal/buildinfo.Version=1.2.0
//	-X github.com/Artificial-Unintellegence/OrbPro/internal/buildinfo.LicencePublicKey=<base64>
//
// All are optional. Left empty, the app runs on the Free plan with built-in
// pricing, no online activation, no telemetry upload and no self-update.
package buildinfo

var (
	// Version of the app.
	Version = "0.1.0-dev"
	// LicencePublicKey verifies licences and the pricing file (base64 Ed25519).
	LicencePublicKey = ""
	// PricingURL is the signed pricing file in the bucket.
	PricingURL = ""
	// APIBase is the tiny activation endpoint next to the bucket.
	APIBase = ""
	// TelemetryURL receives consented usage batches.
	TelemetryURL = ""
	// UpdateURL is the signed update.json manifest for the self-updater.
	UpdateURL = ""
	// UpdatePublicKey verifies update.json (base64 Ed25519, separate from the licence key).
	UpdatePublicKey = ""
)
