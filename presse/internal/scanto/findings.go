package scanto

import (
	"strconv"
	"time"

	"github.com/maxb1906/casse/pkg/i18n"
	"github.com/maxb1906/casse/pkg/report"
	_ "github.com/maxb1906/casse/presse/internal/loc" // catalogues
)

// SMBFindings tire les constats « scan vers dossier ».
func SMBFindings(l i18n.Localizer, i SMBInfo, local *LocalSMB) []report.Finding {
	var out []report.Finding
	add := func(code string, sev report.Severity, key string, e map[string]string, args ...any) {
		f := report.Finding{Code: code, Severity: sev, Title: l.T(key, args...), Subject: i.Host, Source: "smb", Evidence: e}
		if d := l.T(key + ".detail"); d != key+".detail" {
			f.Detail = d
		}
		if d := l.T(key + ".fix"); d != key+".fix" {
			f.Remediation = d
		}
		out = append(out, f)
	}
	if !i.Reachable {
		add("presse.smb.unreachable", report.SevProblem, "presse.smb.unreachable", map[string]string{"error": i.Error}, i.Host)
		return out
	}
	add("presse.smb.reachable", report.SevOK, "presse.smb.reachable", map[string]string{"max_dialect": i.MaxDialect}, i.Host, i.MaxDialect)
	if !i.SMB1 {
		add("presse.smb.nosmb1", report.SevInfo, "presse.smb.nosmb1", nil)
	} else {
		add("presse.smb.smb1", report.SevWarning, "presse.smb.smb1", nil)
	}
	if i.SigningRequired {
		add("presse.smb.signing", report.SevInfo, "presse.smb.signing", nil)
	}
	if local != nil {
		if !local.ServerRunning && local.ServerSMB1 != nil {
			add("presse.smb.local.noserver", report.SevProblem, "presse.smb.local.noserver", nil)
		}
		if len(local.Shares) > 0 {
			add("presse.smb.local.shares", report.SevInfo, "presse.smb.local.shares", nil, len(local.Shares))
		}
	}
	return out
}

// SMTPFindings tire les constats « scan vers courriel ».
func SMTPFindings(l i18n.Localizer, i SMTPInfo) []report.Finding {
	var out []report.Finding
	subj := i.Host + ":" + strconv.Itoa(i.Port)
	add := func(code string, sev report.Severity, key string, e map[string]string, args ...any) {
		f := report.Finding{Code: code, Severity: sev, Title: l.T(key, args...), Subject: subj, Source: "smtp", Evidence: e}
		if d := l.T(key + ".detail"); d != key+".detail" {
			f.Detail = d
		}
		if d := l.T(key + ".fix"); d != key+".fix" {
			f.Remediation = d
		}
		out = append(out, f)
	}
	if !i.Reachable {
		add("presse.smtp.unreachable", report.SevProblem, "presse.smtp.unreachable", map[string]string{"error": i.Error})
		return out
	}
	if i.Error != "" {
		add("presse.smtp.error", report.SevProblem, "presse.smtp.error", map[string]string{"error": i.Error}, i.Error)
		return out
	}
	add("presse.smtp.ok", report.SevOK, "presse.smtp.ok", map[string]string{"banner": i.Banner})
	switch i.TLSVersion {
	case "":
		add("presse.smtp.notls", report.SevWarning, "presse.smtp.notls", nil)
	case "TLS 1.0", "TLS 1.1":
		add("presse.smtp.oldtls", report.SevWarning, "presse.smtp.oldtls", nil, i.TLSVersion)
	default:
		add("presse.smtp.tls", report.SevOK, "presse.smtp.tls", nil, i.TLSVersion)
	}
	if i.TLSVersion != "" && !i.CertValid {
		add("presse.smtp.cert", report.SevWarning, "presse.smtp.cert", map[string]string{"error": i.CertError, "subject": i.CertSubject})
	}
	if !i.CertNotAfter.IsZero() && time.Until(i.CertNotAfter) < 30*24*time.Hour {
		add("presse.smtp.certexpiry", report.SevWarning, "presse.smtp.certexpiry", nil, i.CertNotAfter.Format("2006-01-02"))
	}
	return out
}
