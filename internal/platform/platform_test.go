package platform

import "testing"

func TestCurrentReportsPlatform(t *testing.T) {
	got := Current()
	if got.OS == "" {
		t.Fatal("OS must not be empty")
	}
	if got.Arch == "" {
		t.Fatal("architecture must not be empty")
	}
	if got.OS == "windows" || got.OS == "linux" {
		if !got.Supported {
			t.Fatalf("%s should be supported", got.OS)
		}
	}
}
