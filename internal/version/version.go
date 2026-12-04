package version

// Version is the application version string.
// It can be overridden at build time using:
//
//	go build -ldflags "-X pasteimg/internal/version.Version=0.6" ./cmd/server
var Version = "0.7.1"
