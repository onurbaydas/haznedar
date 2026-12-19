package services

import (
	"strings"
	"testing"
)

func TestOpenRCScripts(t *testing.T) {
	w := webdavOpenRC("/usr/local/bin/haznedar")
	for _, want := range []string{"#!/sbin/openrc-run\n", "supervisor=supervise-daemon\n", "command='/usr/local/bin/haznedar'\n", "command_args='webdav'\n", "\tneed net localmount\n"} {
		if !strings.Contains(w, want) {
			t.Errorf("webdav: missing %q in:\n%s", want, w)
		}
	}
	if strings.Contains(w, "command_user") || strings.Contains(w, "start_pre") {
		t.Errorf("webdav runs as root with nothing before it:\n%s", w)
	}
	s := s3OpenRC(&S3{Port: 9000}, "/srv/haznedar/data/o'k", "/var/lib/haznedar")
	for _, want := range []string{
		"command_user='" + S3User + ":" + S3User + "'\n",
		"checkpath -d -m 0700 -o " + S3User + ":" + S3User + " /run/haznedar-s3\n",
		"'/var/lib/haznedar/tls.crt' '/var/lib/haznedar/tls.key' /run/haznedar-s3/ || return 1\n",
		"\tset -a\n\t. '" + S3Env + "'\n\tset +a\n",
		// command_args is evaluated again by openrc-run: the share path stays one word.
		`command_args='--port :9000 --cert /run/haznedar-s3/tls.crt --key /run/haznedar-s3/tls.key posix '\''/srv/haznedar/data/o'\''\'\'''\''k'\'''`,
		"stop_post() {\n\trm -rf /run/haznedar-s3\n}\n",
	} {
		if !strings.Contains(s, want) {
			t.Errorf("s3: missing %q in:\n%s", want, s)
		}
	}
	if strings.Contains(s, "SECRET") {
		t.Errorf("keys in the script:\n%s", s)
	}
}
