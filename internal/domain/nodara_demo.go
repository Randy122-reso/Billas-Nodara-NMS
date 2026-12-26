package domain

import (
	"time"

	"github.com/Randy122-reso/Billas-Nodara-NMS/internal/support"
)

// demoSnapshotData snapshot sintetis deterministik untuk MONITORING_DEMO=true
// (hanya non-produksi; production guard menolak boot). Tidak ada penulisan
// database: presence, event, ONU, endpoint, bw_daily, outbox, dan audit
// monitoring tetap bersih. Mentitik/assign node tetap dari database biasa.
func (s *NodaraService) demoSnapshotData(now time.Time) *NodaraSnapshot {
	// Status bergantian deterministik per menit supaya UI bisa dipandu tanpa
	// perangkat, tetapi tidak pernah menulis apa pun.
	bucket := now.Minute() % 3
	online := bucket != 0 // menit 0: 1 dari 3 offline; menit lain semua online
	snap := &NodaraSnapshot{
		GeneratedAt:  support.FormatWaktu(now),
		PollInterval: s.Env.NodaraPollActiveSec,
		DataAgeSec:   2,
		Stale:        false,
		Demo:         true,
		Nodes:        []snapNode{},
		Customers:    []snapCustomer{},
		Devices:      []snapDevice{},
		OLTs:         []snapOLT{},
		Endpoints:    []snapEndpoint{},
	}
	odp := snapNode{
		ID: 1, Type: "odp", Nama: "ODP Demo Utama", KodeTampil: "ODP-DEMO-01",
		Wilayah: "Demo", Status: "hijau", Eligible: 3, Online: 3, Offline: 0,
		Certainty: "dugaan",
	}
	if !online {
		odp.Status = "kuning"
		odp.Online = 2
		odp.Offline = 1
		odp.PersenOffline = 33
	}
	snap.Nodes = append(snap.Nodes, odp)
	names := []string{"demo-1", "demo-2", "demo-3"}
	for i, u := range names {
		c := snapCustomer{
			ID: int64(i + 1), Nama: "Pelanggan Demo " + u, PPPoEUsername: u,
			Online: true, SessionCount: 1, Eligible: true,
		}
		if !online && i == 0 {
			c.Online = false
			c.SebabOffline = SebabOffline("", "", false)
		}
		if s.S != nil && s.S.Telemetry != nil {
			c.RateDownBps, c.RateUpBps = 0, 0
		}
		snap.Customers = append(snap.Customers, c)
	}
	snap.Devices = append(snap.Devices, snapDevice{
		RouterID: 1, Nama: "Router Demo", CPUPct: 10,
		RAMFreeBytes: 512 << 20, RAMTotalBytes: 1 << 30,
		UptimeSec: 86400, Version: "7.23", Board: "RB5009",
		WANInterface: "ether1", PingSites: []snapPingSite{},
	})
	snap.OLTs = append(snap.OLTs, snapOLT{
		ID: 1, RouterID: 1, Nama: "OLT Demo", ProfileKey: "hsgq-epon",
		ProfileVerified: false, ONUTotal: 3, ONUOnline: 3, Stale: false,
	})
	snap.Endpoints = append(snap.Endpoints, snapEndpoint{
		ID: 1, RouterID: 1, Nama: "Kantor Demo", IPAddress: "192.168.10.50",
		Online: true, Label: "statis", LatencyMs: &[]int64{3}[0],
	})
	return snap
}
