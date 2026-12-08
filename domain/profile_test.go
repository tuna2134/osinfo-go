package domain

import (
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/tuna2134/osinfo-go/osinfo"
)

func testDB(t *testing.T) *osinfo.DB {
	t.Helper()
	db, err := osinfo.Load(filepath.Join("..", "testdata", "osinfo-db"))
	if err != nil {
		t.Fatalf("loading fixture database: %v", err)
	}
	return db
}

func newProfile(t *testing.T, query string, opts Options) *Profile {
	t.Helper()
	profile, err := New(testDB(t), query, opts)
	if err != nil {
		t.Fatalf("New(%q): %v", query, err)
	}
	return profile
}

func TestProfileFedora34(t *testing.T) {
	p := newProfile(t, "fedora34", Options{})

	checks := []struct {
		name string
		got  any
		want any
	}{
		{"arch", p.Arch, "x86_64"},
		{"machine", p.Machine, "q35"},
		{"firmware", p.Firmware, FirmwareBIOS},
		{"secure boot", p.SecureBoot, false},
		{"tpm", p.TPM, false},
		{"vcpus", p.VCPUs, 1},
		{"memory", p.Memory, uint64(2 << 30)},
		{"disk size", p.DiskSize, uint64(20 << 30)},
		{"disk bus", p.DiskBus, "virtio"},
		{"nic model", p.NICModel, "virtio"},
		{"video", p.VideoModel, "qxl"},
		{"sound", p.SoundModel, "ich9"},
		{"graphics", p.Graphics, GraphicsSpice},
		{"usb controller", p.USBController, "qemu-xhci"},
		{"virtio net", p.VirtioNet, true},
		{"virtio disk", p.VirtioDisk, true},
		{"virtio balloon", p.VirtioBalloon, true},
		{"virtio rng", p.VirtioRNG, true},
		{"virtio console", p.VirtioConsole, true},
		{"virtio gpu", p.VirtioGPU, false},
		{"name", p.Name, "fedora34"},
	}
	for _, check := range checks {
		if check.got != check.want {
			t.Errorf("%s = %v, want %v", check.name, check.got, check.want)
		}
	}

	notes := strings.Join(p.Notes, "\n")
	for _, want := range []string{
		"memory: 2 GiB (osinfo recommended resources)",
		"vcpus: 1 (osinfo minimum resources)",
		"disk: 20 GiB (osinfo recommended resources)",
		"machine: q35 (advertised by osinfo)",
	} {
		if !strings.Contains(notes, want) {
			t.Errorf("notes do not mention %q:\n%s", want, notes)
		}
	}
}

func TestProfileWindows11(t *testing.T) {
	p := newProfile(t, "win11", Options{})

	if p.Firmware != FirmwareEFI {
		t.Errorf("firmware = %q, want EFI", p.Firmware)
	}
	if !p.SecureBoot {
		t.Error("secure boot should be enabled for Windows 11")
	}
	if !p.TPM {
		t.Error("TPM should be enabled for Windows 11")
	}
	if p.Machine != "q35" {
		t.Errorf("machine = %q, want q35", p.Machine)
	}
	if p.Memory != 4<<30 || p.VCPUs != 2 || p.DiskSize != 64<<30 {
		t.Errorf("resources = %d bytes / %d vcpus / %d bytes", p.Memory, p.VCPUs, p.DiskSize)
	}
	if p.DiskBus != "sata" || p.CDROMBus != "sata" {
		t.Errorf("disk bus = %q, cdrom bus = %q", p.DiskBus, p.CDROMBus)
	}
	if p.NICModel != "e1000e" {
		t.Errorf("nic model = %q, want e1000e", p.NICModel)
	}
	if p.VirtioNet || p.VirtioDisk {
		t.Error("Windows 11 must not use virtio devices")
	}
	if p.VideoModel != "qxl" || p.SoundModel != "ich9" {
		t.Errorf("video = %q, sound = %q", p.VideoModel, p.SoundModel)
	}
}

func TestProfileWindowsXP(t *testing.T) {
	p := newProfile(t, "winxp", Options{})
	if p.Arch != "i686" {
		t.Errorf("arch = %q, want i686", p.Arch)
	}
	if p.Machine != "pc" {
		t.Errorf("machine = %q, want pc", p.Machine)
	}
	if p.DiskBus != "ide" || p.CDROMBus != "ide" {
		t.Errorf("disk bus = %q, cdrom bus = %q", p.DiskBus, p.CDROMBus)
	}
	if p.NICModel != "e1000" || p.SoundModel != "ac97" || p.VideoModel != "vga" {
		t.Errorf("nic/video/sound = %q/%q/%q", p.NICModel, p.VideoModel, p.SoundModel)
	}
	if p.Memory != 512<<20 || p.VCPUs != 1 {
		t.Errorf("resources = %d bytes, %d vcpus", p.Memory, p.VCPUs)
	}
}

func TestProfileVirtioGPUReEnabled(t *testing.T) {
	p := newProfile(t, "linux2022", Options{})
	if !p.VirtioGPU {
		t.Fatal("linux2022 re-enables virtio1.0-gpu")
	}
	if p.VideoModel != "virtio" {
		t.Errorf("video = %q, want virtio", p.VideoModel)
	}
	// ubuntu 22.04 has no qxl in the fixture, and recommended resources are
	// inherited through the chain.
	if p.Memory != 4<<30 || p.VCPUs != 2 || p.DiskSize != 25<<30 {
		t.Errorf("resources = %d bytes / %d vcpus / %d bytes", p.Memory, p.VCPUs, p.DiskSize)
	}
}

func TestProfileAarch64(t *testing.T) {
	p := newProfile(t, "fedora34", Options{Arch: "aarch64"})
	if p.Arch != "aarch64" || p.Machine != "virt" {
		t.Errorf("arch/machine = %q/%q", p.Arch, p.Machine)
	}
	if p.DiskBus != "virtio" {
		t.Errorf("disk bus = %q", p.DiskBus)
	}
	if p.CDROMBus != "sata" {
		t.Errorf("cdrom bus = %q, want sata on aarch64", p.CDROMBus)
	}
}

func TestProfileDefaultResourcesWithoutData(t *testing.T) {
	p := newProfile(t, "alpine3.19", Options{})
	if p.Memory != DefaultMemory || p.VCPUs != 1 || p.DiskSize != DefaultDiskSize {
		t.Errorf("fallback resources = %d bytes / %d vcpus / %d bytes", p.Memory, p.VCPUs, p.DiskSize)
	}
	notes := strings.Join(p.Notes, "\n")
	if !strings.Contains(notes, "no osinfo resource data") {
		t.Errorf("notes should explain the fallback:\n%s", notes)
	}
}

func TestProfileOverrides(t *testing.T) {
	p := newProfile(t, "fedora34", Options{
		Memory:     768 << 20,
		VCPUs:      4,
		DiskSize:   100 << 30,
		DiskPath:   "/tmp/custom.img",
		DiskFormat: "raw",
		CDROM:      "/tmp/install.iso",
		Network:    "lab",
		NICModel:   "e1000",
		VideoModel: "virtio",
		SoundModel: "none",
		Graphics:   GraphicsVNC,
		SecureBoot: "off",
	})
	if p.Memory != 768<<20 || p.VCPUs != 4 || p.DiskSize != 100<<30 {
		t.Errorf("overrides ignored: %+v", p)
	}
	if p.DiskPath != "/tmp/custom.img" || p.DiskFormat != "raw" {
		t.Errorf("disk overrides ignored: %q %q", p.DiskPath, p.DiskFormat)
	}
	if p.NICModel != "e1000" || p.VideoModel != "virtio" || p.SoundModel != "" {
		t.Errorf("device overrides ignored: %q %q %q", p.NICModel, p.VideoModel, p.SoundModel)
	}
	if p.Graphics != GraphicsVNC {
		t.Errorf("graphics = %q", p.Graphics)
	}
	notes := strings.Join(p.Notes, "\n")
	if !strings.Contains(notes, "below the osinfo minimum") {
		t.Errorf("notes should warn about undersized memory:\n%s", notes)
	}
}

func TestProfileNoVirtio(t *testing.T) {
	p := newProfile(t, "fedora34", Options{NoVirtio: true})
	if p.VirtioNet || p.VirtioDisk || p.VirtioBalloon || p.VirtioRNG {
		t.Errorf("--no-virtio still enables virtio devices: %+v", p)
	}
	if p.DiskBus != "sata" || p.NICModel != "e1000e" {
		t.Errorf("disk bus = %q, nic = %q", p.DiskBus, p.NICModel)
	}
}

func TestProfileGraphicsNone(t *testing.T) {
	p := newProfile(t, "fedora34", Options{Graphics: GraphicsNone})
	if p.VideoModel != "" {
		t.Errorf("video model = %q, want none", p.VideoModel)
	}
	domainXML := p.Domain()
	if len(domainXML.Devices.Graphics) != 0 {
		t.Error("graphics device must not be generated")
	}
	if len(domainXML.Devices.Inputs) != 0 {
		t.Error("tablet input must not be generated without graphics")
	}
	for _, channel := range domainXML.Devices.Channels {
		if channel.Source != nil && channel.Source.SpiceVMC != nil {
			t.Error("spice channel must not be generated without graphics")
		}
	}
}

func TestProfileDefaultNameAndUUID(t *testing.T) {
	p := newProfile(t, "ubuntu22.04", Options{})
	if p.Name != "ubuntu22.04" {
		t.Errorf("name = %q", p.Name)
	}
	if len(p.UUID) != 36 || p.UUID[14] != '4' {
		t.Errorf("UUID %q is not a version 4 UUID", p.UUID)
	}

	explicit := newProfile(t, "win7", Options{Name: "my vm (test)", UUID: "11111111-2222-3333-4444-555555555555"})
	if explicit.Name != "my vm (test)" {
		t.Errorf("explicit name = %q", explicit.Name)
	}
	if explicit.UUID != "11111111-2222-3333-4444-555555555555" {
		t.Errorf("explicit UUID = %q", explicit.UUID)
	}
}

func TestProfileInvalidOptions(t *testing.T) {
	db := testDB(t)
	for _, opts := range []Options{
		{Firmware: "coreboot"},
		{Graphics: "xen"},
		{SecureBoot: "maybe"},
		{TPM: "maybe"},
	} {
		if _, err := New(db, "fedora34", opts); err == nil {
			t.Errorf("New accepted invalid options %+v", opts)
		}
	}
	if _, err := New(db, "does-not-exist", Options{}); err == nil {
		t.Error("New accepted an unknown OS")
	}
}

func TestProfileUnsupportedArchIsWarned(t *testing.T) {
	p := newProfile(t, "winxp", Options{Arch: "aarch64"})
	if p.Arch != "aarch64" {
		t.Errorf("arch = %q", p.Arch)
	}
	if !strings.Contains(strings.Join(p.Notes, "\n"), "not listed by osinfo") {
		t.Errorf("expected an arch warning, got %v", p.Notes)
	}
}

func TestProfileStableMAC(t *testing.T) {
	uuid := "6f1c8b1e-3a2d-4f6b-9c1e-2a7d4e5f6a7b"
	first := newProfile(t, "fedora34", Options{UUID: uuid})
	second := newProfile(t, "fedora34", Options{UUID: uuid})
	if first.MAC != second.MAC {
		t.Fatalf("MAC is not stable for the same UUID: %q vs %q", first.MAC, second.MAC)
	}
	if !regexp.MustCompile(`^52:54:00(:[0-9a-f]{2}){3}$`).MatchString(first.MAC) {
		t.Errorf("derived MAC %q does not use the QEMU prefix", first.MAC)
	}

	other := newProfile(t, "fedora34", Options{UUID: "8e2f0c3a-4b5d-4e6f-8a9b-0c1d2e3f4a5b"})
	if other.MAC == first.MAC {
		t.Error("different UUIDs should produce different MAC addresses")
	}
}

func TestProfileExplicitMAC(t *testing.T) {
	p := newProfile(t, "fedora34", Options{MAC: "52-54-00-AA-BB-CC"})
	if p.MAC != "52:54:00:aa:bb:cc" {
		t.Errorf("MAC = %q, want 52:54:00:aa:bb:cc", p.MAC)
	}
	domainXML := p.Domain()
	if len(domainXML.Devices.Interfaces) != 1 {
		t.Fatalf("interfaces = %d, want 1", len(domainXML.Devices.Interfaces))
	}
	if got := domainXML.Devices.Interfaces[0].MAC.Address; got != p.MAC {
		t.Errorf("interface MAC = %q, want %q", got, p.MAC)
	}

	if _, err := New(testDB(t), "fedora34", Options{MAC: "not-a-mac"}); err == nil {
		t.Error("New accepted an invalid MAC address")
	}
}

func TestProfileDomainType(t *testing.T) {
	p := newProfile(t, "fedora34", Options{DomainType: "qemu"})
	if p.DomainType != "qemu" || p.Domain().Type != "qemu" {
		t.Errorf("domain type = %q / %q, want qemu", p.DomainType, p.Domain().Type)
	}
	if got := newProfile(t, "fedora34", Options{}).DomainType; got != "kvm" {
		t.Errorf("default domain type = %q, want kvm", got)
	}
}

func TestProfileCPUModel(t *testing.T) {
	// The default keeps the current host CPU (fastest, matches virt-install).
	byDefault := newProfile(t, "fedora34", Options{})
	if byDefault.CPUModel != "host-passthrough" || byDefault.Domain().CPU.Mode != "host-passthrough" {
		t.Errorf("default CPU model = %q / mode = %q", byDefault.CPUModel, byDefault.Domain().CPU.Mode)
	}

	hostModel := newProfile(t, "fedora34", Options{CPUModel: "host-model"})
	if hostModel.Domain().CPU.Mode != "host-model" {
		t.Errorf("host-model mode = %q", hostModel.Domain().CPU.Mode)
	}

	// Named models are emitted as mode="custom", which keeps the guest CPU
	// identical across hosts and therefore survives live migration.
	named := newProfile(t, "fedora34", Options{CPUModel: "Skylake-Client"})
	cpu := named.Domain().CPU
	if cpu.Mode != "custom" || cpu.Model == nil || cpu.Model.Value != "Skylake-Client" {
		t.Errorf("named CPU = %+v", cpu)
	}
}

func TestProfileMultipleInterfaces(t *testing.T) {
	uuid := "6f1c8b1e-3a2d-4f6b-9c1e-2a7d4e5f6a7b"
	opts := Options{UUID: uuid, Interfaces: []Interface{
		{Network: "vps", MTU: 1500, Queues: 2},
		{Bridge: "br0", Model: "e1000", VLANs: []uint{42}, TargetDev: "vnet7", LinkState: "down",
			Inbound: &Bandwidth{Average: 12500000, Peak: 25000000, Burst: 5000000}},
	}}
	profile := newProfile(t, "fedora34", opts)

	if len(profile.Interfaces) != 2 {
		t.Fatalf("interfaces = %d, want 2", len(profile.Interfaces))
	}
	if profile.Interfaces[0].MAC == profile.Interfaces[1].MAC {
		t.Error("interfaces must get distinct MAC addresses")
	}
	if profile.MAC != profile.Interfaces[0].MAC {
		t.Errorf("Profile.MAC = %q, want the first interface MAC %q", profile.MAC, profile.Interfaces[0].MAC)
	}
	// Stable across regenerations.
	again := newProfile(t, "fedora34", opts)
	if again.Interfaces[0].MAC != profile.Interfaces[0].MAC || again.Interfaces[1].MAC != profile.Interfaces[1].MAC {
		t.Error("interface MAC addresses are not stable for the same UUID")
	}

	domainXML := profile.Domain()
	if len(domainXML.Devices.Interfaces) != 2 {
		t.Fatalf("domain interfaces = %d, want 2", len(domainXML.Devices.Interfaces))
	}
	first := domainXML.Devices.Interfaces[0]
	if first.Source.Network == nil || first.Source.Network.Network != "vps" {
		t.Errorf("first interface source = %+v", first.Source)
	}
	if first.Model.Type != "virtio" || first.MTU == nil || first.MTU.Size != 1500 {
		t.Errorf("first interface model/MTU = %+v / %+v", first.Model, first.MTU)
	}
	if first.Driver == nil || first.Driver.Queues != 2 || first.Driver.Name != "vhost" {
		t.Errorf("first interface driver = %+v", first.Driver)
	}

	second := domainXML.Devices.Interfaces[1]
	if second.Source.Bridge == nil || second.Source.Bridge.Bridge != "br0" {
		t.Errorf("second interface source = %+v", second.Source)
	}
	if second.Model.Type != "e1000" {
		t.Errorf("second interface model = %q", second.Model.Type)
	}
	if second.VLan == nil || len(second.VLan.Tags) != 1 || second.VLan.Tags[0].ID != 42 {
		t.Errorf("second interface vlan = %+v", second.VLan)
	}
	if second.Target == nil || second.Target.Dev != "vnet7" {
		t.Errorf("second interface target = %+v", second.Target)
	}
	if second.Link == nil || second.Link.State != "down" {
		t.Errorf("second interface link = %+v", second.Link)
	}
	if second.Bandwidth == nil || second.Bandwidth.Inbound == nil || *second.Bandwidth.Inbound.Average != 12500000 {
		t.Errorf("second interface bandwidth = %+v", second.Bandwidth)
	}
}

func TestProfileInterfaceValidation(t *testing.T) {
	db := testDB(t)
	cases := map[string]Options{
		"network and bridge":        {Interfaces: []Interface{{Network: "a", Bridge: "b"}}},
		"legacy and interfaces":     {Network: "a", Interfaces: []Interface{{Network: "b"}}},
		"duplicate MAC":             {Interfaces: []Interface{{MAC: "52:54:00:aa:bb:cc"}, {MAC: "52:54:00:AA:BB:CC"}}},
		"invalid MAC":               {Interfaces: []Interface{{MAC: "nope"}}},
		"invalid link state":        {Interfaces: []Interface{{LinkState: "sideways"}}},
		"multiqueue on e1000":       {Interfaces: []Interface{{Model: "e1000", Queues: 4}}},
		"invalid VLAN":              {Interfaces: []Interface{{VLANs: []uint{4095}}}},
		"bandwidth without average": {Interfaces: []Interface{{Inbound: &Bandwidth{Peak: 1000}}}},
	}
	for name, opts := range cases {
		if _, err := New(db, "fedora34", opts); err == nil {
			t.Errorf("%s: New accepted the invalid interface configuration", name)
		}
	}

	// A bridge interface with a VLAN is fine, as is an explicit MAC.
	p := newProfile(t, "fedora34", Options{Interfaces: []Interface{{Bridge: "br0", MAC: "52-54-00-AA-BB-CC", VLANs: []uint{10, 20}}}})
	if p.Interfaces[0].MAC != "52:54:00:aa:bb:cc" {
		t.Errorf("MAC = %q", p.Interfaces[0].MAC)
	}
	if len(p.Domain().Devices.Interfaces[0].VLan.Tags) != 2 {
		t.Error("expected two VLAN tags")
	}
}
