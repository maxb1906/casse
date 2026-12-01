// Package lpd envoie un travail par LPD (RFC 1179, port 515).
package lpd

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"net"
	"os"
	"strings"
	"time"
)

// Send transmet data à la file queue. Le RFC impose un port source
// réservé (721-731) : la plupart des imprimantes l'ignorent ; celles qui
// l'exigent refuseront (limite documentée, il faudrait des droits élevés).
func Send(ctx context.Context, addr, queue, user, jobName string, data []byte, timeout time.Duration) error {
	d := net.Dialer{Timeout: timeout}
	c, err := d.DialContext(ctx, "tcp", addr)
	if err != nil {
		return err
	}
	defer func() { _ = c.Close() }()
	_ = c.SetDeadline(time.Now().Add(timeout + time.Duration(len(data)/50000)*time.Second))
	br := bufio.NewReader(c)
	ack := func(step string) error {
		b, err := br.ReadByte()
		if err != nil {
			return fmt.Errorf("LPD %s : %w", step, err)
		}
		if b != 0 {
			return fmt.Errorf("LPD %s : refus (code %d)", step, b)
		}
		return nil
	}
	host, _ := os.Hostname()
	host = sanitize(host, 31)
	if host == "" {
		host = "casse"
	}
	jobNum := fmt.Sprintf("%03d", time.Now().UnixNano()%1000)
	if _, err := fmt.Fprintf(c, "\x02%s\n", sanitize(queue, 64)); err != nil {
		return err
	}
	if err := ack("file"); err != nil {
		return err
	}
	ctl := fmt.Sprintf("H%s\nP%s\nJ%s\nldfA%s%s\nUdfA%s%s\nN%s\n", host, sanitize(user, 31), sanitize(jobName, 99), jobNum, host, jobNum, host, sanitize(jobName, 131))
	if _, err := fmt.Fprintf(c, "\x02%d cfA%s%s\n", len(ctl), jobNum, host); err != nil {
		return err
	}
	if err := ack("contrôle"); err != nil {
		return err
	}
	if _, err := io.WriteString(c, ctl+"\x00"); err != nil {
		return err
	}
	if err := ack("contrôle (données)"); err != nil {
		return err
	}
	if _, err := fmt.Fprintf(c, "\x03%d dfA%s%s\n", len(data), jobNum, host); err != nil {
		return err
	}
	if err := ack("document"); err != nil {
		return err
	}
	if _, err := c.Write(append(data, 0)); err != nil {
		return err
	}
	return ack("document (données)")
}

func sanitize(s string, max int) string {
	s = strings.Map(func(r rune) rune {
		if r < 0x21 || r > 0x7e {
			return '_'
		}
		return r
	}, s)
	if len(s) > max {
		s = s[:max]
	}
	return s
}
