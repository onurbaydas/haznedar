// Package fsacl builds the commands that change POSIX ACLs on a whole share.
package fsacl

import "strings"

// Tree returns a command that runs "setfacl op spec" on path and everything below it, like
// setfacl -R, except for what must not be changed:
//   - snapshots (.snapshots of Btrfs shares, .zfs of ZFS datasets): they are read-only, and a
//     snapshot must keep the permissions it was taken with;
//   - symbolic links: setfacl would change the file the link points to, which may be outside
//     the share.
//
// Folders get the whole spec; files get it without the default ("d:") entries, which only
// folders can have (setfacl -R leaves them out the same way).
func Tree(path, op, spec string) []string {
	cmd := []string{"find", path,
		"(", "-path", path + "/.snapshots", "-o", "-path", path + "/.zfs", ")", "-prune",
		"-o", "-type", "d", "-exec", "setfacl", op, spec, "{}", "+"}
	if f := fileSpec(spec); f != "" {
		cmd = append(cmd, "-o", "-type", "f", "-exec", "setfacl", op, f, "{}", "+")
	}
	return cmd
}

func fileSpec(spec string) string {
	var keep []string
	for _, e := range strings.Split(spec, ",") {
		if e != "" && !strings.HasPrefix(e, "d:") && !strings.HasPrefix(e, "default:") {
			keep = append(keep, e)
		}
	}
	return strings.Join(keep, ",")
}
