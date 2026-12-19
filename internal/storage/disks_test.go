package storage

import (
	"os"
	"testing"
)

func TestParseLsblkDebian13(t *testing.T) {
	b, err := os.ReadFile("testdata/lsblk-debian13.json")
	if err != nil {
		t.Fatal(err)
	}
	disks, err := parseLsblk(b, map[string]string{"vdb": "/dev/disk/by-id/virtio-HZLAB-deb13-B"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]Disk{}
	for _, d := range disks {
		got[d.Name] = d
	}
	if _, ok := got["sr0"]; ok {
		t.Fatal("CD-ROM listed as a disk")
	}
	if got["vda"].State != DiskInUse {
		t.Fatalf("system disk: %+v", got["vda"])
	}
	for _, n := range []string{"vdb", "vdc", "vdd"} {
		if got[n].State != DiskFree || got[n].Kind != "virtual" {
			t.Fatalf("%s: %+v", n, got[n])
		}
	}
	if got["vdb"].DevPath() != "/dev/disk/by-id/virtio-HZLAB-deb13-B" {
		t.Fatal("by-id path not preferred")
	}
}

// util-linux 2.32 (AlmaLinux 8): no path or pttype, sizes and booleans as strings.
func TestParseLsblkAlma8(t *testing.T) {
	b, err := os.ReadFile("testdata/lsblk-alma8.json")
	if err != nil {
		t.Fatal(err)
	}
	disks, err := parseLsblk(b, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]Disk{}
	for _, d := range disks {
		got[d.Name] = d
	}
	if got["vda"].State != DiskInUse || got["vda"].Path != "/dev/vda" {
		t.Fatalf("system disk: %+v", got["vda"])
	}
	for _, n := range []string{"vdb", "vdc", "vdd"} {
		if d := got[n]; d.State != DiskFree || d.Path != "/dev/"+n || d.Size != 4<<30 || !d.Rotational {
			t.Fatalf("%s: %+v", n, d)
		}
	}
}

func TestClassifyMembersAndData(t *testing.T) {
	js := `{"blockdevices":[
	{"name":"sda","path":"/dev/sda","type":"disk","size":100,"rota":"1","rm":"0","ro":"0","fstype":"zfs_member","label":"tank","mountpoint":null},
	{"name":"sdb","path":"/dev/sdb","type":"disk","size":100,"rota":true,"rm":false,"ro":false,"pttype":"gpt","children":[
	  {"name":"sdb1","path":"/dev/sdb1","type":"part","size":90,"fstype":"ntfs","label":"Photos","mountpoint":null}]},
	{"name":"sdc","path":"/dev/sdc","type":"disk","size":100,"rota":true,"rm":false,"ro":false,"children":[
	  {"name":"md0","path":"/dev/md0","type":"raid1","size":90,"fstype":"ext4","mountpoint":"/srv/data"}]},
	{"name":"sdd","path":"/dev/sdd","type":"disk","size":100,"rota":true,"rm":false,"ro":false,"children":[
	  {"name":"sdd2","path":"/dev/sdd2","type":"part","size":90,"fstype":"swap","mountpoint":"[SWAP]"}]}
	]}`
	disks, err := parseLsblk([]byte(js), nil, map[string]bool{"/dev/sdd2": true})
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]DiskState{"sda": DiskMember, "sdb": DiskData, "sdc": DiskInUse, "sdd": DiskInUse}
	for _, d := range disks {
		if d.State != want[d.Name] {
			t.Errorf("%s: %s (%s), want %s", d.Name, d.State, d.Reason, want[d.Name])
		}
	}
}
