package scanto

import (
	"context"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"net"
	"net/smtp"
	"strconv"
	"strings"
	"time"
)

// SMTPInfo résume le test d'un relais de courriel.
type SMTPInfo struct {
	Host         string    `json:"host"`
	Port         int       `json:"port"`
	Reachable    bool      `json:"reachable"`
	Banner       string    `json:"banner,omitempty"`
	Extensions   []string  `json:"extensions,omitempty"`
	STARTTLS     bool      `json:"starttls"`
	ImplicitTLS  bool      `json:"implicit_tls"`
	TLSVersion   string    `json:"tls_version,omitempty"`
	CertSubject  string    `json:"cert_subject,omitempty"`
	CertNotAfter time.Time `json:"cert_not_after,omitempty"`
	CertSHA256   string    `json:"cert_sha256,omitempty"`
	CertValid    bool      `json:"cert_valid"`
	CertError    string    `json:"cert_error,omitempty"`
	AuthMethods  []string  `json:"auth_methods,omitempty"`
	Error        string    `json:"error,omitempty"`
}

var tlsNames = map[uint16]string{tls.VersionTLS10: "TLS 1.0", tls.VersionTLS11: "TLS 1.1", tls.VersionTLS12: "TLS 1.2", tls.VersionTLS13: "TLS 1.3"}

func certInfo(info *SMTPInfo, st tls.ConnectionState, serverName string, roots *x509.CertPool) {
	info.TLSVersion = tlsNames[st.Version]
	if len(st.PeerCertificates) == 0 {
		return
	}
	c := st.PeerCertificates[0]
	sum := sha256.Sum256(c.Raw)
	info.CertSubject, info.CertNotAfter, info.CertSHA256 = c.Subject.String(), c.NotAfter, hex.EncodeToString(sum[:])
	inter := x509.NewCertPool()
	for _, ic := range st.PeerCertificates[1:] {
		inter.AddCert(ic)
	}
	_, err := c.Verify(x509.VerifyOptions{DNSName: serverName, Intermediates: inter, Roots: roots})
	info.CertValid = err == nil
	if err != nil {
		info.CertError = err.Error()
	}
}

// ProbeSMTP teste un relais SMTP sans s'authentifier ni envoyer de message.
// Port 465 : TLS implicite ; autres : STARTTLS si proposé. roots nil =
// magasin du système.
func ProbeSMTP(ctx context.Context, host string, port int, timeout time.Duration, roots *x509.CertPool) SMTPInfo {
	if port == 0 {
		port = 25
	}
	info := SMTPInfo{Host: host, Port: port}
	addr := net.JoinHostPort(host, strconv.Itoa(port))
	d := net.Dialer{Timeout: timeout}
	conn, err := d.DialContext(ctx, "tcp", addr)
	if err != nil {
		info.Error = err.Error()
		return info
	}
	info.Reachable = true
	_ = conn.SetDeadline(time.Now().Add(3 * timeout))
	tcfg := &tls.Config{ServerName: host, InsecureSkipVerify: true, MinVersion: tls.VersionTLS10} //nolint:gosec // diagnostic : le certificat est vérifié séparément
	if port == 465 {
		tc := tls.Client(conn, tcfg)
		if err := tc.HandshakeContext(ctx); err != nil {
			info.Error = err.Error()
			_ = conn.Close()
			return info
		}
		info.ImplicitTLS = true
		certInfo(&info, tc.ConnectionState(), host, roots)
		conn = tc
	}
	c, err := smtp.NewClient(conn, host)
	if err != nil {
		info.Error = err.Error()
		_ = conn.Close()
		return info
	}
	defer func() { _ = c.Close() }()
	if err := c.Hello("casse-presse.local"); err != nil {
		info.Error = err.Error()
		return info
	}
	for _, ext := range []string{"STARTTLS", "AUTH", "SIZE", "8BITMIME", "PIPELINING", "SMTPUTF8"} {
		if ok, param := c.Extension(ext); ok {
			info.Extensions = append(info.Extensions, strings.TrimSpace(ext+" "+param))
			if ext == "AUTH" {
				info.AuthMethods = strings.Fields(param)
			}
		}
	}
	if ok, _ := c.Extension("STARTTLS"); ok && !info.ImplicitTLS {
		info.STARTTLS = true
		if err := c.StartTLS(tcfg); err != nil {
			info.Error = "STARTTLS : " + err.Error()
			return info
		}
		if st, ok := c.TLSConnectionState(); ok {
			certInfo(&info, st, host, roots)
		}
	}
	_ = c.Quit()
	return info
}
