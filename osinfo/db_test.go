package osinfo

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
)

const fixtureDB = "../testdata/osinfo-db"

func loadFixture(t *testing.T) *DB {
	t.Helper()
	db, err := Load(fixtureDB)
	if err != nil {
		t.Fatalf("Load(%q): %v", fixtureDB, err)
	}
	if len(db.Warnings) > 0 {
		t.Fatalf("unexpected warnings while loading fixture: %v", db.Warnings)
	}
	return db
}

func mustLookup(t *testing.T, db *DB, query string) *OS {
	t.Helper()
	entry, err := db.Lookup(query)
	if err != nil {
		t.Fatalf("Lookup(%q): %v", query, err)
	}
	return entry
}

func TestLookup(t *testing.T) {
	db := loadFixture(t)

	cases := map[string]string{
		"fedora34":         "http://fedoraproject.org/fedora/34",
		"FEDORA34":         "http://fedoraproject.org/fedora/34",
		"Fedora 34":        "http://fedoraproject.org/fedora/34",
		"win11":            "http://microsoft.com/win/11",
		"Ubuntu 22.04 LTS": "http://ubuntu.com/ubuntu/22.04",
	}
	for query, want := range cases {
		if got := mustLookup(t, db, query).ID; got != want {
			t.Errorf("Lookup(%q) = %q, want %q", query, got, want)
		}
	}
}

func TestLookupUnknownSuggests(t *testing.T) {
	db := loadFixture(t)
	_, err := db.Lookup("fedor")
	if err == nil {
		t.Fatal("expected an error for an unknown OS")
	}
	if !strings.Contains(err.Error(), "fedora1") {
		t.Errorf("error does not suggest matching short ids: %v", err)
	}
}

func TestArches(t *testing.T) {
	db := loadFixture(t)
	cases := map[string][]string{
		"fedora34":   {"x86_64", "aarch64"},
		"winxp":      {"i686"},
		"win11":      {"x86_64", "aarch64"},
		"alpine3.19": {"x86_64"},
	}
	for query, want := range cases {
		got := mustLookup(t, db, query).Arches()
		if strings.Join(got, ",") != strings.Join(want, ",") {
			t.Errorf("%s arches = %v, want %v", query, got, want)
		}
	}
}

func TestResourcesWithoutInheritance(t *testing.T) {
	db := loadFixture(t)
	ubuntu := mustLookup(t, db, "ubuntu22.04")

	min := ubuntu.ResourcesFor(Minimum, "x86_64")
	if min.NCPUs != 1 || min.RAM != 2147483648 || min.Storage != 10737418240 {
		t.Errorf("ubuntu minimum resources = %+v", min)
	}
	recommended := ubuntu.ResourcesFor(Recommended, "x86_64")
	if recommended.NCPUs != 2 || recommended.RAM != 4294967296 || recommended.Storage != 26843545600 {
		t.Errorf("ubuntu recommended resources = %+v", recommended)
	}
}

func TestResourcesInheritance(t *testing.T) {
	db := loadFixture(t)

	// fedora34 declares <resources arch="all" inherit="true"/>, so every
	// value comes from the parent chain (fedora33 -> fedora1).
	fedora := mustLookup(t, db, "fedora34")
	min := fedora.ResourcesFor(Minimum, "x86_64")
	if min.NCPUs != 1 || min.RAM != 1073741824 || min.Storage != 10737418240 {
		t.Errorf("fedora34 minimum resources = %+v", min)
	}
	recommended := fedora.ResourcesFor(Recommended, "x86_64")
	if recommended.RAM != 2147483648 || recommended.Storage != 21474836480 {
		t.Errorf("fedora34 recommended resources = %+v", recommended)
	}

	// linux2022 inherits the resources of ubuntu 22.04.
	linux := mustLookup(t, db, "linux2022")
	inherited := linux.ResourcesFor(Recommended, "x86_64")
	if inherited.NCPUs != 2 || inherited.RAM != 4294967296 {
		t.Errorf("linux2022 recommended resources = %+v", inherited)
	}

	// Architectures the parent chain does not cover stay empty.
	if got := fedora.ResourcesFor(Recommended, "s390x"); !got.IsZero() {
		t.Errorf("fedora34 s390x resources = %+v, want zero", got)
	}
}

func TestResourcesWithoutInheritFlagAreNotFilled(t *testing.T) {
	db := loadFixture(t)
	// win10 has no resource element at all; inheritance is only triggered
	// by inherit="true", matching libosinfo.
	win10 := mustLookup(t, db, "win10")
	if got := win10.ResourcesFor(Recommended, "x86_64"); !got.IsZero() {
		t.Errorf("win10 resources = %+v, want zero", got)
	}
}

func TestDevicesInheritance(t *testing.T) {
	db := loadFixture(t)
	fedora := mustLookup(t, db, "fedora34")

	for _, device := range []string{"virtio-net", "virtio-block", "virtio-console", "qxl", "ich9-hda", "qemu-xhci"} {
		if !fedora.SupportsDeviceNamed(device) {
			t.Errorf("fedora34 should inherit device %q from its parents", device)
		}
	}
	if fedora.SupportsVirtio("video") {
		t.Error("fedora34 disables virtio1.0-gpu, but it is reported as supported")
	}
	if !fedora.SupportsVirtio("net") || !fedora.SupportsVirtio("block") {
		t.Error("fedora34 should support virtio net and block devices")
	}
}

func TestDevicesCanBeReEnabledByChild(t *testing.T) {
	db := loadFixture(t)
	ubuntu := mustLookup(t, db, "ubuntu22.04")
	if ubuntu.SupportsVirtio("video") {
		t.Fatal("ubuntu22.04 disables virtio1.0-gpu")
	}
	linux := mustLookup(t, db, "linux2022")
	if !linux.SupportsVirtio("video") {
		t.Fatal("linux2022 explicitly re-enables virtio1.0-gpu")
	}
	if !linux.SupportsVirtio("net") {
		t.Fatal("linux2022 should inherit virtio-net from ubuntu22.04")
	}
}

func TestDevicesWindowsChain(t *testing.T) {
	db := loadFixture(t)
	win11 := mustLookup(t, db, "win11")
	for _, device := range []string{"qemu-x86-q35", "qemu-xhci", "e1000e", "qxl"} {
		if !win11.SupportsDeviceNamed(device) {
			t.Errorf("win11 should inherit device %q", device)
		}
	}
	if win11.SupportsVirtio("net") || win11.SupportsVirtio("block") {
		t.Error("win11 must not advertise virtio net/block devices")
	}
}

func TestFirmware(t *testing.T) {
	db := loadFixture(t)

	win11 := mustLookup(t, db, "win11")
	if !win11.RequiresEFI("x86_64") {
		t.Error("win11 marks BIOS unsupported and EFI supported; RequiresEFI should be true")
	}
	if win11.SupportsFirmwareType("x86_64", "bios") {
		t.Error("win11 must not report BIOS support on x86_64")
	}
	if !win11.SupportsFirmwareType("x86_64", "efi") {
		t.Error("win11 must report EFI support on x86_64")
	}
	if win11.RequiresEFI("riscv64") {
		t.Error("win11 has no riscv64 firmware data; EFI must not be required")
	}

	fedora := mustLookup(t, db, "fedora34")
	if fedora.RequiresEFI("x86_64") {
		t.Error("fedora34 supports BIOS, EFI must not be required")
	}
	if !fedora.SupportsFirmwareType("x86_64", "efi") {
		t.Error("fedora34 declares EFI support for x86_64")
	}
}

func TestMediaAndInstallURL(t *testing.T) {
	db := loadFixture(t)
	fedora := mustLookup(t, db, "fedora34")
	if got := fedora.InstallURL("x86_64"); got != "https://example.invalid/fedora-34-x86_64.iso" {
		t.Errorf("InstallURL = %q", got)
	}
	if got := fedora.InstallURL("aarch64"); got != "https://example.invalid/fedora-34-aarch64.iso" {
		t.Errorf("InstallURL(aarch64) = %q", got)
	}
	if got := fedora.InstallURL("s390x"); got != "" {
		t.Errorf("InstallURL(s390x) = %q, want empty", got)
	}
	if len(fedora.Trees) != 1 || fedora.Trees[0].Arch != "x86_64" {
		t.Errorf("fedora34 trees = %+v", fedora.Trees)
	}
	if image, ok := fedora.CloudImageFor("x86_64"); ok {
		t.Errorf("fedora34 has no cloud image in the fixture, got %+v", image)
	}
}

func TestMergedFragments(t *testing.T) {
	db := loadFixture(t)
	win11 := mustLookup(t, db, "win11")
	if len(win11.Firmwares) != 3 {
		t.Errorf("win11 firmwares = %+v, want the 3 entries from the .d fragment", win11.Firmwares)
	}
	if win11.Name != "Microsoft Windows 11" || win11.Version != "11.0" {
		t.Errorf("fragment merge lost scalar fields: %+v", win11)
	}
	if win11.ShortID() != "win11" {
		t.Errorf("win11 short id = %q", win11.ShortID())
	}
}

func TestXMLSuffixHandling(t *testing.T) {
	db := loadFixture(t)
	alpine := mustLookup(t, db, "alpine3.19")
	if alpine.Name != "Alpine Linux 3.19" {
		t.Errorf("alpine name = %q", alpine.Name)
	}
	if got := alpine.ResourcesFor(Recommended, "x86_64"); !got.IsZero() {
		t.Errorf("alpine has no resource data, got %+v", got)
	}
}

func TestLoadBrokenFilesAreWarnings(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "os", "good.xml"), `<libosinfo><os id="good"><short-id>good</short-id><name>Good</name></os></libosinfo>`)
	writeFile(t, filepath.Join(dir, "os", "broken.xml"), `<libosinfo><os id="broken"`)
	db, err := Load(dir)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if len(db.OSes) != 1 || db.OSes[0].ID != "good" {
		t.Errorf("loaded OSes = %+v", db.OSes)
	}
	if len(db.Warnings) == 0 {
		t.Error("expected a warning for the broken file")
	}
}

func TestLoadWithoutOSFails(t *testing.T) {
	dir := t.TempDir()
	if _, err := Load(dir); err == nil {
		t.Fatal("expected an error when no osinfo database is present")
	}
}

func TestNormalizeArch(t *testing.T) {
	cases := map[string]string{
		"":        "all",
		"amd64":   "x86_64",
		"arm64":   "aarch64",
		"i386":    "i686",
		"i586":    "i686",
		"x86_64":  "x86_64",
		"aarch64": "aarch64",
	}
	for input, want := range cases {
		if got := NormalizeArch(input); got != want {
			t.Errorf("NormalizeArch(%q) = %q, want %q", input, got, want)
		}
	}
}

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestFirmwareInheritanceAndMasking(t *testing.T) {
	db := loadFixture(t)

	// fedora34 inherits x86_64 EFI support from fedora1 (two levels up).
	fedora34 := mustLookup(t, db, "fedora34")
	if !fedora34.SupportsFirmwareType("x86_64", "efi") {
		t.Error("fedora34 should inherit EFI support from fedora1")
	}

	// fedora35 masks the inherited entry with supported="false".
	fedora35 := mustLookup(t, db, "fedora35")
	if fedora35.SupportsFirmwareType("x86_64", "efi") {
		t.Error("fedora35 disables x86_64 EFI, the inherited entry must be masked")
	}
	// aarch64 EFI comes from fedora34's own declaration and is not masked.
	if !fedora35.SupportsFirmwareType("aarch64", "efi") {
		t.Error("fedora35 should still inherit aarch64 EFI support")
	}
}

func TestLoadFS(t *testing.T) {
	fsys := fstest.MapFS{
		"db/os/example.xml":        &fstest.MapFile{Data: []byte(`<libosinfo version="0.0.1"><os id="http://example.com/os/1"><short-id>ex1</short-id><name>Example OS</name><family>linux</family><distro>example</distro></os></libosinfo>`)},
		"db/device/virtio-net.xml": &fstest.MapFile{Data: []byte(`<libosinfo version="0.0.1"><device id="http://pcisig.com/pci/1af4/1000"><name>virtio-net</name><class>net</class></device></libosinfo>`)},
	}
	db, err := LoadFS(fsys, "db")
	if err != nil {
		t.Fatalf("LoadFS: %v", err)
	}
	entry, err := db.Lookup("ex1")
	if err != nil {
		t.Fatalf("Lookup: %v", err)
	}
	if entry.Name != "Example OS" {
		t.Errorf("name = %q", entry.Name)
	}
	if len(db.Devices) != 1 {
		t.Errorf("devices = %d, want 1", len(db.Devices))
	}

	// The same loading path is used for an embed.FS / os.DirFS tree.
	diskDB, err := LoadFS(os.DirFS(fixtureDB), ".")
	if err != nil {
		t.Fatalf("LoadFS(os.DirFS): %v", err)
	}
	if len(diskDB.OSes) == 0 {
		t.Error("no OSes loaded from os.DirFS")
	}
}

func TestLoadEmptyPath(t *testing.T) {
	if _, err := Load(""); err == nil {
		t.Error("expected an error for an empty path")
	}
}
