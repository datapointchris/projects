package cli

import (
	"fmt"
	"runtime/debug"

	"github.com/datapointchris/goclikit"
	"github.com/datapointchris/goselfupdate"
	"github.com/spf13/cobra"
)

// version is set at build time via ldflags. Falls back to Go module info.
var version = ""

// Version is the release this binary was built from, or dev. `go install
// <module>@<tag>` applies no ldflags but records the tag as the module version.
// A local `go build` records a VCS pseudo-version such as
// v1.6.1-0.20260724161156-2c04703+dirty, which is valid semver too. So the
// module version counts only where goselfupdate's release check accepts it.
func Version() string {
	if version != "" {
		return version
	}
	if info, ok := debug.ReadBuildInfo(); ok && goselfupdate.IsReleaseVersion(info.Main.Version) {
		return info.Main.Version
	}
	return "dev"
}

// UpdateConfig describes where the tool's releases come from.
//
// Exported because main wires the same config into both halves: the `update`
// command that installs a release, and the daily check that mentions one. Two
// copies would drift, and a drifted notify config points a user at a release
// the update command will not install.
func UpdateConfig() goselfupdate.Config {
	return goselfupdate.Config{
		Owner:   "datapointchris",
		Repo:    "projects",
		Binary:  "projects",
		Version: Version(),
	}
}

func UpdateCmd() *cobra.Command {
	return goclikit.UpdateCommand(UpdateConfig())
}

func VersionCmd() *cobra.Command {
	return &cobra.Command{
		Use:     "version",
		Short:   "Print the current version",
		Example: "  projects version    print the version of this binary, such as v1.4.0",
		Args:    cobra.NoArgs,
		Run: func(cmd *cobra.Command, _ []string) {
			// The version is this command's result, so it goes to stdout, where
			// `$(projects version)` captures it.
			_, _ = fmt.Fprintln(cmd.OutOrStdout(), Version())
		},
	}
}
