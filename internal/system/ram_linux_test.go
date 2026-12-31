//go:build linux
package system
import "testing"
func TestParseRAMUsagePercent(t *testing.T){got,err:=parseMemInfo("MemTotal: 1000 kB\nMemFree: 100 kB\nMemAvailable: 250 kB\n");if err!=nil{t.Fatal(err)};if got!=75{t.Fatalf("got %.2f, want 75",got)}}
