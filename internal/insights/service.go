package insights

import (
	"errors"
	"os"
	"runtime"
	"sync"
	"time"

	"github.com/shirou/gopsutil/v4/cpu"
	"github.com/shirou/gopsutil/v4/disk"
	"github.com/shirou/gopsutil/v4/mem"
	netstats "github.com/shirou/gopsutil/v4/net"
)

type Sample struct {
	Time        time.Time `json:"time"`
	CPU         float64   `json:"cpu"`
	Memory      float64   `json:"memory"`
	Disk        float64   `json:"disk"`
	DiskFree    uint64    `json:"diskFree"`
	MemoryTotal uint64    `json:"memoryTotal"`
	Download    float64   `json:"download"`
	Upload      float64   `json:"upload"`
	Errors      []string  `json:"errors"`
}

type Snapshot struct {
	Current Sample   `json:"current"`
	History []Sample `json:"history"`
}

type Service struct {
	mu               sync.Mutex
	previousAt       time.Time
	previousReceived uint64
	previousSent     uint64
	history          []Sample
}

func NewService() *Service { return &Service{} }

// System samples the local machine. Network rates require two samples.
func (s *Service) System() Snapshot {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now()
	v := Sample{Time: now, CPU: -1, Memory: -1, Disk: -1, Download: -1, Upload: -1, Errors: []string{}}
	if p, err := cpu.Percent(0, false); err != nil {
		v.Errors = append(v.Errors, "cpu: "+err.Error())
	} else if len(p) > 0 {
		v.CPU = p[0]
	}
	if m, err := mem.VirtualMemory(); err != nil {
		v.Errors = append(v.Errors, "memory: "+err.Error())
	} else {
		v.Memory = m.UsedPercent
		v.MemoryTotal = m.Total
	}
	path, err := os.UserHomeDir()
	if err != nil || path == "" {
		if runtime.GOOS == "windows" {
			path = `C:\`
		} else {
			path = "/"
		}
	}
	if d, err := disk.Usage(path); err != nil {
		v.Errors = append(v.Errors, "disk: "+err.Error())
	} else {
		v.Disk = d.UsedPercent
		v.DiskFree = d.Free
	}
	if n, err := netstats.IOCounters(false); err != nil {
		v.Errors = append(v.Errors, "network: "+err.Error())
	} else if len(n) == 0 {
		v.Errors = append(v.Errors, errors.New("network counters unavailable").Error())
	} else {
		elapsed := now.Sub(s.previousAt).Seconds()
		if !s.previousAt.IsZero() && elapsed > 0 && n[0].BytesRecv >= s.previousReceived && n[0].BytesSent >= s.previousSent {
			v.Download = float64(n[0].BytesRecv-s.previousReceived) / elapsed
			v.Upload = float64(n[0].BytesSent-s.previousSent) / elapsed
		}
		s.previousAt, s.previousReceived, s.previousSent = now, n[0].BytesRecv, n[0].BytesSent
	}
	s.history = append(s.history, v)
	if len(s.history) > 60 {
		s.history = s.history[len(s.history)-60:]
	}
	history := append([]Sample(nil), s.history...)
	return Snapshot{Current: v, History: history}
}
