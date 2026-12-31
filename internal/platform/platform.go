package platform

import "runtime"

// Info describes the runtime platform detected by the Go runtime.
type Info struct {
	OS        string
	Arch      string
	Supported bool
}

// Current reports the current operating system and architecture.
// Hardware identity is deliberately not inferred from container metadata here.
func Current() Info {
	osName := runtime.GOOS
	return Info{
		OS:        osName,
		Arch:      runtime.GOARCH,
		Supported: osName == "windows" || osName == "linux",
	}
}
