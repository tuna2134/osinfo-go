package osinfo

import (
	"os"
	"testing"
)

// TestLoadRealDatabase runs against a real osinfo-db tree when OSINFO_DB_DIR
// points at one (either an installed /usr/share/osinfo or a git checkout).
func TestLoadRealDatabase(t *testing.T) {
	dir := os.Getenv("OSINFO_DB_DIR")
	if dir == "" {
		t.Skip("OSINFO_DB_DIR is not set")
	}

	db, err := Load(dir)
	if err != nil {
		t.Fatalf("Load(%q): %v", dir, err)
	}
	t.Logf("loaded %d operating systems and %d devices from %s", len(db.OSes), len(db.Devices), db.Path)
	for _, warning := range db.Warnings {
		t.Errorf("warning: %s", warning)
	}

	for _, query := range []string{"fedora34", "win11", "centos7", "ubuntu22.04", "alpinelinux3.19", "freebsd13.2"} {
		os, err := db.Lookup(query)
		if err != nil {
			// Older database snapshots may not know every OS, but the
			// parser must never fail because of that.
			t.Logf("lookup %q: %v", query, err)
			continue
		}
		t.Logf("%s: %s (%s), %d devices, arches %v", query, os.Name, os.ID, len(os.Devices()), os.Arches())
	}
}
