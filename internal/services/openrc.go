package services

import (
	"fmt"
	"strings"
)

// The OpenRC counterparts of the systemd units Haznedar writes for its own services, for
// systems run by OpenRC (Alpine). supervise-daemon restarts the program when it exits, as
// Restart=on-failure does; its output goes to the system log (logger), so no log file is left
// behind.

// openrcService returns an init script that runs command as user (root when empty). pre runs
// first, as root, in start_pre.
func openrcService(name, description, command, args, user, pre string, needs []string) string {
	b := &strings.Builder{}
	fmt.Fprintf(b, `#!/sbin/openrc-run
# Written by Haznedar; removed when the service is turned off.
description=%s
supervisor=supervise-daemon
command=%s
command_args=%s
output_logger="logger -t %s -p daemon.info"
error_logger="logger -t %s -p daemon.err"
respawn_delay=3
respawn_max=0
`, shq(description), shq(command), shq(args), name, name)
	if user != "" {
		fmt.Fprintf(b, "command_user=%s\n", shq(user+":"+user))
	}
	fmt.Fprintf(b, "\ndepend() {\n\tneed net localmount\n\tafter firewall haznedar %s\n}\n", strings.Join(needs, " "))
	if pre != "" {
		fmt.Fprintf(b, "\nstart_pre() {\n%s}\n", pre)
	}
	return b.String()
}

// openrcPath is the init script of a service Haznedar names by its systemd unit.
func openrcPath(unit string) string { return "/etc/init.d/" + strings.TrimSuffix(unit, ".service") }

func shq(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" }

func webdavOpenRC(binary string) string {
	return openrcService("haznedar-webdav", "Haznedar WebDAV", binary, "webdav", "", "", nil)
}

// s3OpenRC runs the gateway as its own account with a copy of Haznedar's certificate in a
// runtime directory only that account can read, as the systemd unit does. The keys come from
// the environment file, read in start_pre (supervise-daemon passes the environment on), so they
// do not appear in the process list.
func s3OpenRC(x *S3, root, stateDir string) string {
	pre := fmt.Sprintf(`	checkpath -d -m 0700 -o %[1]s:%[1]s /run/haznedar-s3
	install -m 0400 -o %[1]s -g %[1]s %[2]s %[3]s /run/haznedar-s3/ || return 1
	set -a
	. %[4]s
	set +a
`, S3User, shq(stateDir+"/tls.crt"), shq(stateDir+"/tls.key"), shq(S3Env))
	args := fmt.Sprintf("--port :%d --cert /run/haznedar-s3/tls.crt --key /run/haznedar-s3/tls.key posix %s", x.Port, shq(root))
	return openrcService("haznedar-s3", "Haznedar S3 object storage (Versity Gateway "+versityVersion+")", VersityBin, args, S3User, pre, nil) +
		"\nstop_post() {\n\trm -rf /run/haznedar-s3\n}\n"
}
