package domain

import (
	"os"
	"testing"

	"github.com/tuna2134/osinfo-go/osinfo"
)

func realDB(t *testing.T) *osinfo.DB {
	t.Helper()
	dir := os.Getenv("OSINFO_DB_DIR")
	if dir == "" {
		t.Skip("OSINFO_DB_DIR is not set")
	}
	db, err := osinfo.Load(dir)
	if err != nil {
		t.Fatalf("Load(%q): %v", dir, err)
	}
	for _, warning := range db.Warnings {
		t.Logf("osinfo warning: %s", warning)
	}
	return db
}

// TestRealDatabaseSamples builds domains for a representative set of OSes and
// validates them against libvirt's schema.
func TestRealDatabaseSamples(t *testing.T) {
	db := realDB(t)

	cases := []struct {
		os   string
		opts Options
	}{
		{"fedora34", Options{}},
		{"fedora34", Options{Arch: "aarch64"}},
		{"win11", Options{}},
		{"win7", Options{}},
		{"winxp", Options{}},
		{"centos7", Options{}},
		{"ubuntu22.04", Options{}},
		{"debian12", Options{}},
		{"alpinelinux3.19", Options{}},
		{"freebsd13.2", Options{}},
		{"rhel9.0", Options{}},
		{"opensuse15.5", Options{}},
	}
	for _, tc := range cases {
		tc := tc
		t.Run(tc.os+"-"+tc.opts.Arch, func(t *testing.T) {
			if _, err := db.Lookup(tc.os); err != nil {
				t.Skipf("OS %q is not part of this osinfo database snapshot: %v", tc.os, err)
			}
			profile, err := New(db, tc.os, tc.opts)
			if err != nil {
				t.Fatalf("New(%q): %v", tc.os, err)
			}
			document, err := profile.XML()
			if err != nil {
				t.Fatalf("XML(%q): %v", tc.os, err)
			}
			t.Logf("%s: arch=%s machine=%s firmware=%s disk=%s nic=%s video=%s",
				tc.os, profile.Arch, profile.Machine, profile.Firmware,
				profile.DiskBus, profile.NICModel, profile.VideoModel)
			validateDomainXML(t, document)
		})
	}
}

// TestRealDatabaseAllProfiles makes sure every OS entry of a real database can
// be turned into a domain without errors or panics.
func TestRealDatabaseAllProfiles(t *testing.T) {
	db := realDB(t)
	if testing.Short() {
		t.Skip("skipping in short mode")
	}
	for _, entry := range db.OSes {
		profile, err := New(db, entry.ID, Options{})
		if err != nil {
			t.Errorf("New(%q): %v", entry.ID, err)
			continue
		}
		document, err := profile.XML()
		if err != nil {
			t.Errorf("XML(%q): %v", entry.ID, err)
			continue
		}
		if document == "" {
			t.Errorf("empty XML for %q", entry.ID)
		}
	}
}
