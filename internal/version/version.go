// Package version holds the build version of the service.
package version

// Version is the build version, set at link time:
//
//	go build -ldflags "-X notes/internal/version.Version=<sha>" ./cmd/notes
var Version = "dev"
