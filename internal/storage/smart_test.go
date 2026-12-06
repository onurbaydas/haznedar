package storage

import "testing"

func TestParseSMART(t *testing.T) {
	ok := `{"smartctl":{"exit_status":0},"smart_support":{"available":true,"enabled":true},"smart_status":{"passed":true},
	"temperature":{"current":34},"power_on_time":{"hours":1200},
	"ata_smart_attributes":{"table":[{"id":5,"name":"Reallocated_Sector_Ct","raw":{"value":0}},{"id":197,"name":"Current_Pending_Sector","raw":{"value":0}}]}}`
	if h := parseSMART([]byte(ok)); h.Status != "good" || !h.Available || h.Temperature != 34 {
		t.Fatalf("%+v", h)
	}
	worn := `{"smart_status":{"passed":true},"ata_smart_attributes":{"table":[{"id":5,"name":"Reallocated_Sector_Ct","raw":{"value":8}}]}}`
	if h := parseSMART([]byte(worn)); h.Status != "warning" || h.Reallocated != 8 {
		t.Fatalf("%+v", h)
	}
	failing := `{"smart_status":{"passed":false}}`
	if h := parseSMART([]byte(failing)); h.Status != "failing" {
		t.Fatalf("%+v", h)
	}
	nvme := `{"smart_status":{"passed":true},"nvme_smart_health_information_log":{"critical_warning":0,"percentage_used":95,"media_errors":0,"available_spare":100,"available_spare_threshold":10}}`
	if h := parseSMART([]byte(nvme)); h.Status != "warning" || h.WearPercent != 95 {
		t.Fatalf("%+v", h)
	}
	virt := `{"smartctl":{"exit_status":4},"smart_support":{"available":false}}`
	if h := parseSMART([]byte(virt)); h.Available || h.Status != "unknown" {
		t.Fatalf("%+v", h)
	}
}
