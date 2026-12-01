package spooler

import (
	"context"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/maxb1906/casse/pkg/discovery"
	"github.com/maxb1906/casse/pkg/eventlog"
)

// PortKind classe un port d'après son nom et son moniteur.
func PortKind(name, monitor string) string {
	n, m := strings.ToLower(name), strings.ToLower(monitor)
	switch {
	case strings.HasPrefix(n, "wsd") || strings.Contains(m, "wsd"):
		return "wsd"
	case strings.Contains(m, "standard tcp/ip") || strings.Contains(m, "tcpmon"):
		return "tcp"
	case strings.HasPrefix(n, "http://") || strings.HasPrefix(n, "https://") || strings.Contains(m, "ipp") || strings.Contains(m, "internet"):
		return "ipp"
	case strings.HasPrefix(n, "usb") || strings.HasPrefix(n, "dot4"):
		return "usb"
	case n == "file:" || n == "portprompt:" || n == "nul:" || strings.HasSuffix(n, ".pdf") || strings.HasSuffix(n, ".xps"):
		return "file"
	case strings.HasPrefix(n, "lpt") || strings.HasPrefix(n, "com") || strings.Contains(m, "local"):
		return "local"
	}
	return "other"
}

var ipInName = regexp.MustCompile(`(\d{1,3}\.\d{1,3}\.\d{1,3}\.\d{1,3})`)

// HostFromPortName extrait l'IP d'un nom de port (« IP_10.1.2.30 », « 10.1.2.30_1 »).
func HostFromPortName(n string) string { return ipInName.FindString(n) }

var spoolerNames = []string{"spooler", "print spooler", "spouleur d'impression", "afdrukwachtrij", "druckwarteschlange"}

// IsSpoolerCrash reconnaît un événement SCM 7031/7034 concernant le spouleur.
func IsSpoolerCrash(e eventlog.Event) bool {
	if e.EventID != 7031 && e.EventID != 7034 {
		return false
	}
	if strings.Contains(strings.ToUpper(e.Data["Binary"]), "530070006F006F006C0065007200") {
		return true
	}
	for _, v := range e.Values {
		lv := strings.ToLower(v)
		for _, n := range spoolerNames {
			if lv == n {
				return true
			}
		}
	}
	return false
}

// CheckPorts teste la joignabilité réseau des ports TCP/IP standard
// (port configuré, 9100 par défaut, 515 en LPR).
func CheckPorts(ctx context.Context, s *Snapshot, timeout time.Duration) {
	idx := map[string][]int{}
	var hosts []string
	for i, p := range s.Ports {
		if p.Kind != "tcp" || p.Host == "" {
			continue
		}
		pn := p.PortNumber
		if pn == 0 {
			pn = 9100
		}
		key := p.Host + ":" + strconv.Itoa(pn)
		if _, ok := idx[key]; !ok {
			hosts = append(hosts, key)
		}
		idx[key] = append(idx[key], i)
	}
	byPort := map[int][]string{}
	for _, k := range hosts {
		h, ps, _ := strings.Cut(k, ":")
		pn, _ := strconv.Atoi(ps)
		byPort[pn] = append(byPort[pn], h)
	}
	for pn, hs := range byPort {
		res := discovery.ProbeTCP(ctx, hs, []int{pn}, discovery.Profile{Rate: 50, Concurrency: 16, Timeout: timeout}, nil)
		for _, r := range res {
			ok := len(r.Open) > 0
			for _, i := range idx[r.Host+":"+strconv.Itoa(pn)] {
				v := ok
				s.Ports[i].Reachable = &v
			}
		}
	}
}
