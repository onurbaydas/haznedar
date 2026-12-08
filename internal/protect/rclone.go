package protect

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"sort"
	"strconv"
	"strings"
)

// CloudAccount is a cloud storage account rclone talks to. Settings are rclone's own option
// names for the back end (https://rclone.org/docs/), e.g. s3: provider, access_key_id,
// secret_access_key, region, endpoint; b2: account, key; webdav: url, vendor, user, pass.
type CloudAccount struct {
	Name     string            `json:"name"`
	Type     string            `json:"type"`
	Settings map[string]string `json:"settings"`
}

func (c CloudAccount) Key() string { return c.Name }

// SkipTLSVerify ("true") accepts a server certificate that is not signed by a known authority,
// such as another Haznedar's own. rclone has it only as a command-line flag
// (--no-check-certificate), so it is not written to rclone's configuration.
const SkipTLSVerify = "skip_tls_verify"

// CloudTypes are the back ends offered, each with the options asked for and which of them are
// secret (never shown again). OAuth back ends take the token "rclone authorize" prints on a
// computer with a browser.
var CloudTypes = map[string]CloudType{
	"s3":        {Label: "Amazon S3 or S3-compatible (MinIO, Wasabi, Cloudflare R2, Garage …)", Options: []string{"provider", "access_key_id", "secret_access_key", "region", "endpoint", SkipTLSVerify}, Secret: []string{"secret_access_key"}},
	"b2":        {Label: "Backblaze B2", Options: []string{"account", "key"}, Secret: []string{"key"}},
	"webdav":    {Label: "WebDAV (Nextcloud, ownCloud …)", Options: []string{"url", "vendor", "user", "pass", SkipTLSVerify}, Secret: []string{"pass"}, Obscure: []string{"pass"}},
	"sftp":      {Label: "SFTP server", Options: []string{"host", "port", "user", "pass"}, Secret: []string{"pass"}, Obscure: []string{"pass"}},
	"drive":     {Label: "Google Drive", Options: []string{"scope", "token"}, Secret: []string{"token"}},
	"onedrive":  {Label: "Microsoft OneDrive", Options: []string{"token", "drive_id", "drive_type"}, Secret: []string{"token"}},
	"dropbox":   {Label: "Dropbox", Options: []string{"token"}, Secret: []string{"token"}},
	"azureblob": {Label: "Azure Blob Storage", Options: []string{"account", "key"}, Secret: []string{"key"}},
	"swift":     {Label: "OpenStack Swift", Options: []string{"auth", "user", "key", "tenant", "region"}, Secret: []string{"key"}},
}

// CloudType describes a back end.
type CloudType struct {
	Label   string   `json:"label"`
	Options []string `json:"options"`
	Secret  []string `json:"secret"`
	Obscure []string `json:"-"` // rclone wants these obscured in its config file
}

// Validate checks an account.
func (c CloudAccount) Validate() error {
	if !nameRE.MatchString(c.Name) {
		return fmt.Errorf("account name %q: lower-case letters, digits, - and _", c.Name)
	}
	t, ok := CloudTypes[c.Type]
	if !ok {
		return fmt.Errorf("unknown cloud type %q", c.Type)
	}
	allowed := map[string]bool{}
	for _, o := range t.Options {
		allowed[o] = true
	}
	for k, v := range c.Settings {
		if !allowed[k] {
			return fmt.Errorf("%s accounts have no setting %q", c.Type, k)
		}
		if strings.ContainsAny(v, "\n\r\x00") {
			return fmt.Errorf("setting %s cannot span lines", k)
		}
	}
	return nil
}

// Secret reports whether option o of type t is a secret.
func Secret(t, o string) bool {
	for _, s := range CloudTypes[t].Secret {
		if s == o {
			return true
		}
	}
	return false
}

// RcloneConfig writes the rclone configuration for the accounts (mode 0600), obscuring
// passwords the way rclone expects (rclone obscure).
func RcloneConfig(ctx context.Context, path string, accounts []CloudAccount) error {
	var b strings.Builder
	sort.Slice(accounts, func(i, j int) bool { return accounts[i].Name < accounts[j].Name })
	for _, a := range accounts {
		fmt.Fprintf(&b, "[%s]\ntype = %s\n", a.Name, a.Type)
		keys := make([]string, 0, len(a.Settings))
		for k := range a.Settings {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			v := a.Settings[k]
			if v == "" || k == SkipTLSVerify {
				continue
			}
			for _, o := range CloudTypes[a.Type].Obscure {
				if o == k {
					c := exec.CommandContext(ctx, "rclone", "obscure", "-")
					c.Stdin = strings.NewReader(v)
					ob, err2 := c.Output()
					if err2 != nil {
						return fmt.Errorf("rclone obscure: %v", err2)
					}
					v = strings.TrimSpace(string(ob))
				}
			}
			if a.Type == "s3" && k == "provider" && v == "" {
				v = "Other"
			}
			fmt.Fprintf(&b, "%s = %s\n", k, v)
		}
		b.WriteString("\n")
	}
	if err := os.WriteFile(path+".new", []byte(b.String()), 0o600); err != nil {
		return err
	}
	return os.Rename(path+".new", path)
}

// Rclone runs rclone with Haznedar's configuration.
type Rclone struct {
	Config   string
	Insecure bool // the account's server certificate is not checked (SkipTLSVerify)
}

func (r Rclone) cmd(ctx context.Context, a ...string) *exec.Cmd {
	pre := []string{"--config", r.Config}
	if r.Insecure {
		pre = append(pre, "--no-check-certificate")
	}
	c := exec.CommandContext(ctx, "rclone", append(pre, a...)...)
	c.Env = baseEnv()
	return c
}

// Test lists the top of an account, to check its settings.
func (r Rclone) Test(ctx context.Context, account string) error {
	c := r.cmd(ctx, "lsf", "--max-depth", "1", account+":")
	out, err := c.CombinedOutput()
	if err != nil {
		return fmt.Errorf("the cloud account does not work: %s", lastLine(string(out)))
	}
	return nil
}

// SyncResult is what a sync did.
type SyncResult struct {
	Bytes     int64
	Transfers int64
	Deletes   int64
	Errors    int64
}

// Run copies or mirrors between the share's folder and the cloud.
func (r Rclone) Run(ctx context.Context, s Sync, local string, log *Log) (SyncResult, error) {
	var res SyncResult
	remote := s.Remote + ":" + strings.TrimPrefix(s.Path, "/")
	src, dst := local, remote
	if s.Direction == "pull" {
		src, dst = remote, local
	}
	verb := "copy"
	if s.Mode == "mirror" {
		verb = "sync"
	}
	// --stats 0 would print no statistics at all; a long interval prints them once, at the end
	// (as a JSON object with a "stats" field), which is what the summary is made from.
	a := []string{verb, src, dst, "--use-json-log", "--stats", "24h", "--stats-log-level", "NOTICE", "-v",
		"--exclude", "/.zfs/**", "--exclude", "/.snapshots/**"}
	if s.BandwidthKB > 0 {
		a = append(a, "--bwlimit", strconv.Itoa(s.BandwidthKB)+"k")
	}
	if s.Mode == "mirror" && s.Direction == "pull" {
		// Never let an empty or wrong cloud folder empty the share in one go.
		a = append(a, "--max-delete", "1000")
	}
	c := r.cmd(ctx, a...)
	pr, err := c.StderrPipe()
	if err != nil {
		return res, err
	}
	if err := c.Start(); err != nil {
		return res, err
	}
	sc := bufio.NewScanner(pr)
	sc.Buffer(make([]byte, 1<<20), 1<<20)
	for sc.Scan() {
		line := sc.Bytes()
		var m struct {
			Msg   string `json:"msg"`
			Level string `json:"level"`
			Stats *struct {
				Bytes     int64 `json:"bytes"`
				Transfers int64 `json:"transfers"`
				Deletes   int64 `json:"deletes"`
				Errors    int64 `json:"errors"`
			} `json:"stats"`
		}
		if json.Unmarshal(line, &m) == nil {
			if m.Stats != nil {
				res = SyncResult{Bytes: m.Stats.Bytes, Transfers: m.Stats.Transfers, Deletes: m.Stats.Deletes, Errors: m.Stats.Errors}
				continue
			}
			if m.Level != "debug" {
				fmt.Fprintln(log, m.Level+": "+m.Msg)
			}
			continue
		}
		log.Write(append(line, '\n'))
	}
	if err := c.Wait(); err != nil {
		return res, fmt.Errorf("rclone %s failed (%s): %w", verb, lastLine(log.String()), err)
	}
	return res, nil
}
