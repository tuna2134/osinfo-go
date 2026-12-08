package domain

import (
	"flag"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

var updateGolden = flag.Bool("update", false, "rewrite the golden XML files")

const goldenDir = "testdata/golden"

const fixedUUID = "11111111-2222-3333-4444-555555555555"

var goldenCases = []struct {
	name string
	os   string
	opts Options
}{
	{
		name: "fedora34",
		os:   "fedora34",
		opts: Options{Name: "fedora34", UUID: fixedUUID},
	},
	{
		name: "win11",
		os:   "win11",
		opts: Options{Name: "win11", UUID: fixedUUID},
	},
	{
		name: "winxp",
		os:   "winxp",
		opts: Options{Name: "winxp", UUID: fixedUUID},
	},
	{
		name: "fedora34-aarch64",
		os:   "fedora34",
		opts: Options{Name: "fedora34", Arch: "aarch64", UUID: fixedUUID},
	},
	{
		name: "fedora34-headless",
		os:   "fedora34",
		opts: Options{Name: "fedora34", Graphics: GraphicsNone, UUID: fixedUUID},
	},
	{
		name: "fedora34-multinic",
		os:   "fedora34",
		opts: Options{
			Name: "fedora34",
			UUID: fixedUUID,
			Interfaces: []Interface{
				{Network: "lab", MTU: 1500, Queues: 2},
				{Bridge: "br0", Model: "e1000", VLANs: []uint{42}, LinkState: "down"},
			},
		},
	},
	{
		name: "fedora34-cdrom",
		os:   "fedora34",
		opts: Options{
			Name:     "fedora34",
			UUID:     fixedUUID,
			CDROM:    "/var/lib/libvirt/images/Fedora-Workstation-34.iso",
			DiskPath: "/var/lib/libvirt/images/fedora34.qcow2",
			Network:  "lab",
		},
	},
}

func TestGoldenDomainXML(t *testing.T) {
	db := testDB(t)
	for _, tc := range goldenCases {
		t.Run(tc.name, func(t *testing.T) {
			profile, err := New(db, tc.os, tc.opts)
			if err != nil {
				t.Fatalf("New: %v", err)
			}
			document, err := profile.XML()
			if err != nil {
				t.Fatalf("XML: %v", err)
			}

			golden := filepath.Join(goldenDir, tc.name+".xml")
			if *updateGolden {
				if err := os.MkdirAll(goldenDir, 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(golden, []byte(document), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			want, err := os.ReadFile(golden)
			if err != nil {
				t.Fatalf("reading golden file (run: go test ./domain -update): %v", err)
			}
			if document != string(want) {
				t.Fatalf("domain XML differs from %s\n%s", golden, diffFirstLine(string(want), document))
			}
			validateDomainXML(t, document)
		})
	}
}

func diffFirstLine(want, got string) string {
	wantLines := strings.Split(want, "\n")
	gotLines := strings.Split(got, "\n")
	for i := 0; i < len(wantLines) || i < len(gotLines); i++ {
		var w, g string
		if i < len(wantLines) {
			w = wantLines[i]
		}
		if i < len(gotLines) {
			g = gotLines[i]
		}
		if w != g {
			return verboseLine("want", i+1, w) + "\n" + verboseLine("got ", i+1, g)
		}
	}
	return "documents differ only in trailing data"
}

func verboseLine(prefix string, line int, value string) string {
	return prefix + " line " + itoa(line) + ": " + value
}

func itoa(value int) string {
	if value == 0 {
		return "0"
	}
	var digits []byte
	for value > 0 {
		digits = append([]byte{byte('0' + value%10)}, digits...)
		value /= 10
	}
	return string(digits)
}

// validateDomainXML checks the generated document against libvirt's official
// RNG schema when virt-xml-validate and the schema are installed.
func validateDomainXML(t *testing.T, document string) {
	t.Helper()
	binary, err := exec.LookPath("virt-xml-validate")
	if err != nil {
		t.Skip("virt-xml-validate is not installed")
	}
	if !hasLibvirtSchema() {
		t.Skip("libvirt domain schema is not installed")
	}
	path := filepath.Join(t.TempDir(), "domain.xml")
	if err := os.WriteFile(path, []byte(document), 0o644); err != nil {
		t.Fatal(err)
	}
	output, err := exec.Command(binary, path, "domain").CombinedOutput()
	if err != nil {
		t.Fatalf("virt-xml-validate rejected the document: %v\n%s", err, output)
	}
}

func hasLibvirtSchema() bool {
	for _, path := range []string{
		"/usr/share/libvirt/schemas/domain.rng",
		"/usr/local/share/libvirt/schemas/domain.rng",
	} {
		if _, err := os.Stat(path); err == nil {
			return true
		}
	}
	return false
}
