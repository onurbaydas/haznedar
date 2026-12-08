package app

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/onurbaydas/haznedar/internal/iscsi"
	"github.com/onurbaydas/haznedar/internal/jobs"
	"github.com/onurbaydas/haznedar/internal/monitor"
	"github.com/onurbaydas/haznedar/internal/protect"
	"github.com/onurbaydas/haznedar/internal/shares"
	"github.com/onurbaydas/haznedar/internal/snapshots"
	"github.com/onurbaydas/haznedar/internal/storage"
)

// ConfigFormat names Haznedar's settings file, so a wrong file is refused early.
const ConfigFormat = "haznedar-config"

// Config is Haznedar's settings in one file: what was set up, not the data. It moves a setup
// to a reinstalled or another server. Pools are listed for reference only: their disks are
// adopted on the new server (Storage → Adopt), never created from a file.
type Config struct {
	Format      string                 `json:"format"`
	Version     int                    `json:"version"`
	Haznedar    string                 `json:"haznedar"`
	Host        string                 `json:"host"`
	Created     time.Time              `json:"created"`
	Secrets     bool                   `json:"secrets"` // passwords and keys are in the file
	Pools       []storage.Pool         `json:"pools,omitempty"`
	Shares      []shares.Share         `json:"shares,omitempty"`
	Policies    []snapshots.Policy     `json:"snapshotPolicies,omitempty"`
	Services    []serviceConf          `json:"services,omitempty"`
	Tasks       []protect.Task         `json:"tasks,omitempty"`
	Cloud       []protect.CloudAccount `json:"cloudAccounts,omitempty"`
	Volumes     []iscsi.Volume         `json:"iscsi,omitempty"`
	Notify      *monitor.Settings      `json:"notify,omitempty"`
	Maintenance *monitor.Maintenance   `json:"maintenance,omitempty"`
}

// ExportConfig collects the settings. Without secrets, passwords and keys are left out: the
// file can be kept anywhere, and they are typed again after an import.
func (a *App) ExportConfig(secrets bool) Config {
	c := Config{Format: ConfigFormat, Version: 1, Haznedar: Version, Host: hostname(), Created: time.Now().UTC(), Secrets: secrets,
		Pools: a.pools().List(), Shares: a.Shares(), Policies: a.snapPolicies().List(), Services: a.serviceColl().List(),
		Tasks: a.taskColl().List(), Cloud: a.cloudColl().List(), Volumes: a.iscsiColl().List()}
	if s, ok := a.notifyColl().Get("notify"); ok {
		c.Notify = &s
	}
	if m, ok := a.maintColl().Get("maintenance"); ok {
		c.Maintenance = &m
	}
	if secrets {
		return c
	}
	for i := range c.Tasks {
		c.Tasks[i], _ = strip(c.Tasks[i])
	}
	for i, x := range c.Cloud {
		st := map[string]string{}
		for k, v := range x.Settings {
			if !protect.Secret(x.Type, k) {
				st[k] = v
			}
		}
		c.Cloud[i].Settings = st
	}
	for i, s := range c.Services {
		m := map[string]any{}
		_ = json.Unmarshal(s.Settings, &m)
		for _, k := range append(serviceSecrets[s.ID], "secretKey") {
			delete(m, k)
		}
		c.Services[i].Settings, _ = json.Marshal(m)
	}
	for i := range c.Volumes {
		c.Volumes[i].CHAPPassword = ""
	}
	if c.Notify != nil {
		n := *c.Notify
		n.Email.Password = ""
		n.Webhooks = append([]monitor.Webhook(nil), n.Webhooks...)
		for i := range n.Webhooks {
			n.Webhooks[i].Token = ""
		}
		c.Notify = &n
	}
	return c
}

// ImportStep is what happened to one item of an imported file.
type ImportStep struct {
	What    string `json:"what"`
	Result  string `json:"result"` // done, skipped, failed
	Message string `json:"message,omitempty"`
}

// ImportConfig applies a settings file, one item at a time, through the same checks and
// changes as the web interface. Anything that exists already is left as it is; an item that
// fails does not stop the others. Nothing is ever deleted.
func (a *App) ImportConfig(ctx context.Context, c Config, user string) ([]ImportStep, error) {
	if c.Format != ConfigFormat {
		return nil, userErr("this is not a Haznedar settings file")
	}
	if c.Version > 1 {
		return nil, userErr("this settings file is from a newer Haznedar (format %d); update Haznedar first", c.Version)
	}
	var out []ImportStep
	add := func(what string, err error, skipped string) {
		switch {
		case skipped != "":
			out = append(out, ImportStep{What: what, Result: "skipped", Message: skipped})
		case err != nil:
			out = append(out, ImportStep{What: what, Result: "failed", Message: err.Error()})
		default:
			out = append(out, ImportStep{What: what, Result: "done"})
		}
	}
	wait := func(j *jobs.Job, err error) error {
		if err != nil || j == nil {
			return err
		}
		for {
			cur, ok := a.Jobs.Get(j.ID)
			if !ok {
				return nil
			}
			if cur.Status != jobs.Running {
				if cur.Result != nil && !cur.Result.OK {
					return fmt.Errorf("%s", cur.Result.Error)
				}
				return nil
			}
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(500 * time.Millisecond):
			}
		}
	}

	if c.Notify != nil {
		if _, ok := a.notifyColl().Get("notify"); ok {
			add("alert settings", nil, "already set here")
		} else {
			add("alert settings", a.SaveNotifySettings(*c.Notify), "")
		}
	}
	if c.Maintenance != nil {
		if _, ok := a.maintColl().Get("maintenance"); ok {
			add("maintenance schedule", nil, "already set here")
		} else {
			add("maintenance schedule", a.SaveMaintenance(*c.Maintenance), "")
		}
	}
	for _, x := range c.Cloud {
		what := "cloud account " + x.Name
		if _, ok := a.cloudColl().Get(x.Name); ok {
			add(what, nil, "exists already")
			continue
		}
		add(what, a.SaveCloudAccount(ctx, x), "")
	}
	pools := map[string]bool{}
	for _, p := range a.pools().List() {
		pools[p.Name] = true
	}
	for _, p := range c.Pools {
		if !pools[p.Name] {
			add("pool "+p.Name, nil, "not on this server: adopt its disks (Storage → Adopt existing) or create it, then import again")
		}
	}
	for _, s := range c.Shares {
		what := "share " + s.Name
		if _, ok := a.Share(s.Name); ok {
			add(what, nil, "exists already")
			continue
		}
		if !pools[s.Pool] {
			add(what, nil, "its pool "+s.Pool+" is not here")
			continue
		}
		add(what, wait(a.SaveShare(ctx, s, user, true)), "")
	}
	for _, p := range c.Policies {
		what := "snapshot schedule of " + p.Share
		if _, ok := a.Share(p.Share); !ok {
			add(what, nil, "the share is not here")
			continue
		}
		if _, ok := a.snapPolicies().Get(p.Key()); ok {
			add(what, nil, "already set here")
			continue
		}
		add(what, a.snapPolicies().Put(p), "")
	}
	for _, s := range c.Services {
		what := "service " + s.ID
		if !s.Enabled {
			continue
		}
		if cur, ok := a.serviceColl().Get(s.ID); ok && cur.Enabled {
			add(what, nil, "on already")
			continue
		}
		add(what, wait(a.SaveService(ctx, s.ID, true, s.Settings, user)), "")
	}
	for _, t := range c.Tasks {
		what := "task " + t.Name
		if _, ok := a.taskColl().Get(t.ID); ok {
			add(what, nil, "exists already")
			continue
		}
		add(what, wait(a.SaveTask(ctx, t, user)), "")
	}
	for _, v := range c.Volumes {
		what := "iSCSI volume " + v.Name
		if _, ok := a.iscsiColl().Get(v.Name); ok {
			add(what, nil, "exists already")
			continue
		}
		add(what, nil, "volumes are not recreated from a file: their data would be new and empty. Create the volume again if it is wanted")
	}
	return out, nil
}
