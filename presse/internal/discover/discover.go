// Package discover trouve les imprimantes du réseau : balayage TCP à débit
// limité de la plage explicitement fournie, SNMP (communautés configurées
// uniquement), mDNS/DNS-SD, WS-Discovery et cache ARP. Les résultats sont
// fusionnés par adresse IP.
package discover

import (
	"context"
	"net"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/maxb1906/casse/pkg/discovery"
	"github.com/maxb1906/casse/presse/internal/mib"
)

// Options règle la découverte.
type Options struct {
	Targets  string                 `json:"targets"` // plage explicite (obligatoire pour le balayage)
	Profile  discovery.Profile      `json:"profile"`
	SNMP     []discovery.SNMPConfig `json:"-"`
	MDNS     bool                   `json:"mdns"`
	WSD      bool                   `json:"wsd"`
	Wait     time.Duration          `json:"wait"` // écoute multicast
	SNMPPort int                    `json:"-"`    // banc de test
	Ports    []int                  `json:"-"`    // banc de test
}

// Device est un appareil découvert.
type Device struct {
	IP       string   `json:"ip"`
	Name     string   `json:"name,omitempty"`
	Vendor   string   `json:"vendor,omitempty"`
	Model    string   `json:"model,omitempty"`
	Serial   string   `json:"serial,omitempty"`
	MAC      string   `json:"mac,omitempty"`
	Location string   `json:"location,omitempty"`
	Ports    []int    `json:"ports,omitempty"`
	Sources  []string `json:"sources"`
	Printer  bool     `json:"printer"`
	Scanner  bool     `json:"scanner,omitempty"`
	IPPURI   string   `json:"ipp_uri,omitempty"`
	WSDAddr  string   `json:"wsd_xaddr,omitempty"`
	Status   string   `json:"status,omitempty"` // hrPrinterStatus
}

func (d *Device) addSource(s string) {
	for _, x := range d.Sources {
		if x == s {
			return
		}
	}
	d.Sources = append(d.Sources, s)
}

const (
	oidPrinterStatus = "1.3.6.1.2.1.25.3.5.1.1.1"
	oidSerial        = "1.3.6.1.2.1.43.5.1.1.17.1"
	oidPrinterName   = "1.3.6.1.2.1.43.5.1.1.16.1"
	oidHrDescr       = "1.3.6.1.2.1.25.3.2.1.3.1"
)

// Scan exécute la découverte. progress(étape, fait, total) est facultatif.
func Scan(ctx context.Context, o Options, progress func(stage string, done, total int)) ([]Device, error) {
	if progress == nil {
		progress = func(string, int, int) {}
	}
	if o.Profile.Rate == 0 {
		o.Profile = discovery.ProfileNormal
	}
	if len(o.SNMP) == 0 {
		o.SNMP = []discovery.SNMPConfig{discovery.DefaultSNMP}
	}
	if o.Wait == 0 {
		o.Wait = 3 * time.Second
	}
	devs := map[string]*Device{}
	var mu sync.Mutex
	get := func(ip string) *Device {
		mu.Lock()
		defer mu.Unlock()
		d := devs[ip]
		if d == nil {
			d = &Device{IP: ip}
			devs[ip] = d
		}
		return d
	}
	var hosts []string
	if strings.TrimSpace(o.Targets) != "" {
		var err error
		if hosts, err = discovery.ParseTargets(o.Targets); err != nil {
			return nil, err
		}
	}
	// Multicast en parallèle du balayage.
	var wg sync.WaitGroup
	if o.MDNS {
		wg.Add(1)
		go func() {
			defer wg.Done()
			svcs, err := discovery.BrowseMDNS(ctx, discovery.PrinterServices, o.Wait)
			if err != nil {
				return
			}
			for _, s := range svcs {
				for _, ip := range s.IPs {
					d := get(ip)
					mu.Lock()
					d.addSource("mdns")
					if strings.HasPrefix(s.Service, "_uscan") {
						d.Scanner = true
					} else {
						d.Printer = true
					}
					if d.Name == "" {
						d.Name = s.Instance
					}
					if m := s.TXT["ty"]; m != "" && d.Model == "" {
						d.Model = m
					}
					if strings.HasPrefix(s.Service, "_ipp") && d.IPPURI == "" {
						scheme := "ipp"
						if strings.HasPrefix(s.Service, "_ipps") {
							scheme = "ipps"
						}
						rp := s.TXT["rp"]
						if rp == "" {
							rp = "ipp/print"
						}
						d.IPPURI = scheme + "://" + net.JoinHostPort(ip, itoa(s.Port)) + "/" + strings.TrimPrefix(rp, "/")
					}
					mu.Unlock()
				}
			}
		}()
	}
	if o.WSD {
		wg.Add(1)
		go func() {
			defer wg.Done()
			ds, err := discovery.ProbeWSD(ctx, o.Wait)
			if err != nil {
				return
			}
			for _, w := range ds {
				d := get(w.From)
				mu.Lock()
				d.addSource("wsd")
				d.Printer = d.Printer || w.Printer
				d.Scanner = d.Scanner || w.Scanner
				if len(w.XAddrs) > 0 {
					d.WSDAddr = w.XAddrs[0]
				}
				mu.Unlock()
			}
		}()
	}
	if len(hosts) > 0 {
		ports := o.Ports
		if len(ports) == 0 {
			ports = []int{9100, 631, 515}
		}
		res := discovery.ProbeTCP(ctx, hosts, ports, o.Profile, func(done, total int) { progress("tcp", done, total) })
		for _, r := range res {
			if len(r.Open) > 0 {
				d := get(r.Host)
				mu.Lock()
				d.Ports = r.Open
				d.addSource("tcp")
				d.Printer = true
				mu.Unlock()
			}
		}
		// SNMP : sur toute la plage (UDP, débit limité) — certaines imprimantes ont 9100 fermé.
		lim := discovery.NewLimiter(o.Profile.Rate)
		sem := make(chan struct{}, max(1, o.Profile.Concurrency))
		var sw sync.WaitGroup
		done := 0
		for _, h := range hosts {
			if lim.Wait(ctx) != nil {
				break
			}
			sem <- struct{}{}
			sw.Add(1)
			go func(h string) {
				defer sw.Done()
				defer func() { <-sem }()
				snmpIdentify(ctx, h, o, get, &mu)
				mu.Lock()
				done++
				progress("snmp", done, len(hosts))
				mu.Unlock()
			}(h)
		}
		sw.Wait()
		lim.Stop()
	}
	wg.Wait()
	if arp, err := discovery.ARPTable(); err == nil {
		for ip, d := range devs {
			if e, ok := arp[ip]; ok {
				d.MAC = e.MAC
				if d.Vendor == "" {
					d.Vendor = e.Vendor
				}
			}
		}
	}
	var out []Device
	for _, d := range devs {
		if !d.Printer && !d.Scanner {
			continue
		}
		sort.Strings(d.Sources)
		out = append(out, *d)
	}
	sort.Slice(out, func(i, j int) bool { return ipLess(out[i].IP, out[j].IP) })
	return out, ctx.Err()
}

func snmpIdentify(ctx context.Context, h string, o Options, get func(string) *Device, mu *sync.Mutex) {
	for _, cfg := range o.SNMP {
		if o.SNMPPort != 0 {
			cfg.Port = o.SNMPPort
		}
		cfg.Timeout, cfg.Retries = o.Profile.Timeout, 0
		c, err := discovery.DialSNMP(ctx, h, cfg)
		if err != nil {
			continue
		}
		m, err := c.Get("1.3.6.1.2.1.1.1.0", "1.3.6.1.2.1.1.2.0", "1.3.6.1.2.1.1.5.0", "1.3.6.1.2.1.1.6.0", oidPrinterStatus, oidSerial, oidPrinterName, oidHrDescr)
		_ = c.Close()
		if err != nil || m["1.3.6.1.2.1.1.1.0"].Missing {
			continue
		}
		isPrinter := !m[oidPrinterStatus].Missing || !m[oidPrinterName].Missing || !m[oidSerial].Missing
		d := get(h)
		mu.Lock()
		d.addSource("snmp")
		d.Printer = d.Printer || isPrinter
		descr := m["1.3.6.1.2.1.1.1.0"].Str
		ent := 0
		if oid := m["1.3.6.1.2.1.1.2.0"].Str; strings.HasPrefix(oid, "1.3.6.1.4.1.") {
			p := strings.Split(oid, ".")
			if len(p) > 6 {
				ent = atoi(p[6])
			}
		}
		d.Vendor = mib.VendorName(ent, descr)
		d.Name = m["1.3.6.1.2.1.1.5.0"].Str
		d.Location = m["1.3.6.1.2.1.1.6.0"].Str
		for _, k := range []string{oidPrinterName, oidHrDescr} {
			if v := strings.TrimSpace(m[k].Str); v != "" && d.Model == "" {
				d.Model = v
			}
		}
		if d.Model == "" && isPrinter {
			d.Model = descr
		}
		d.Serial = strings.TrimSpace(m[oidSerial].Str)
		d.Status = map[int64]string{1: "other", 2: "unknown", 3: "idle", 4: "printing", 5: "warmup"}[m[oidPrinterStatus].Int]
		mu.Unlock()
		return
	}
}

func atoi(s string) int {
	n := 0
	for _, c := range s {
		if c < '0' || c > '9' {
			return n
		}
		n = n*10 + int(c-'0')
	}
	return n
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	s := ""
	for n > 0 {
		s = string(rune('0'+n%10)) + s
		n /= 10
	}
	return s
}

func ipLess(a, b string) bool {
	x, y := net.ParseIP(a).To4(), net.ParseIP(b).To4()
	if x == nil || y == nil {
		return a < b
	}
	for i := 0; i < 4; i++ {
		if x[i] != y[i] {
			return x[i] < y[i]
		}
	}
	return false
}
