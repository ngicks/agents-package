// Package libver pins the module-wide, release-controlled version string.
//
// The file lives at the fixed path internal/zzscaffolding/libver/libver.go
// so a reader always knows where the version is; the package declares
// Version and nothing else. Code outside the module root package reads the
// version through that package's Version function.
package libver

// Version is the human-readable version string for the whole module.
// kama ver bump finds it by the textmod directive below, rewrites it,
// commits, and tags. Run the tasks from the directory holding the justfile:
//
//	just ver ls            # the modules, their versions and their tags
//	just tag-release       # v0.2.0-devel -> tag v0.2.0, then v0.2.1-devel
//	just tag-rc            # v0.2.0-devel -> tag v0.2.0-rc.1, then rc.2, ...
//	just tag-experimental  # v0.2.0-devel -> tag v0.2.0-devel.1, then devel.2, ...
//
// In a multi-module repository, each task releases every changed module in
// dependency order, and "just ver bump --release mytoollib" releases one
// module. Edit by hand only when the release tool is unavailable (e.g.
// cherry-pick of a release commit).
//
//kama:textmod libver, format="ver"
const Version = "v0.0.0-devel"
