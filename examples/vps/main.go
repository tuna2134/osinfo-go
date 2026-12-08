// Command vps shows how a Go VPS control plane renders libvirt domain XML for
// a new instance with osinfo-go.
//
// The osinfo database is immutable once loaded, so a service loads it once at
// start-up and renders one domain per instance; rendering is safe to call from
// many goroutines.
//
// Run it with an osinfo database:
//
//	OSINFO_DB_DIR=/usr/share/osinfo go run ./examples/vps
package main

import (
	"fmt"
	"log"
	"os"

	"github.com/tuna2134/osinfo-go/domain"
	"github.com/tuna2134/osinfo-go/osinfo"
)

type instance struct {
	name      string
	osID      string
	uuid      string
	memoryGiB uint64
	vcpus     int
}

func main() {
	db, err := osinfo.Load(os.Getenv("OSINFO_DB_DIR"))
	if err != nil {
		log.Fatalf("loading osinfo database: %v (set OSINFO_DB_DIR)", err)
	}

	instances := []instance{
		{name: "vps-1001", osID: "debian12", uuid: "6f1c8b1e-3a2d-4f6b-9c1e-2a7d4e5f6a7b", memoryGiB: 2, vcpus: 2},
		{name: "vps-1002", osID: "fedora34", uuid: "8e2f0c3a-4b5d-4e6f-8a9b-0c1d2e3f4a5b", memoryGiB: 4, vcpus: 4},
	}

	for _, inst := range instances {
		profile, err := domain.New(db, inst.osID, domain.Options{
			Name:     inst.name,
			UUID:     inst.uuid,
			Memory:   inst.memoryGiB << 30,
			VCPUs:    inst.vcpus,
			DiskPath: "/srv/vps/" + inst.name + ".qcow2",
			Interfaces: []domain.Interface{
				// Public NIC on the "public" libvirt network, with
				// vhost multiqueue matching the vCPU count.
				{Network: "public", MTU: 1500, Queues: uint(inst.vcpus)},
				// Private NIC on a bridge, tagged with VLAN 42.
				{Bridge: "br-private", VLANs: []uint{42}},
			},
			// MAC addresses are derived from the UUID and NIC index,
			// so re-defining the same guest keeps its addresses.
		})
		if err != nil {
			log.Fatalf("%s: %v", inst.name, err)
		}
		document, err := profile.XML()
		if err != nil {
			log.Fatalf("%s: %v", inst.name, err)
		}

		// In a real control plane the document is passed straight to
		// libvirt:
		//
		//	go-libvirt:  dom, err := conn.DomainDefineXML(ctx, document)
		//	libvirt-go:  dom, err := conn.DomainDefineXML(document)
		//
		// The document is complete and does not need post-processing.
		fmt.Fprintf(os.Stderr, "--- %s (%s) ---\n", inst.name, inst.osID)
		fmt.Print(document)
	}
}
