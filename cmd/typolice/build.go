package main

import "runtime/debug"

// GoReleaser sets version at link time. go install supplies module metadata.
var version string

func installedVersion() string {
	if version != "" {
		return version
	}
	if info, ok := debug.ReadBuildInfo(); ok && info.Main.Version != "" && info.Main.Version != "(devel)" {
		return info.Main.Version
	}
	return "dev"
}
