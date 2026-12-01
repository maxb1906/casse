package ipp

import (
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/tls"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
)

var reqID atomic.Uint32

// Client interroge une imprimante IPP/IPPS.
type Client struct {
	HTTP *http.Client
	// TLS : informations sur le certificat observé (IPPS), renseignées après un appel.
	CertSubject, CertIssuer, CertSHA256 string
	CertNotAfter                        time.Time
	CertSelfSigned                      bool
}

// NewClient crée un client. Le certificat IPPS n'est pas vérifié : c'est
// une sonde de diagnostic (les imprimantes ont presque toujours un
// certificat auto-signé). Le certificat est relevé et signalé au rapport.
func NewClient(timeout time.Duration) *Client {
	c := &Client{}
	tr := &http.Transport{TLSClientConfig: &tls.Config{InsecureSkipVerify: true, MinVersion: tls.VersionTLS10}, //nolint:gosec // sonde de diagnostic
		DisableKeepAlives: true, ResponseHeaderTimeout: timeout}
	c.HTTP = &http.Client{Transport: tr, Timeout: timeout}
	return c
}

// Normalize transforme « ipp://h/p », « ipps://… », « h » en URL http(s).
func Normalize(uri string) (httpURL, ippURI string, err error) {
	if !strings.Contains(uri, "://") {
		uri = "ipp://" + uri + "/ipp/print"
	}
	u, err := url.Parse(uri)
	if err != nil {
		return "", "", err
	}
	switch u.Scheme {
	case "ipp", "http":
		u.Scheme = "http"
	case "ipps", "https":
		u.Scheme = "https"
	default:
		return "", "", fmt.Errorf("schéma IPP inconnu : %s", u.Scheme)
	}
	if u.Port() == "" {
		u.Host += ":631"
	}
	if u.Path == "" {
		u.Path = "/ipp/print"
	}
	ipp := *u
	ipp.Scheme = map[string]string{"http": "ipp", "https": "ipps"}[u.Scheme]
	return u.String(), ipp.String(), nil
}

// Do envoie une requête et décode la réponse.
func (c *Client) Do(ctx context.Context, uri string, req *Message) (*Message, error) {
	hu, _, err := Normalize(uri)
	if err != nil {
		return nil, err
	}
	if req.RequestID == 0 {
		req.RequestID = reqID.Add(1)
	}
	body, err := req.Encode()
	if err != nil {
		return nil, err
	}
	hr, err := http.NewRequestWithContext(ctx, http.MethodPost, hu, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	hr.Header.Set("Content-Type", "application/ipp")
	resp, err := c.HTTP.Do(hr)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.TLS != nil && len(resp.TLS.PeerCertificates) > 0 {
		cert := resp.TLS.PeerCertificates[0]
		sum := sha256.Sum256(cert.Raw)
		c.CertSubject, c.CertIssuer, c.CertSHA256 = cert.Subject.String(), cert.Issuer.String(), hex.EncodeToString(sum[:])
		c.CertNotAfter, c.CertSelfSigned = cert.NotAfter, cert.Subject.String() == cert.Issuer.String()
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	if ct := resp.Header.Get("Content-Type"); ct != "" && !strings.HasPrefix(ct, "application/ipp") {
		return nil, fmt.Errorf("réponse non IPP (%s)", ct)
	}
	return Decode(io.LimitReader(resp.Body, 16<<20))
}

func newRequest(op uint16, ippURI string) *Message {
	m := &Message{Code: op}
	g := Group{Tag: TagOperation}
	g.Add("attributes-charset", TagCharset, "utf-8")
	g.Add("attributes-natural-language", TagLanguage, "en")
	g.Add("printer-uri", TagURI, ippURI)
	m.Groups = append(m.Groups, g)
	return m
}

// PrinterInfo résume Get-Printer-Attributes.
type PrinterInfo struct {
	URI            string    `json:"uri"`
	MakeModel      string    `json:"make_model"`
	Name           string    `json:"name"`
	Info           string    `json:"info,omitempty"`
	Location       string    `json:"location,omitempty"`
	State          string    `json:"state"` // idle, processing, stopped
	StateReasons   []string  `json:"state_reasons"`
	StateMessage   string    `json:"state_message,omitempty"`
	Formats        []string  `json:"formats"`
	Firmware       []string  `json:"firmware,omitempty"`
	UUID           string    `json:"uuid,omitempty"`
	DeviceID       string    `json:"device_id,omitempty"`
	Serial         string    `json:"serial,omitempty"`
	QueuedJobs     int       `json:"queued_jobs"`
	IPPVersions    []string  `json:"ipp_versions"`
	Markers        []Marker  `json:"markers"`
	Supplies       []string  `json:"supplies_raw,omitempty"`
	AcceptingJobs  bool      `json:"accepting_jobs"`
	MoreInfo       string    `json:"more_info,omitempty"`
	TLS            bool      `json:"tls"`
	CertSelfSigned bool      `json:"cert_self_signed,omitempty"`
	CertNotAfter   time.Time `json:"cert_not_after,omitempty"`
}

// Marker est un consommable IPP (marker-*).
type Marker struct {
	Name  string `json:"name"`
	Type  string `json:"type"`
	Color string `json:"color"`
	Level int    `json:"level"` // -1 inconnu, -2 inconnu, -3 « il en reste » (RFC 8011 §5.4)
	Low   int    `json:"low"`
}

// GetPrinterAttributes interroge l'imprimante.
func (c *Client) GetPrinterAttributes(ctx context.Context, uri string) (*PrinterInfo, error) {
	_, ippURI, err := Normalize(uri)
	if err != nil {
		return nil, err
	}
	req := newRequest(OpGetPrinterAttributes, ippURI)
	req.Groups[0].Add("requested-attributes", TagKeyword, "all", "media-col-database")
	resp, err := c.Do(ctx, uri, req)
	if err != nil {
		return nil, err
	}
	if resp.Code >= 0x0400 {
		return nil, fmt.Errorf("statut IPP 0x%04x", resp.Code)
	}
	g := resp.Group(TagPrinter)
	if g == nil {
		return nil, fmt.Errorf("réponse sans attributs d'imprimante")
	}
	first := func(n string) string {
		if s := g.Attr(n).Strings(); len(s) > 0 {
			return s[0]
		}
		return ""
	}
	pi := &PrinterInfo{URI: ippURI, MakeModel: first("printer-make-and-model"), Name: first("printer-name"), Info: first("printer-info"),
		Location: first("printer-location"), StateReasons: g.Attr("printer-state-reasons").Strings(), StateMessage: first("printer-state-message"),
		Formats: g.Attr("document-format-supported").Strings(), Firmware: g.Attr("printer-firmware-string-version").Strings(),
		UUID: first("printer-uuid"), DeviceID: first("printer-device-id"), Serial: first("printer-serial-number"),
		IPPVersions: g.Attr("ipp-versions-supported").Strings(), Supplies: g.Attr("printer-supply").Strings(),
		MoreInfo: first("printer-more-info"), TLS: strings.HasPrefix(ippURI, "ipps:")}
	if st := g.Attr("printer-state").Ints(); len(st) > 0 {
		pi.State = map[int]string{3: "idle", 4: "processing", 5: "stopped"}[st[0]]
	}
	if q := g.Attr("queued-job-count").Ints(); len(q) > 0 {
		pi.QueuedJobs = q[0]
	}
	if a := g.Attr("printer-is-accepting-jobs"); a != nil && len(a.Values) > 0 {
		pi.AcceptingJobs, _ = a.Values[0].V.(bool)
	}
	if pi.Serial == "" {
		pi.Serial = DeviceIDField(pi.DeviceID, "SN", "SERN")
	}
	names, types, colors := g.Attr("marker-names").Strings(), g.Attr("marker-types").Strings(), g.Attr("marker-colors").Strings()
	levels, lows := g.Attr("marker-levels").Ints(), g.Attr("marker-low-levels").Ints()
	for i, n := range names {
		m := Marker{Name: n, Level: -2, Low: -1}
		if i < len(types) {
			m.Type = types[i]
		}
		if i < len(colors) {
			m.Color = colors[i]
		}
		if i < len(levels) {
			m.Level = levels[i]
		}
		if i < len(lows) {
			m.Low = lows[i]
		}
		pi.Markers = append(pi.Markers, m)
	}
	if len(pi.Markers) == 0 {
		pi.Markers = MarkersFromSupply(pi.Supplies)
	}
	pi.CertSelfSigned, pi.CertNotAfter = c.CertSelfSigned, c.CertNotAfter
	return pi, nil
}

// MarkersFromSupply décode l'attribut printer-supply (PWG 5100.13) :
// « type=toner;maxcapacity=100;level=60;colorantname=black;… ».
func MarkersFromSupply(sup []string) []Marker {
	var out []Marker
	for _, s := range sup {
		kv := map[string]string{}
		for _, p := range strings.Split(s, ";") {
			k, v, _ := strings.Cut(p, "=")
			kv[strings.ToLower(strings.TrimSpace(k))] = strings.TrimSpace(v)
		}
		lvl, err := strconv.Atoi(kv["level"])
		if err != nil {
			lvl = -2
		}
		if mx, err := strconv.Atoi(kv["maxcapacity"]); err == nil && mx > 0 && lvl >= 0 {
			lvl = lvl * 100 / mx
		}
		out = append(out, Marker{Name: kv["colorantname"], Type: kv["type"], Color: kv["colorantname"], Level: lvl, Low: -1})
	}
	return out
}

// DeviceIDField extrait un champ d'un IEEE 1284 Device ID (« MFG:HP;MDL:… »).
func DeviceIDField(id string, keys ...string) string {
	for _, part := range strings.Split(id, ";") {
		k, v, ok := strings.Cut(part, ":")
		if !ok {
			continue
		}
		for _, want := range keys {
			if strings.EqualFold(strings.TrimSpace(k), want) {
				return strings.TrimSpace(v)
			}
		}
	}
	return ""
}

// Job est un travail de la file IPP.
type Job struct {
	ID      int      `json:"id"`
	Name    string   `json:"name"`
	User    string   `json:"user"`
	State   string   `json:"state"` // pending, held, processing, stopped, canceled, aborted, completed
	Reasons []string `json:"reasons"`
}

// GetJobs liste les travaux non terminés.
func (c *Client) GetJobs(ctx context.Context, uri string) ([]Job, error) {
	_, ippURI, err := Normalize(uri)
	if err != nil {
		return nil, err
	}
	req := newRequest(OpGetJobs, ippURI)
	req.Groups[0].Add("which-jobs", TagKeyword, "not-completed")
	req.Groups[0].Add("requested-attributes", TagKeyword, "job-id", "job-name", "job-originating-user-name", "job-state", "job-state-reasons")
	resp, err := c.Do(ctx, uri, req)
	if err != nil {
		return nil, err
	}
	if resp.Code >= 0x0400 {
		return nil, fmt.Errorf("statut IPP 0x%04x", resp.Code)
	}
	var out []Job
	for _, g := range resp.Groups {
		if g.Tag != TagJob {
			continue
		}
		j := Job{}
		if v := g.Attr("job-id").Ints(); len(v) > 0 {
			j.ID = v[0]
		}
		if v := g.Attr("job-name").Strings(); len(v) > 0 {
			j.Name = v[0]
		}
		if v := g.Attr("job-originating-user-name").Strings(); len(v) > 0 {
			j.User = v[0]
		}
		if v := g.Attr("job-state").Ints(); len(v) > 0 {
			j.State = map[int]string{3: "pending", 4: "held", 5: "processing", 6: "stopped", 7: "canceled", 8: "aborted", 9: "completed"}[v[0]]
		}
		gg := g
		j.Reasons = gg.Attr("job-state-reasons").Strings()
		out = append(out, j)
	}
	return out, nil
}

// PrintJob envoie un document brut. Le format doit être accepté par
// l'imprimante (document-format-supported).
func (c *Client) PrintJob(ctx context.Context, uri, jobName, user, format string, doc []byte) (int, error) {
	_, ippURI, err := Normalize(uri)
	if err != nil {
		return 0, err
	}
	req := newRequest(OpPrintJob, ippURI)
	req.Groups[0].Add("requesting-user-name", TagName, user)
	req.Groups[0].Add("job-name", TagName, jobName)
	req.Groups[0].Add("document-format", TagMimeType, format)
	req.Data = doc
	resp, err := c.Do(ctx, uri, req)
	if err != nil {
		return 0, err
	}
	if resp.Code >= 0x0400 {
		return 0, fmt.Errorf("travail refusé, statut IPP 0x%04x", resp.Code)
	}
	if ids := resp.Group(TagJob).Attr("job-id").Ints(); len(ids) > 0 {
		return ids[0], nil
	}
	return 0, nil
}
