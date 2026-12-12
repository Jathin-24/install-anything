// Package version holds build-time metadata. The values are overridden with
// -ldflags at release time (see scripts/build-dist.sh).
package version

var (
	// Version is the semantic version of this build ("dev" for local builds).
	Version = "dev"
	// Commit is the git commit this build was made from.
	Commit = "none"
	// Repo is the GitHub "owner/name" that releases (and self-upgrade) use.
	Repo = "Jathin-24/install-anything"
	// TelemetryEndpoint is empty unless set when producing an opt-in-enabled release.
	TelemetryEndpoint = ""
)
