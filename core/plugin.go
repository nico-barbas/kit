package core

import "io/fs"

// NOTE(nico): For a first version, reject when a dependency isn't present in the
// target project.
// For later, we can easily build a dependency graph and resolve it
type PluginManifest struct {
	Name         string
	Dependencies []string
	Schema       fs.FS
}
