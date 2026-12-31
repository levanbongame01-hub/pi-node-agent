package pinode

import "testing"

func TestSyncState(t *testing.T) {
	tests := []struct{ name string; core, ingest uint64; want string }{
		{"both zero", 0, 0, "catching_up"},
		{"equal", 100, 100, "synced"},
		{"within five", 100, 95, "synced"},
		{"behind", 100, 94, "syncing"},
		{"ahead", 94, 100, "syncing"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := syncState(tt.core, tt.ingest); got != tt.want { t.Fatalf("syncState(%d,%d) = %q, want %q", tt.core, tt.ingest, got, tt.want) }
		})
	}
}
