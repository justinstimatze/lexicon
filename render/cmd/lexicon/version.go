package main

import "runtime/debug"

// version is set at release with -ldflags "-X main.version=<tag>"
// (see the Makefile). The git tag is the only version string.
var version = "dev"

// buildVersion falls back, in order: the ldflags value; the module
// version a `go install ...@vX.Y.Z` records; the VCS revision a local
// `go build` records; "dev".
func buildVersion() string {
	if version != "dev" {
		return version
	}
	bi, ok := debug.ReadBuildInfo()
	if !ok {
		return version
	}
	if v := bi.Main.Version; v != "" && v != "(devel)" {
		return v
	}
	var rev, dirty string
	for _, s := range bi.Settings {
		switch s.Key {
		case "vcs.revision":
			rev = s.Value
		case "vcs.modified":
			if s.Value == "true" {
				dirty = "-dirty"
			}
		}
	}
	if rev != "" {
		if len(rev) > 12 {
			rev = rev[:12]
		}
		return rev + dirty
	}
	return version
}
