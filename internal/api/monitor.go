package api

import (
	"fmt"
	"net/http"
	"strings"

	"github.com/onurbaydas/haznedar/internal/app"
	"github.com/onurbaydas/haznedar/internal/monitor"
)

func init() { registerModule((*Server).monitorRoutes) }

func (s *Server) monitorRoutes(m *http.ServeMux, g func(http.HandlerFunc) http.HandlerFunc) {
	m.HandleFunc("GET /api/v1/monitor", g(s.getMonitor))
	m.HandleFunc("POST /api/v1/monitor/check", g(s.checkNow))
	m.HandleFunc("PUT /api/v1/monitor/notify", g(s.setNotify))
	m.HandleFunc("POST /api/v1/monitor/notify/test", g(s.testNotify))
	m.HandleFunc("PUT /api/v1/monitor/maintenance", g(s.setMaintenance))
	m.HandleFunc("POST /api/v1/pools/{name}/scrub", g(s.scrubPool))
	// Prometheus scrapes with an API token: Authorization: Bearer <token>.
	m.HandleFunc("GET /metrics", g(s.metrics))
}

func (s *Server) getMonitor(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, 200, s.App.Monitor(r.Context()))
}

func (s *Server) checkNow(w http.ResponseWriter, r *http.Request) {
	if err := s.App.CheckNow(r.Context(), true); err != nil {
		s.fail(w, err)
		return
	}
	writeJSON(w, 200, s.App.Monitor(r.Context()))
}

func (s *Server) setNotify(w http.ResponseWriter, r *http.Request) {
	var v monitor.Settings
	if err := decode(r, &v); err != nil {
		s.fail(w, err)
		return
	}
	if err := s.App.SaveNotifySettings(v); err != nil {
		s.fail(w, err)
		return
	}
	writeJSON(w, 200, s.App.Monitor(r.Context()))
}

func (s *Server) testNotify(w http.ResponseWriter, r *http.Request) {
	if err := s.App.TestNotification(r.Context()); err != nil {
		s.fail(w, err)
		return
	}
	writeJSON(w, 200, map[string]bool{"sent": true})
}

func (s *Server) setMaintenance(w http.ResponseWriter, r *http.Request) {
	var v monitor.Maintenance
	if err := decode(r, &v); err != nil {
		s.fail(w, err)
		return
	}
	if err := s.App.SaveMaintenance(v); err != nil {
		s.fail(w, err)
		return
	}
	writeJSON(w, 200, s.App.Monitor(r.Context()))
}

func (s *Server) scrubPool(w http.ResponseWriter, r *http.Request) {
	if err := s.App.Scrub(r.Context(), r.PathValue("name")); err != nil {
		s.fail(w, err)
		return
	}
	writeJSON(w, 202, map[string]bool{"started": true})
}

// metrics writes the Prometheus text exposition format (version 0.0.4). The values come from
// the monitor's last look (every five minutes; SMART every 30), so scraping never runs
// smartctl and never wakes a sleeping disk.
func (s *Server) metrics(w http.ResponseWriter, r *http.Request) {
	pools, disks, at, open := s.App.Observed()
	var b strings.Builder
	help := func(name, typ, text string) { fmt.Fprintf(&b, "# HELP %s %s\n# TYPE %s %s\n", name, text, name, typ) }
	lbl := func(kv ...string) string {
		var parts []string
		for i := 0; i+1 < len(kv); i += 2 {
			v := strings.NewReplacer(`\`, `\\`, `"`, `\"`, "\n", `\n`).Replace(kv[i+1])
			parts = append(parts, kv[i]+`="`+v+`"`)
		}
		return "{" + strings.Join(parts, ",") + "}"
	}
	help("haznedar_info", "gauge", "Haznedar version.")
	fmt.Fprintf(&b, "haznedar_info%s 1\n", lbl("version", app.Version))
	help("haznedar_last_check_timestamp_seconds", "gauge", "When pools and disks were last checked.")
	if !at.IsZero() {
		fmt.Fprintf(&b, "haznedar_last_check_timestamp_seconds %d\n", at.Unix())
	}

	help("haznedar_pool_size_bytes", "gauge", "Usable size of the pool.")
	for _, p := range pools {
		fmt.Fprintf(&b, "haznedar_pool_size_bytes%s %d\n", lbl("pool", p.Name, "type", p.Type), p.Size)
	}
	help("haznedar_pool_used_bytes", "gauge", "Space used in the pool.")
	for _, p := range pools {
		fmt.Fprintf(&b, "haznedar_pool_used_bytes%s %d\n", lbl("pool", p.Name, "type", p.Type), p.Used)
	}
	help("haznedar_pool_free_bytes", "gauge", "Space still available in the pool.")
	for _, p := range pools {
		fmt.Fprintf(&b, "haznedar_pool_free_bytes%s %d\n", lbl("pool", p.Name, "type", p.Type), p.Free)
	}
	help("haznedar_pool_healthy", "gauge", "1 when the pool is online (or rebuilding), 0 otherwise.")
	for _, p := range pools {
		ok := 0
		if p.Health == "online" || p.Health == "rebuilding" {
			ok = 1
		}
		fmt.Fprintf(&b, "haznedar_pool_healthy%s %d\n", lbl("pool", p.Name, "health", p.Health), ok)
	}

	help("haznedar_disk_smart_available", "gauge", "1 when the disk reports SMART data.")
	for _, d := range disks {
		fmt.Fprintf(&b, "haznedar_disk_smart_available%s %d\n", diskLabels(lbl, d), b2i(d.Health.Available))
	}
	help("haznedar_disk_smart_healthy", "gauge", "1 when SMART reports no problem, 0 for a warning or failure.")
	for _, d := range disks {
		if d.Health.Available {
			fmt.Fprintf(&b, "haznedar_disk_smart_healthy%s %d\n", diskLabels(lbl, d), b2i(d.Health.Status == "good"))
		}
	}
	help("haznedar_disk_temperature_celsius", "gauge", "Drive temperature.")
	for _, d := range disks {
		if d.Health.Temperature > 0 {
			fmt.Fprintf(&b, "haznedar_disk_temperature_celsius%s %d\n", diskLabels(lbl, d), d.Health.Temperature)
		}
	}
	help("haznedar_disk_power_on_hours", "counter", "Hours the drive has been powered on.")
	for _, d := range disks {
		if d.Health.PowerOnHours > 0 {
			fmt.Fprintf(&b, "haznedar_disk_power_on_hours%s %d\n", diskLabels(lbl, d), d.Health.PowerOnHours)
		}
	}
	help("haznedar_disk_bad_sectors", "gauge", "Reallocated, pending and uncorrectable sectors (ATA), media errors (NVMe).")
	for _, d := range disks {
		if !d.Health.Available {
			continue
		}
		h := d.Health
		for _, kv := range []struct {
			kind string
			n    int64
		}{{"reallocated", h.Reallocated}, {"pending", h.Pending}, {"uncorrectable", h.Uncorrectable}, {"media_errors", h.MediaErrors}} {
			fmt.Fprintf(&b, "haznedar_disk_bad_sectors%s %d\n", lbl("disk", d.Name, "serial", d.Serial, "kind", kv.kind), kv.n)
		}
	}
	help("haznedar_disk_wear_percent", "gauge", "NVMe percentage of rated endurance used.")
	for _, d := range disks {
		if d.Health.WearPercent > 0 {
			fmt.Fprintf(&b, "haznedar_disk_wear_percent%s %d\n", diskLabels(lbl, d), d.Health.WearPercent)
		}
	}

	help("haznedar_alerts_open", "gauge", "Open problems by severity.")
	count := map[string]int{monitor.Warning: 0, monitor.Critical: 0}
	for _, o := range open {
		count[o.Severity]++
	}
	for _, k := range []string{monitor.Critical, monitor.Warning} {
		fmt.Fprintf(&b, "haznedar_alerts_open%s %d\n", lbl("severity", k), count[k])
	}

	w.Header().Set("Content-Type", "text/plain; version=0.0.4; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write([]byte(b.String()))
}

func diskLabels(lbl func(...string) string, d app.DiskInfo) string {
	return lbl("disk", d.Name, "serial", d.Serial, "model", d.Model)
}

func b2i(v bool) int {
	if v {
		return 1
	}
	return 0
}
