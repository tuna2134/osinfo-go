package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func buildCLI(t *testing.T) string {
	t.Helper()
	if _, err := exec.LookPath("go"); err != nil {
		t.Skip("go toolchain is not available")
	}
	binary := filepath.Join(t.TempDir(), "osinfo-domain")
	cmd := exec.Command("go", "build", "-o", binary, ".")
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		t.Fatalf("building osinfo-domain: %v", err)
	}
	return binary
}

func runCLI(t *testing.T, binary string, args ...string) (stdout, stderr string, err error) {
	t.Helper()
	cmd := exec.Command(binary, args...)
	var out, errOut strings.Builder
	cmd.Stdout = &out
	cmd.Stderr = &errOut
	err = cmd.Run()
	return out.String(), errOut.String(), err
}

func TestCLI(t *testing.T) {
	binary := buildCLI(t)
	database := filepath.Join("..", "..", "testdata", "osinfo-db")

	t.Run("list", func(t *testing.T) {
		stdout, _, err := runCLI(t, binary, "list", "--osinfo-db", database, "--search", "fedora")
		if err != nil {
			t.Fatalf("list failed: %v", err)
		}
		for _, want := range []string{"fedora1", "fedora33", "fedora34", "Fedora 34"} {
			if !strings.Contains(stdout, want) {
				t.Errorf("list output does not contain %q:\n%s", want, stdout)
			}
		}
	})

	t.Run("show", func(t *testing.T) {
		stdout, _, err := runCLI(t, binary, "show", "--osinfo-db", database, "win11")
		if err != nil {
			t.Fatalf("show failed: %v", err)
		}
		for _, want := range []string{
			"id:",
			"Microsoft Windows 11",
			"efi only",
			"qemu-x86-q35",
			"resources:",
		} {
			if !strings.Contains(stdout, want) {
				t.Errorf("show output does not contain %q:\n%s", want, stdout)
			}
		}
	})

	t.Run("generate", func(t *testing.T) {
		stdout, stderr, err := runCLI(t, binary,
			"generate", "--osinfo-db", database,
			"fedora34",
			"--name", "demo",
			"--uuid", "11111111-2222-3333-4444-555555555555",
			"--memory", "3072",
		)
		if err != nil {
			t.Fatalf("generate failed: %v\n%s", err, stderr)
		}
		for _, want := range []string{
			"<?xml version=\"1.0\" encoding=\"UTF-8\"?>",
			"<domain type=\"kvm\">",
			"<name>demo</name>",
			"<uuid>11111111-2222-3333-4444-555555555555</uuid>",
			"<memory unit=\"MiB\">3072</memory>",
			"<target dev=\"vda\" bus=\"virtio\">",
			"<source network=\"default\">",
		} {
			if !strings.Contains(stdout, want) {
				t.Errorf("generated XML does not contain %q:\n%s", want, stdout)
			}
		}
		if !strings.Contains(stderr, "# vcpus: 1 (osinfo minimum resources)") {
			t.Errorf("notes were not printed to stderr:\n%s", stderr)
		}
	})

	t.Run("global db flag", func(t *testing.T) {
		stdout, _, err := runCLI(t, binary, "--osinfo-db", database, "generate", "winxp")
		if err != nil {
			t.Fatalf("generate with global --osinfo-db failed: %v", err)
		}
		if !strings.Contains(stdout, "<model type=\"vga\">") {
			t.Errorf("expected the vga video model for winxp:\n%s", stdout)
		}
	})

	t.Run("multiple nics", func(t *testing.T) {
		stdout, _, err := runCLI(t, binary, "generate", "--osinfo-db", database,
			"fedora34",
			"--uuid", "11111111-2222-3333-4444-555555555555",
			"--nic", "network=vps,mtu=1500,queues=2",
			"--nic", "bridge=br0,model=e1000,vlan=42,link=down",
		)
		if err != nil {
			t.Fatalf("generate with --nic failed: %v", err)
		}
		if got := strings.Count(stdout, "<interface "); got != 2 {
			t.Fatalf("interfaces = %d, want 2:\n%s", got, stdout)
		}
		for _, want := range []string{
			`<source network="vps">`,
			`<source bridge="br0">`,
			`<mtu size="1500">`,
			`<tag id="42">`,
			`<link state="down">`,
			`<model type="e1000">`,
		} {
			if !strings.Contains(stdout, want) {
				t.Errorf("generated XML does not contain %q:\n%s", want, stdout)
			}
		}
	})

	t.Run("invalid nic", func(t *testing.T) {
		_, stderr, err := runCLI(t, binary, "generate", "--osinfo-db", database, "--nic", "bogus=1", "fedora34")
		if err == nil {
			t.Fatal("expected a non-zero exit status")
		}
		if !strings.Contains(stderr, "unknown --nic field") {
			t.Errorf("unexpected error output: %s", stderr)
		}
	})

	t.Run("unknown os", func(t *testing.T) {
		_, stderr, err := runCLI(t, binary, "generate", "--osinfo-db", database, "no-such-os")
		if err == nil {
			t.Fatal("expected a non-zero exit status")
		}
		if !strings.Contains(stderr, "unknown operating system") {
			t.Errorf("unexpected error output: %s", stderr)
		}
	})

	t.Run("invalid option", func(t *testing.T) {
		_, stderr, err := runCLI(t, binary, "generate", "--osinfo-db", database, "--graphics", "xen", "fedora34")
		if err == nil {
			t.Fatal("expected a non-zero exit status")
		}
		if !strings.Contains(stderr, "invalid graphics") {
			t.Errorf("unexpected error output: %s", stderr)
		}
	})

	t.Run("output file", func(t *testing.T) {
		target := filepath.Join(t.TempDir(), "domain.xml")
		if _, stderr, err := runCLI(t, binary, "generate", "--osinfo-db", database, "-o", target, "fedora33"); err != nil {
			t.Fatalf("generate -o failed: %v\n%s", err, stderr)
		}
		data, err := os.ReadFile(target)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(data), "<name>fedora33</name>") {
			t.Errorf("written file looks wrong:\n%s", data)
		}
	})
}

func TestSplitGlobalOSInfoDB(t *testing.T) {
	cases := []struct {
		args []string
		rest []string
		path string
	}{
		{[]string{"list"}, []string{"list"}, ""},
		{[]string{"--osinfo-db", "/db", "list"}, []string{"list"}, "/db"},
		{[]string{"--osinfo-db=/db", "generate", "fedora34"}, []string{"generate", "fedora34"}, "/db"},
		{[]string{"generate", "--osinfo-db", "/db", "fedora34"}, []string{"generate", "--osinfo-db", "/db", "fedora34"}, ""},
	}
	for _, tc := range cases {
		rest, path := splitGlobalOSInfoDB(tc.args)
		if path != tc.path || strings.Join(rest, " ") != strings.Join(tc.rest, " ") {
			t.Errorf("splitGlobalOSInfoDB(%v) = %v, %q; want %v, %q", tc.args, rest, path, tc.rest, tc.path)
		}
	}
}
