// Package diag interroge une imprimante par toutes les voies disponibles
// (TCP, SNMP, IPP/IPPS, PJL) et en tire des constats factuels, en croisant
// les sources et en signalant leurs incohérences.
package diag

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/maxb1906/casse/presse/internal/ipp"
	"github.com/maxb1906/casse/presse/internal/label"
	"github.com/maxb1906/casse/presse/internal/mib"
	"github.com/maxb1906/casse/presse/internal/pjl"
	"github.com/maxb1906/socle/v2/discovery"
)

// Options règle une sonde.
type Options struct {
	SNMP    []discovery.SNMPConfig // essayées dans l'ordre (configurées explicitement)
	Timeout time.Duration
	Ports   []int
	IPPPath string // chemin IPP (défaut /ipp/print, puis /ipp, /)
	SkipPJL bool   // le PJL sur 9100 peut réveiller certaines imprimantes : désactivable
	// Label : interrogation des imprimantes d'étiquettes sur 9100 — "auto"
	// (seulement si l'imprimante est identifiée comme telle), "zpl", "epl"
	// (forcé par l'opérateur) ou "off".
	Label        string
	CheckV1      bool // tester si SNMPv1 est actif (sécurité)
	CheckDefault bool // tester explicitement les communautés par défaut public/private
	// Ports TCP utilisés en test (banc) : surcharge des ports standard.
	SNMPPort, IPPPort, RawPort int
}

// DefaultOptions renvoie les réglages par défaut.
func DefaultOptions() Options {
	return Options{SNMP: []discovery.SNMPConfig{discovery.DefaultSNMP}, Timeout: 2 * time.Second,
		Ports: []int{9100, 631, 515, 443, 80, 21, 23}, CheckV1: true}
}

// PJLInfo est le résultat PJL.
type PJLInfo struct {
	ID        string      `json:"id,omitempty"`
	Status    *pjl.Status `json:"status,omitempty"`
	PageCount int64       `json:"page_count"`
	Config    string      `json:"config,omitempty"`
}

// HTTPInfo décrit l'interface web.
type HTTPInfo struct {
	HTTP          bool   `json:"http"`
	HTTPS         bool   `json:"https"`
	RedirectHTTPS bool   `json:"redirect_https"`
	Server        string `json:"server,omitempty"`
}

// Result est le résultat brut d'une sonde.
type Result struct {
	Target     string              `json:"target"`
	ProbedAt   time.Time           `json:"probed_at"`
	Ports      []int               `json:"open_ports"`
	Alive      bool                `json:"alive"`
	RTTMillis  int64               `json:"rtt_ms"`
	SNMP       *mib.Printer        `json:"snmp,omitempty"`
	SNMPConfig string              `json:"snmp_config,omitempty"` // version/communauté qui a répondu (sans secret)
	SNMPError  string              `json:"snmp_error,omitempty"`
	SNMPv1     *bool               `json:"snmp_v1,omitempty"`
	Defaults   []string            `json:"default_communities,omitempty"`
	IPP        *ipp.PrinterInfo    `json:"ipp,omitempty"`
	IPPJobs    []ipp.Job           `json:"ipp_jobs,omitempty"`
	IPPError   string              `json:"ipp_error,omitempty"`
	PJL        *PJLInfo            `json:"pjl,omitempty"`
	PJLError   string              `json:"pjl_error,omitempty"`
	Label      *label.Status       `json:"label,omitempty"`
	LabelError string              `json:"label_error,omitempty"`
	Web        *HTTPInfo           `json:"web,omitempty"`
	ARP        *discovery.ARPEntry `json:"arp,omitempty"`
}

// Has indique si un port est ouvert.
func (r *Result) Has(port int) bool {
	for _, p := range r.Ports {
		if p == port {
			return true
		}
	}
	return false
}

// Identity résume constructeur, modèle et numéro de série, toutes sources confondues.
func (r *Result) Identity() (vendor, model, serial string) {
	if r.SNMP != nil {
		vendor, model, serial = r.SNMP.Vendor, r.SNMP.Model, r.SNMP.Serial
	}
	if r.IPP != nil {
		if model == "" {
			model = r.IPP.MakeModel
		}
		if serial == "" {
			serial = r.IPP.Serial
		}
		if vendor == "" {
			vendor = mib.VendorName(0, r.IPP.MakeModel)
		}
	}
	if r.PJL != nil && model == "" {
		model = r.PJL.ID
	}
	if vendor == "" && r.ARP != nil {
		vendor = r.ARP.Vendor
	}
	return
}

func port(def, override int) int {
	if override != 0 {
		return override
	}
	return def
}

// Probe interroge une cible (IP ou nom).
func Probe(ctx context.Context, target string, o Options) *Result {
	if o.Timeout == 0 {
		o.Timeout = 2 * time.Second
	}
	r := &Result{Target: target, ProbedAt: time.Now().UTC()}
	ports := o.Ports
	if len(ports) == 0 {
		ports = DefaultOptions().Ports
	}
	// TCP : ports réels (ou surcharges du banc).
	mapped := map[int]int{9100: port(9100, o.RawPort), 631: port(631, o.IPPPort)}
	var probePorts []int
	for _, p := range ports {
		probePorts = append(probePorts, port(p, mapped[p]))
	}
	hp := discovery.ProbeTCP(ctx, []string{target}, probePorts, discovery.Profile{Rate: 0, Concurrency: 8, Timeout: o.Timeout}, nil)[0]
	r.Alive, r.RTTMillis = hp.Alive, hp.RTT.Milliseconds()
	for _, p := range ports {
		for _, op := range hp.Open {
			if port(p, mapped[p]) == op {
				r.Ports = append(r.Ports, p)
			}
		}
	}
	if arp, err := discovery.ARPTable(); err == nil {
		if e, ok := arp[target]; ok {
			r.ARP = &e
		}
	}
	probeSNMP(ctx, r, o)
	if r.SNMP != nil {
		r.Alive = true
	}
	if r.Has(631) || r.Has(443) {
		probeIPP(ctx, r, o)
	}
	lang := labelLanguage(r, o.Label)
	if r.Has(9100) && !o.SkipPJL && lang == "" && !r.isLabel() {
		probePJL(ctx, r, o)
	}
	if r.Has(9100) && lang != "" {
		st, err := label.Query(ctx, net.JoinHostPort(r.Target, strconv.Itoa(port(9100, o.RawPort))), lang, o.Timeout)
		if err != nil {
			r.LabelError = err.Error()
		} else {
			r.Label = &st
		}
	}
	if r.Has(80) || r.Has(443) {
		r.Web = probeWeb(ctx, target, o.Timeout, r.Has(80), r.Has(443))
	}
	return r
}

func probeSNMP(ctx context.Context, r *Result, o Options) {
	var lastErr error
	for _, cfg := range o.SNMP {
		cfg.Port = port(161, o.SNMPPort)
		if cfg.Timeout == 0 {
			cfg.Timeout = o.Timeout
		}
		c, err := discovery.DialSNMP(ctx, r.Target, cfg)
		if err != nil {
			lastErr = err
			continue
		}
		p, err := mib.Collect(c)
		_ = c.Close()
		if err != nil && p == nil {
			lastErr = err
			continue
		}
		r.SNMP = p
		r.SNMPConfig = "v" + cfg.Version
		if cfg.Version != "3" {
			r.SNMPConfig += " / " + cfg.Community
		} else {
			r.SNMPConfig += " / " + cfg.User
		}
		break
	}
	if r.SNMP == nil {
		if lastErr == nil {
			lastErr = discovery.ErrNoSNMP
		}
		r.SNMPError = lastErr.Error()
		return
	}
	sysOK := func(cfg discovery.SNMPConfig) bool {
		cfg.Port, cfg.Timeout, cfg.Retries = port(161, o.SNMPPort), o.Timeout, 0
		c, err := discovery.DialSNMP(ctx, r.Target, cfg)
		if err != nil {
			return false
		}
		defer func() { _ = c.Close() }()
		_, err = c.System()
		return err == nil
	}
	if o.CheckV1 {
		comm := "public"
		for _, cfg := range o.SNMP {
			if cfg.Version != "3" && cfg.Community != "" {
				comm = cfg.Community
				break
			}
		}
		v1 := sysOK(discovery.SNMPConfig{Version: "1", Community: comm})
		r.SNMPv1 = &v1
	}
	for _, cfg := range o.SNMP {
		if cfg.Version != "3" && (cfg.Community == "public" || cfg.Community == "private") && strings.HasSuffix(r.SNMPConfig, "/ "+cfg.Community) {
			r.Defaults = append(r.Defaults, cfg.Community)
		}
	}
	if o.CheckDefault {
		for _, comm := range []string{"public", "private"} {
			already := false
			for _, d := range r.Defaults {
				already = already || d == comm
			}
			if !already && sysOK(discovery.SNMPConfig{Version: "2c", Community: comm}) {
				r.Defaults = append(r.Defaults, comm)
			}
		}
	}
}

func probeIPP(ctx context.Context, r *Result, o Options) {
	c := ipp.NewClient(o.Timeout + time.Second)
	paths := []string{"/ipp/print", "/ipp", "/"}
	if o.IPPPath != "" {
		paths = []string{o.IPPPath}
	}
	schemes := []string{}
	if r.Has(631) {
		schemes = append(schemes, "ipp")
	}
	schemes = append(schemes, "ipps")
	var lastErr error
	for _, sc := range schemes {
		for _, p := range paths {
			uri := fmt.Sprintf("%s://%s%s", sc, net.JoinHostPort(r.Target, strconv.Itoa(port(631, o.IPPPort))), p)
			pi, err := c.GetPrinterAttributes(ctx, uri)
			if err != nil {
				lastErr = err
				continue
			}
			r.IPP = pi
			if jobs, err := c.GetJobs(ctx, uri); err == nil {
				r.IPPJobs = jobs
			}
			return
		}
	}
	if lastErr != nil {
		r.IPPError = lastErr.Error()
	}
}

// identityNames : noms annoncés par l'imprimante (SNMP, IPP).
func (r *Result) identityNames() []string {
	var names []string
	if r.SNMP != nil {
		names = append(names, r.SNMP.Model, r.SNMP.Vendor, r.SNMP.SysDescr)
	}
	if r.IPP != nil {
		names = append(names, r.IPP.MakeModel)
	}
	return names
}

// isLabel : imprimante d'étiquettes identifiée par SNMP ou IPP.
func (r *Result) isLabel() bool { return label.Looks(r.identityNames()...) }

// labelLanguage choisit le langage d'interrogation 9100 des étiquettes : forcé
// par l'opérateur, sinon déduit de l'identité (jamais à l'aveugle : une
// imprimante qui ne parle pas ZPL imprimerait la requête).
func labelLanguage(r *Result, mode string) string {
	switch mode {
	case "zpl", "epl":
		return mode
	case "off":
		return ""
	}
	return label.Language(r.identityNames()...)
}

func probePJL(ctx context.Context, r *Result, o Options) {
	addr := net.JoinHostPort(r.Target, strconv.Itoa(port(9100, o.RawPort)))
	m, err := pjl.Query(ctx, addr, o.Timeout, pjl.Queries...)
	if err != nil && len(m) == 0 {
		r.PJLError = err.Error()
		return
	}
	pi := &PJLInfo{ID: pjl.ParseID(m["@PJL INFO ID"]), PageCount: -1, Config: m["@PJL INFO CONFIG"]}
	if s, ok := m["@PJL INFO STATUS"]; ok {
		st := pjl.ParseStatus(s)
		pi.Status = &st
	}
	if n, ok := pjl.ParsePageCount(m["@PJL INFO PAGECOUNT"]); ok {
		pi.PageCount = n
	}
	r.PJL = pi
}

func probeWeb(ctx context.Context, host string, timeout time.Duration, http80, https443 bool) *HTTPInfo {
	w := &HTTPInfo{HTTP: http80, HTTPS: https443}
	if !http80 {
		return w
	}
	cl := &http.Client{Timeout: timeout, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://"+host+"/", nil)
	if err != nil {
		return w
	}
	resp, err := cl.Do(req)
	if err != nil {
		var ne net.Error
		if errors.As(err, &ne) {
			return w
		}
		return w
	}
	_ = resp.Body.Close()
	w.Server = resp.Header.Get("Server")
	if loc := resp.Header.Get("Location"); resp.StatusCode/100 == 3 && strings.HasPrefix(strings.ToLower(loc), "https://") {
		w.RedirectHTTPS = true
	}
	return w
}
