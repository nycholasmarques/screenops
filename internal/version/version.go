// Package version exposes build-time version information.
//
// Values are injected with -ldflags "-X" by the Taskfile (see LDFLAGS_VERSION).
// When they are missing (e.g. `go run`), VCS data embedded by the Go toolchain
// is used as a fallback.
package version

import (
	"runtime"
	"runtime/debug"
	"strings"
)

// Set via -ldflags.
var (
	Version = ""
	Commit  = ""
	Date    = ""
)

// Info describes the running build.
type Info struct {
	// Version is a SemVer tag such as "v0.1.0", or "dev" for untagged builds.
	Version string `json:"version"`
	// Describe is the raw `git describe --tags --always --dirty` output, when known.
	Describe  string `json:"describe,omitempty"`
	Commit    string `json:"commit,omitempty"`
	Date      string `json:"date,omitempty"`
	GoVersion string `json:"goVersion"`
	Platform  string `json:"platform"`
}

// Get returns the version information of the current binary.
func Get() Info {
	info := Info{
		Describe:  Version,
		Commit:    Commit,
		Date:      Date,
		GoVersion: runtime.Version(),
		Platform:  runtime.GOOS + "/" + runtime.GOARCH,
	}
	if info.Commit == "" || info.Date == "" {
		if bi, ok := debug.ReadBuildInfo(); ok {
			for _, s := range bi.Settings {
				switch s.Key {
				case "vcs.revision":
					if info.Commit == "" && len(s.Value) >= 7 {
						info.Commit = s.Value[:7]
					}
				case "vcs.time":
					if info.Date == "" {
						info.Date = s.Value
					}
				}
			}
		}
	}
	info.Version = semverFromDescribe(info.Describe)
	return info
}

// semverFromDescribe extracts the release tag from `git describe` output.
// "v0.1.0" -> "v0.1.0"; "v0.1.0-3-gabc1234" or anything untagged -> "dev".
func semverFromDescribe(d string) string {
	if !strings.HasPrefix(d, "v") {
		return "dev"
	}
	// An exact tag has no "-<n>-g<hash>" suffix and no "-dirty" suffix.
	if strings.Contains(d, "-g") || strings.HasSuffix(d, "-dirty") {
		return "dev"
	}
	return d
}

// String renders a single-line description, e.g. "dev (711a813, 2026-12-02T10:00:00Z)".
func (i Info) String() string {
	var b strings.Builder
	b.WriteString(i.Version)
	extra := make([]string, 0, 2)
	if i.Describe != "" && i.Describe != i.Version {
		extra = append(extra, i.Describe)
	} else if i.Commit != "" && i.Version == "dev" {
		extra = append(extra, i.Commit)
	}
	if i.Date != "" {
		extra = append(extra, i.Date)
	}
	if len(extra) > 0 {
		b.WriteString(" (" + strings.Join(extra, ", ") + ")")
	}
	return b.String()
}
