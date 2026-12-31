package main

import (
	"fmt"
	"os"

	"github.com/levanbongame01-hub/pi-node-agent/internal/platform"
)

const version = "0.1.0-dev"

func main() {
	p := platform.Current()
	if !p.Supported {
		fmt.Fprintf(os.Stderr, "unsupported platform: %s/%s (supported: windows, linux)\n", p.OS, p.Arch)
		os.Exit(1)
	}

	fmt.Printf("Pi Node Agent %s\n", version)
	fmt.Printf("Platform: %s/%s\n", p.OS, p.Arch)
	fmt.Println("Identity: NOT_ENROLLED")
}
