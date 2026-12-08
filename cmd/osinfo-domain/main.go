// Command osinfo-domain generates libvirt domain XML from the libosinfo
// operating system database.
package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"text/tabwriter"

	"github.com/tuna2134/osinfo-go/domain"
	"github.com/tuna2134/osinfo-go/osinfo"
)

const version = "0.1.0"

// globalDBPath is set by a --osinfo-db option given before the subcommand.
var globalDBPath string

func main() {
	args, path := splitGlobalOSInfoDB(os.Args[1:])
	globalDBPath = path
	if len(args) == 0 {
		usage(os.Stderr)
		os.Exit(2)
	}
	command := args[0]
	args = args[1:]

	var err error
	switch command {
	case "list":
		err = runList(args)
	case "show":
		err = runShow(args)
	case "generate":
		err = runGenerate(args)
	case "version":
		fmt.Printf("osinfo-domain %s\n", version)
	case "help", "-h", "--help":
		usage(os.Stdout)
	default:
		fmt.Fprintf(os.Stderr, "unknown command %q\n\n", command)
		usage(os.Stderr)
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "osinfo-domain: %v\n", err)
		os.Exit(1)
	}
}

func usage(w io.Writer) {
	fmt.Fprintf(w, `osinfo-domain %s - generate libvirt domain XML from an osinfo database

Usage:
  osinfo-domain list   [options]              list known operating systems
  osinfo-domain show   <os> [options]         show the osinfo data of an OS
  osinfo-domain generate <os> [options]       write a libvirt domain XML

Common options:
  --osinfo-db DIR   osinfo database root (default: $OSINFO_DB_DIR or /usr/share/osinfo)

Generate options:
  --name NAME           domain name (default: OS short id)
  --domain-type TYPE    libvirt domain type (default: kvm)
  --uuid UUID           domain UUID (default: random)
  --mac ADDRESS         MAC address (default: derived from the UUID)
  --arch ARCH           guest architecture (default: x86_64 when supported)
  --cpu MODEL           host-passthrough (default), host-model, maximum, or a named model
  --machine TYPE        machine type (default: from osinfo, pc/virt/...)
  --firmware MODE       auto, bios or efi
  --secure-boot MODE    auto, on or off
  --tpm MODE            auto, on or off
  --memory MiB          guest memory in MiB (default: osinfo recommendation)
  --vcpus N             number of vCPUs (default: osinfo recommendation)
  --disk PATH           system disk image (default: /var/lib/libvirt/images/<name>.qcow2)
  --disk-size GiB       system disk size in GiB (default: osinfo recommendation)
  --disk-format FORMAT  disk format (default: from the image extension)
  --cdrom PATH          attach installation media
  --network NAME        libvirt network (default: default)
  --bridge NAME         connect to a bridge instead of a libvirt network
  --nic SPEC            NIC (repeatable), e.g. network=vps,model=virtio,mtu=1500
                        fields: network,bridge,portgroup,model,mac,mtu,vlan,target,link,queues
  --model MODEL         override the NIC model
  --video MODEL         override the video model
  --graphics TYPE       auto, spice, vnc or none
  --sound MODEL         auto, none or a libvirt sound model
  --emulator PATH       QEMU binary
  --no-virtio           avoid virtio devices
  -o, --output FILE     write the XML to FILE instead of stdout

Examples:
  osinfo-domain list --family linux --search fedora
  osinfo-domain show fedora34
  osinfo-domain generate fedora34 --name web --memory 4096 --cdrom /isos/fedora.iso
  osinfo-domain generate win11 -o win11.xml
`, version)
}

// dbFlags are the options shared by all subcommands.
type dbFlags struct {
	path string
}

func (f *dbFlags) register(fs *flag.FlagSet) {
	fs.StringVar(&f.path, "osinfo-db", defaultDBPath(), "osinfo database root")
}

func (f *dbFlags) load() (*osinfo.DB, error) {
	db, err := osinfo.Load(f.path)
	if err != nil {
		return nil, err
	}
	for _, warning := range db.Warnings {
		fmt.Fprintf(os.Stderr, "# warning: %s\n", warning)
	}
	return db, nil
}

// reorderArgs moves positional arguments behind the flags so that flags may
// appear before or after the OS name, as users expect from virt-install style
// commands.  The standard flag package stops parsing at the first positional
// argument.
func reorderArgs(fs *flag.FlagSet, args []string) []string {
	var flags, positional []string
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if arg == "--" {
			positional = append(positional, args[i+1:]...)
			break
		}
		if len(arg) > 1 && arg[0] == '-' {
			flags = append(flags, arg)
			name := strings.TrimLeft(arg, "-")
			if strings.ContainsRune(name, '=') {
				continue
			}
			f := fs.Lookup(name)
			if f == nil {
				continue
			}
			if boolFlag, ok := f.Value.(interface{ IsBoolFlag() bool }); ok && boolFlag.IsBoolFlag() {
				continue
			}
			if i+1 < len(args) {
				i++
				flags = append(flags, args[i])
			}
			continue
		}
		positional = append(positional, arg)
	}
	return append(flags, positional...)
}

// splitGlobalOSInfoDB extracts a --osinfo-db option placed before the
// subcommand name so that both "osinfo-domain --osinfo-db DIR generate OS" and
// "osinfo-domain generate --osinfo-db DIR OS" work.
func splitGlobalOSInfoDB(args []string) ([]string, string) {
	path := ""
	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch {
		case arg == "--osinfo-db" && i+1 < len(args):
			path = args[i+1]
			i++
		case strings.HasPrefix(arg, "--osinfo-db="):
			path = strings.TrimPrefix(arg, "--osinfo-db=")
		default:
			return args[i:], path
		}
	}
	return nil, path
}

func defaultDBPath() string {
	if globalDBPath != "" {
		return globalDBPath
	}
	if path := strings.TrimSpace(os.Getenv("OSINFO_DB_DIR")); path != "" {
		return path
	}
	for _, path := range []string{"/usr/share/osinfo", "/usr/local/share/osinfo"} {
		if info, err := os.Stat(path); err == nil && info.IsDir() {
			return path
		}
	}
	if home, err := os.UserHomeDir(); err == nil {
		path := filepath.Join(home, ".local", "share", "osinfo")
		if info, err := os.Stat(path); err == nil && info.IsDir() {
			return path
		}
	}
	return "/usr/share/osinfo"
}

func runList(args []string) error {
	fs := flag.NewFlagSet("list", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	var common dbFlags
	common.register(fs)
	family := fs.String("family", "", "only OSes of this family")
	distro := fs.String("distro", "", "only OSes of this distro")
	arch := fs.String("arch", "", "only OSes supporting this architecture")
	search := fs.String("search", "", "substring match on short id or name")
	if err := fs.Parse(reorderArgs(fs, args)); err != nil {
		return err
	}

	db, err := common.load()
	if err != nil {
		return err
	}
	w := tabwriter.NewWriter(os.Stdout, 0, 4, 2, ' ', 0)
	fmt.Fprintln(w, "SHORT-ID\tNAME\tFAMILY\tARCHES")
	for _, entry := range db.OSes {
		if *family != "" && !strings.EqualFold(entry.Family, *family) {
			continue
		}
		if *distro != "" && !strings.EqualFold(entry.Distro, *distro) {
			continue
		}
		if *arch != "" && !entry.SupportsArch(osinfo.NormalizeArch(*arch)) {
			continue
		}
		if *search != "" {
			needle := strings.ToLower(*search)
			if !strings.Contains(strings.ToLower(entry.ShortID()), needle) &&
				!strings.Contains(strings.ToLower(entry.Name), needle) {
				continue
			}
		}
		name := entry.Name
		if name == "" {
			name = "-"
		}
		arches := entry.Arches()
		sort.Strings(arches)
		fmt.Fprintf(w, "%s\t%s\t%s\t%s\n", entry.ShortID(), name, entry.Family, strings.Join(arches, ","))
	}
	return w.Flush()
}

func runShow(args []string) error {
	fs := flag.NewFlagSet("show", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	var common dbFlags
	common.register(fs)
	if err := fs.Parse(reorderArgs(fs, args)); err != nil {
		return err
	}
	if fs.NArg() != 1 {
		return errors.New("show needs exactly one OS name")
	}
	db, err := common.load()
	if err != nil {
		return err
	}
	entry, err := db.Lookup(fs.Arg(0))
	if err != nil {
		return err
	}

	w := tabwriter.NewWriter(os.Stdout, 0, 4, 2, ' ', 0)
	field := func(name, value string) {
		if value != "" {
			fmt.Fprintf(w, "%s:\t%s\n", name, value)
		}
	}
	field("id", entry.ID)
	field("short-id", strings.Join(entry.ShortIDs, ", "))
	field("name", entry.Name)
	field("version", entry.Version)
	field("family", entry.Family)
	field("distro", entry.Distro)
	field("vendor", entry.Vendor)
	field("released", entry.ReleaseDate)
	field("eol", entry.EOLDate)
	field("arches", strings.Join(entry.Arches(), ", "))
	field("parents", strings.Join(entry.ParentIDs(), ", "))
	field("firmware", firmwareSummary(entry))
	if err := w.Flush(); err != nil {
		return err
	}

	printedResources := false
	for _, arch := range entry.Arches() {
		for _, level := range []osinfo.ResourceLevel{osinfo.Minimum, osinfo.Recommended, osinfo.Maximum, osinfo.NetworkInstall} {
			set := entry.ResourcesFor(level, arch)
			if set.IsZero() {
				continue
			}
			if !printedResources {
				fmt.Println("\nresources:")
				printedResources = true
			}
			fmt.Printf("  %-9s %-15s %s\n", arch, level.String(), describeResourceSet(set))
		}
	}

	if devices := entry.Devices(); len(devices) > 0 {
		fmt.Printf("\ndevices (%d):\n", len(devices))
		for _, device := range devices {
			fmt.Printf("  %-27s %s\n", device.Name, device.Class)
		}
	}

	if len(entry.Media) > 0 {
		fmt.Println("\nmedia:")
		for _, media := range entry.Media {
			if media.URL != "" {
				fmt.Printf("  %-9s %s\n", media.Arch, media.URL)
			}
		}
	}
	if len(entry.Trees) > 0 {
		fmt.Println("\ntrees:")
		for _, tree := range entry.Trees {
			if tree.URL != "" {
				fmt.Printf("  %-9s %s\n", tree.Arch, tree.URL)
			}
		}
	}
	return nil
}

func firmwareSummary(entry *osinfo.OS) string {
	var parts []string
	for _, arch := range entry.Arches() {
		bios := entry.SupportsFirmwareType(arch, "bios")
		efi := entry.SupportsFirmwareType(arch, "efi")
		switch {
		case efi && !bios:
			parts = append(parts, arch+": efi only")
		case efi:
			parts = append(parts, arch+": bios, efi")
		default:
			parts = append(parts, arch+": bios")
		}
	}
	if len(parts) == 0 {
		return "bios (no osinfo data)"
	}
	return strings.Join(parts, "; ")
}

func describeResourceSet(set osinfo.ResourceSet) string {
	var parts []string
	if set.NCPUs > 0 {
		parts = append(parts, fmt.Sprintf("%d vCPU", set.NCPUs))
	}
	if set.RAM > 0 {
		parts = append(parts, humanBytes(set.RAM)+" RAM")
	}
	if set.Storage > 0 {
		parts = append(parts, humanBytes(set.Storage)+" disk")
	}
	if len(parts) == 0 {
		return "-"
	}
	return strings.Join(parts, ", ")
}

func runGenerate(args []string) error {
	fs := flag.NewFlagSet("generate", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	var common dbFlags
	common.register(fs)

	var opts domain.Options
	fs.StringVar(&opts.Name, "name", "", "domain name")
	fs.StringVar(&opts.DomainType, "domain-type", "kvm", "libvirt domain type")
	fs.StringVar(&opts.UUID, "uuid", "", "domain UUID")
	fs.StringVar(&opts.MAC, "mac", "", "MAC address of the primary interface")
	fs.StringVar(&opts.Arch, "arch", "", "guest architecture")
	fs.StringVar(&opts.CPUModel, "cpu", "host-passthrough", "CPU model")
	fs.StringVar(&opts.Machine, "machine", "", "machine type")
	fs.StringVar(&opts.Firmware, "firmware", "auto", "auto, bios or efi")
	fs.StringVar(&opts.SecureBoot, "secure-boot", "auto", "auto, on or off")
	fs.StringVar(&opts.TPM, "tpm", "auto", "auto, on or off")
	memory := fs.Uint64("memory", 0, "guest memory in MiB")
	fs.IntVar(&opts.VCPUs, "vcpus", 0, "number of vCPUs")
	fs.StringVar(&opts.DiskPath, "disk", "", "system disk image")
	diskSize := fs.Uint64("disk-size", 0, "system disk size in GiB")
	fs.StringVar(&opts.DiskFormat, "disk-format", "", "system disk format")
	fs.StringVar(&opts.CDROM, "cdrom", "", "installation media")
	fs.StringVar(&opts.Network, "network", "", "libvirt network name")
	fs.StringVar(&opts.Bridge, "bridge", "", "bridge name")
	var nics nicList
	fs.Var(&nics, "nic", "NIC spec (repeatable)")
	fs.StringVar(&opts.NICModel, "model", "", "NIC model")
	fs.StringVar(&opts.VideoModel, "video", "", "video model")
	fs.StringVar(&opts.Graphics, "graphics", "auto", "auto, spice, vnc or none")
	fs.StringVar(&opts.SoundModel, "sound", "", "sound model")
	fs.StringVar(&opts.Emulator, "emulator", "", "QEMU binary")
	fs.BoolVar(&opts.NoVirtio, "no-virtio", false, "avoid virtio devices")
	output := fs.String("output", "", "write the XML to this file")
	fs.StringVar(output, "o", "", "write the XML to this file (shorthand)")

	if err := fs.Parse(reorderArgs(fs, args)); err != nil {
		return err
	}
	if fs.NArg() != 1 {
		return errors.New("generate needs exactly one OS name")
	}

	opts.Memory = *memory << 20
	opts.DiskSize = *diskSize << 30
	opts.Interfaces = []domain.Interface(nics)

	db, err := common.load()
	if err != nil {
		return err
	}
	profile, err := domain.New(db, fs.Arg(0), opts)
	if err != nil {
		return err
	}
	document, err := profile.XML()
	if err != nil {
		return err
	}
	for _, note := range profile.Notes {
		fmt.Fprintf(os.Stderr, "# %s\n", note)
	}

	if *output == "" || *output == "-" {
		_, err = io.WriteString(os.Stdout, document)
		return err
	}
	if err := os.WriteFile(*output, []byte(document), 0o644); err != nil {
		return err
	}
	fmt.Fprintf(os.Stderr, "# wrote %s\n", *output)
	return nil
}

// nicList implements flag.Value for repeatable --nic options.
type nicList []domain.Interface

func (n *nicList) String() string {
	parts := make([]string, 0, len(*n))
	for _, nic := range *n {
		parts = append(parts, fmt.Sprintf("network=%s,bridge=%s,mac=%s", nic.Network, nic.Bridge, nic.MAC))
	}
	return strings.Join(parts, ";")
}

func (n *nicList) Set(value string) error {
	var nic domain.Interface
	for _, field := range strings.Split(value, ",") {
		field = strings.TrimSpace(field)
		if field == "" {
			continue
		}
		key, raw, ok := strings.Cut(field, "=")
		if !ok {
			return fmt.Errorf("invalid --nic field %q (want key=value)", field)
		}
		key = strings.ToLower(strings.TrimSpace(key))
		raw = strings.TrimSpace(raw)
		number := func() (uint, error) {
			parsed, err := strconv.ParseUint(raw, 10, 32)
			if err != nil {
				return 0, fmt.Errorf("invalid --nic %s value %q", key, raw)
			}
			return uint(parsed), nil
		}
		switch key {
		case "network":
			nic.Network = raw
		case "bridge":
			nic.Bridge = raw
		case "portgroup":
			nic.PortGroup = raw
		case "model":
			nic.Model = raw
		case "mac":
			nic.MAC = raw
		case "mtu":
			value, err := number()
			if err != nil {
				return err
			}
			nic.MTU = value
		case "vlan":
			value, err := number()
			if err != nil {
				return err
			}
			nic.VLANs = append(nic.VLANs, value)
		case "target":
			nic.TargetDev = raw
		case "link":
			nic.LinkState = raw
		case "queues":
			value, err := number()
			if err != nil {
				return err
			}
			nic.Queues = value
		default:
			return fmt.Errorf("unknown --nic field %q", key)
		}
	}
	if nic.Network == "" && nic.Bridge == "" {
		nic.Network = "default"
	}
	*n = append(*n, nic)
	return nil
}

func humanBytes(value uint64) string {
	const unit = 1024
	if value < unit {
		return fmt.Sprintf("%d B", value)
	}
	units := []string{"KiB", "MiB", "GiB", "TiB"}
	size := float64(value)
	idx := -1
	for size >= unit && idx < len(units)-1 {
		size /= unit
		idx++
	}
	return fmt.Sprintf("%.4g %s", size, units[idx])
}
