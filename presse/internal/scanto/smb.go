// Package scanto diagnostique le « scan vers dossier » (SMB) et le « scan
// vers courriel » (SMTP) des multifonctions : joignabilité, dialectes SMB
// acceptés (SMBv1 !), signature, TLS du relais SMTP. Lecture seule.
package scanto

import (
	"context"
	"time"

	"github.com/maxb1906/socle/v2/smbprobe"
)

// SMBInfo résume la négociation SMB avec un serveur de fichiers
// (sonde partagée socle/smbprobe, aussi utilisée par Raccord).
type SMBInfo = smbprobe.Info

// ProbeSMB négocie SMB2/3 puis teste SMBv1, sans authentification.
func ProbeSMB(ctx context.Context, host string, port int, timeout time.Duration) SMBInfo {
	return smbprobe.Probe(ctx, host, port, timeout)
}
