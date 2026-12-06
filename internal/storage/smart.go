package storage

import (
	"context"
	"encoding/json"

	"github.com/onurbaydas/haznedar/internal/sysrun"
)

// Health is a disk's SMART verdict, reduced to what a person needs to act on.
type Health struct {
	Available     bool            `json:"available"`          // false: the device has no SMART (virtual disks, some USB bridges)
	Passed        bool            `json:"passed"`             // the drive's own overall assessment
	Status        string          `json:"status"`             // good, warning, failing, unknown
	Problems      []string        `json:"problems,omitempty"` // plain sentences
	Temperature   int             `json:"temperature,omitempty"`
	PowerOnHours  int             `json:"powerOnHours,omitempty"`
	WearPercent   int             `json:"wearPercent,omitempty"` // SSD/NVMe percentage used
	Reallocated   int64           `json:"reallocated,omitempty"`
	Pending       int64           `json:"pending,omitempty"`
	Uncorrectable int64           `json:"uncorrectable,omitempty"`
	MediaErrors   int64           `json:"mediaErrors,omitempty"`
	Raw           json.RawMessage `json:"raw,omitempty"` // full smartctl JSON for the expert view
}

type smartJSON struct {
	Smartctl struct {
		ExitStatus int `json:"exit_status"`
	} `json:"smartctl"`
	SmartSupport *struct {
		Available bool `json:"available"`
		Enabled   bool `json:"enabled"`
	} `json:"smart_support"`
	SmartStatus *struct {
		Passed bool `json:"passed"`
	} `json:"smart_status"`
	Temperature struct {
		Current int `json:"current"`
	} `json:"temperature"`
	PowerOnTime struct {
		Hours int `json:"hours"`
	} `json:"power_on_time"`
	ATA struct {
		Table []struct {
			ID   int    `json:"id"`
			Name string `json:"name"`
			Raw  struct {
				Value int64 `json:"value"`
			} `json:"raw"`
			WhenFailed string `json:"when_failed"`
		} `json:"table"`
	} `json:"ata_smart_attributes"`
	NVMe *struct {
		CriticalWarning         int   `json:"critical_warning"`
		PercentageUsed          int   `json:"percentage_used"`
		MediaErrors             int64 `json:"media_errors"`
		AvailableSpare          int   `json:"available_spare"`
		AvailableSpareThreshold int   `json:"available_spare_threshold"`
	} `json:"nvme_smart_health_information_log"`
}

// SMART reads a disk's health with smartctl's JSON output (smartmontools 7.0+).
func SMART(ctx context.Context, r sysrun.Runner, dev string) Health {
	res, _ := r.Run(ctx, sysrun.Cmd{Argv: []string{"smartctl", "-j", "-a", dev}})
	// smartctl's exit code is a bit mask; bit 3 (8) means "disk failing", so a non-zero
	// exit is not an error here. Only unparseable output is.
	return parseSMART([]byte(res.Stdout))
}

func parseSMART(b []byte) Health {
	var s smartJSON
	if len(b) == 0 || json.Unmarshal(b, &s) != nil {
		return Health{Status: "unknown"}
	}
	h := Health{Raw: b, Temperature: s.Temperature.Current, PowerOnHours: s.PowerOnTime.Hours}
	if s.SmartStatus == nil || (s.SmartSupport != nil && !s.SmartSupport.Available && s.NVMe == nil) {
		h.Status = "unknown"
		return h
	}
	h.Available, h.Passed = true, s.SmartStatus.Passed
	for _, a := range s.ATA.Table {
		switch a.ID {
		case 5:
			h.Reallocated = a.Raw.Value
		case 197:
			h.Pending = a.Raw.Value
		case 198:
			h.Uncorrectable = a.Raw.Value
		case 177, 231, 233:
			// Wear indicators differ per vendor; percentage-used is only reliable on NVMe.
		}
		if a.WhenFailed == "now" {
			h.Problems = append(h.Problems, "attribute "+a.Name+" is below its failure threshold")
		}
	}
	if n := s.NVMe; n != nil {
		h.WearPercent, h.MediaErrors = n.PercentageUsed, n.MediaErrors
		if n.CriticalWarning != 0 {
			h.Problems = append(h.Problems, "the drive reports a critical warning")
		}
		if n.AvailableSpareThreshold > 0 && n.AvailableSpare <= n.AvailableSpareThreshold {
			h.Problems = append(h.Problems, "spare blocks are used up")
		}
		if n.PercentageUsed >= 90 {
			h.Problems = append(h.Problems, "the drive is close to its rated write endurance")
		}
		if n.MediaErrors > 0 {
			h.Problems = append(h.Problems, "the drive has had media errors")
		}
	}
	if h.Reallocated > 0 {
		h.Problems = append(h.Problems, "sectors were reallocated (the surface is wearing)")
	}
	if h.Pending > 0 {
		h.Problems = append(h.Problems, "sectors are waiting to be reallocated (unreadable data)")
	}
	if h.Uncorrectable > 0 {
		h.Problems = append(h.Problems, "sectors could not be read or corrected")
	}
	switch {
	case !h.Passed:
		h.Status = "failing"
		h.Problems = append([]string{"the drive predicts its own failure: replace it"}, h.Problems...)
	case len(h.Problems) > 0:
		h.Status = "warning"
	default:
		h.Status = "good"
	}
	if h.Temperature >= 60 {
		h.Problems = append(h.Problems, "the drive is hot")
		if h.Status == "good" {
			h.Status = "warning"
		}
	}
	return h
}

// SelfTest starts a short or long SMART self-test.
func SelfTest(ctx context.Context, r sysrun.Runner, dev, kind string) error {
	if kind != "long" {
		kind = "short"
	}
	_, err := sysrun.Run(ctx, r, "smartctl", "-t", kind, dev)
	return err
}
