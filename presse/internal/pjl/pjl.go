// Package pjl interroge une imprimante en PJL sur le port 9100
// (INFO ID, INFO STATUS, INFO PAGECOUNT, INFO CONFIG, USTATUS).
package pjl

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"net"
	"strconv"
	"strings"
	"time"
)

// UEL est l'Universal Exit Language.
const UEL = "\x1b%-12345X"

// Queries sont les requêtes de lecture seule utilisées par Presse.
var Queries = []string{"@PJL INFO ID", "@PJL INFO STATUS", "@PJL INFO PAGECOUNT", "@PJL INFO CONFIG"}

// Query envoie des requêtes PJL et renvoie la réponse de chacune.
func Query(ctx context.Context, addr string, timeout time.Duration, cmds ...string) (map[string]string, error) {
	d := net.Dialer{Timeout: timeout}
	c, err := d.DialContext(ctx, "tcp", addr)
	if err != nil {
		return nil, err
	}
	defer func() { _ = c.Close() }()
	var b strings.Builder
	b.WriteString(UEL + "@PJL\r\n")
	for _, cmd := range cmds {
		b.WriteString(cmd + "\r\n")
	}
	b.WriteString(UEL)
	if _, err := io.WriteString(c, b.String()); err != nil {
		return nil, err
	}
	out := map[string]string{}
	br := bufio.NewReader(c)
	for range cmds {
		_ = c.SetReadDeadline(time.Now().Add(timeout))
		chunk, err := br.ReadString('\f')
		if err != nil {
			if len(out) > 0 {
				break
			}
			return out, fmt.Errorf("aucune réponse PJL : %w", err)
		}
		cmd, body := splitResponse(chunk)
		out[cmd] = body
	}
	return out, nil
}

func splitResponse(chunk string) (string, string) {
	chunk = strings.TrimSuffix(chunk, "\f")
	chunk = strings.TrimLeft(chunk, "\r\n\x00")
	first, rest, _ := strings.Cut(chunk, "\n")
	return strings.ToUpper(strings.TrimSpace(first)), strings.TrimSpace(strings.ReplaceAll(rest, "\r", ""))
}

// Status est la réponse décodée de INFO STATUS / USTATUS.
type Status struct {
	Code    int    `json:"code"`
	Display string `json:"display"`
	Online  bool   `json:"online"`
	Class   string `json:"class"` // ready, warning, intervention, paper, jam, hardware, other
}

// ParseStatus décode « CODE=10001 DISPLAY="Ready" ONLINE=TRUE ».
func ParseStatus(s string) Status {
	st := Status{}
	for _, l := range strings.Split(s, "\n") {
		k, v, ok := strings.Cut(strings.TrimSpace(l), "=")
		if !ok {
			continue
		}
		v = strings.Trim(strings.TrimSpace(v), `"`)
		switch strings.ToUpper(k) {
		case "CODE":
			st.Code, _ = strconv.Atoi(v)
		case "DISPLAY":
			st.Display = v
		case "ONLINE":
			st.Online = strings.EqualFold(v, "TRUE")
		}
	}
	st.Class = ClassifyCode(st.Code)
	return st
}

// ClassifyCode classe un code d'état PJL (HP PJL Technical Reference).
func ClassifyCode(code int) string {
	switch {
	case code == 10001 || code == 10023 || code == 10003 || code == 10002:
		return "ready"
	case code/1000 == 10, code/1000 == 11:
		return "warning"
	case code/1000 == 30, code/1000 == 35:
		return "warning"
	case code/1000 == 41:
		return "paper"
	case code/1000 == 42, code/1000 == 44, code == 40022:
		return "jam"
	case code/1000 == 40, code/1000 == 43:
		return "intervention"
	case code/1000 == 50:
		return "hardware"
	}
	return "other"
}

// ParsePageCount lit INFO PAGECOUNT (« 48213 » ou « PAGECOUNT=48213 »).
func ParsePageCount(s string) (int64, bool) {
	s = strings.TrimSpace(s)
	if _, v, ok := strings.Cut(s, "="); ok {
		s = v
	}
	n, err := strconv.ParseInt(strings.Fields(s + " ")[0], 10, 64)
	return n, err == nil
}

// ParseID lit INFO ID (« "HP LaserJet M404" »).
func ParseID(s string) string { return strings.Trim(strings.TrimSpace(s), `"`) }
