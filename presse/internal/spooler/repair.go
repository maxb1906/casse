package spooler

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/maxb1906/socle/v2/app"
	"github.com/maxb1906/socle/v2/datadir"
	"github.com/maxb1906/socle/v2/i18n"
	"github.com/maxb1906/socle/v2/safety"
)

// Ops sont les opérations en écriture sur le spouleur (implémentées sous
// Windows ; factices dans les tests).
type Ops interface {
	StopSpooler(ctx context.Context) error
	StartSpooler(ctx context.Context) error
	SpoolerRunning() bool
	SpoolDir() string
	CancelJob(printer string, id uint32) error
	DeleteQueue(name string) error
	ExportQueue(name, dir string) ([]string, error)
	DeletePort(name string) error
	KillIsolationHosts() (int, error)
	EnableOperationalLog() error
}

// BackupRoot renvoie le dossier des sauvegardes de Presse : presse-data/
// sauvegardes à côté de l'exe ou dans --data (contrat v2).
func BackupRoot() string { return datadir.Sub("presse", app.DataDir, "sauvegardes") }

func stamp() string { return time.Now().Format("20060102-150405") }

// copyFile copie un fichier (sauvegarde) en conservant la date.
func copyFile(src, dst string) error {
	b, err := os.ReadFile(src)
	if err != nil {
		return err
	}
	if err := os.WriteFile(dst, b, 0o600); err != nil { //nolint:gosec // dst = dossier de sauvegarde de Presse + nom de fichier du spouleur
		return err
	}
	if fi, err := os.Stat(src); err == nil {
		_ = os.Chtimes(dst, fi.ModTime(), fi.ModTime())
	}
	return nil
}

// PurgePlan : arrêt du spouleur → sauvegarde de spool\PRINTERS → purge →
// redémarrage → vérification (cadrage §5.1 et §7).
func PurgePlan(l i18n.Localizer, s *Snapshot, ops Ops, backupRoot string) *safety.Plan {
	dir := ops.SpoolDir()
	backup := filepath.Join(backupRoot, "spool-"+stamp())
	p := safety.New("presse", l.T("presse.repair.purge"))
	p.Warnings = append(p.Warnings, l.T("presse.repair.purge.warn", len(s.Jobs)))
	p.Add(safety.Action{ID: "spooler.stop", Description: l.T("presse.repair.stop"), Target: "Spooler", NeedsAdmin: true,
		Run: ops.StopSpooler})
	p.Add(safety.Action{ID: "spooler.purge", Description: l.T("presse.repair.purgefiles"), Target: dir, Destructive: true, NeedsAdmin: true,
		Simulate: func(context.Context) ([]string, error) {
			var eff []string
			for _, j := range s.Jobs {
				eff = append(eff, fmt.Sprintf("%s — « %s » (%s, %d p.)", j.Printer, j.Document, j.User, j.Pages))
			}
			for _, f := range s.SpoolFiles {
				eff = append(eff, fmt.Sprintf("%s (%d o)", f.Name, f.Size))
			}
			return eff, nil
		},
		Backup: func(context.Context) ([]string, error) {
			if err := os.MkdirAll(backup, 0o700); err != nil {
				return nil, err
			}
			ents, err := os.ReadDir(dir)
			if err != nil {
				return nil, err
			}
			var out []string
			for _, e := range ents {
				if e.IsDir() {
					continue
				}
				if err := copyFile(filepath.Join(dir, e.Name()), filepath.Join(backup, e.Name())); err != nil {
					return out, err
				}
				out = append(out, filepath.Join(backup, e.Name()))
			}
			if len(out) == 0 {
				out = append(out, backup)
			}
			return out, nil
		},
		Run: func(context.Context) error {
			ents, err := os.ReadDir(dir)
			if err != nil {
				return err
			}
			for _, e := range ents {
				if !e.IsDir() {
					if err := os.Remove(filepath.Join(dir, e.Name())); err != nil {
						return err
					}
				}
			}
			return nil
		}})
	p.Add(safety.Action{ID: "spooler.start", Description: l.T("presse.repair.start"), Target: "Spooler", NeedsAdmin: true, Run: ops.StartSpooler})
	p.Add(safety.Action{ID: "spooler.verify", Description: l.T("presse.repair.verify"), Target: "Spooler", Run: func(context.Context) error {
		if !ops.SpoolerRunning() {
			return fmt.Errorf("%s", l.T("presse.repair.notrunning"))
		}
		return nil
	}})
	// Le spouleur doit être redémarré même si la purge échoue.
	p.StopOnError = true
	return p
}

// RestartPlan redémarre le spouleur.
func RestartPlan(l i18n.Localizer, ops Ops) *safety.Plan {
	p := safety.New("presse", l.T("presse.repair.restart"))
	p.Add(safety.Action{ID: "spooler.stop", Description: l.T("presse.repair.stop"), Target: "Spooler", NeedsAdmin: true, Run: ops.StopSpooler})
	p.Add(safety.Action{ID: "spooler.start", Description: l.T("presse.repair.start"), Target: "Spooler", NeedsAdmin: true, Run: ops.StartSpooler})
	return p
}

// CancelJobPlan annule un travail.
func CancelJobPlan(l i18n.Localizer, ops Ops, j Job) *safety.Plan {
	p := safety.New("presse", l.T("presse.repair.canceljob"))
	p.Add(safety.Action{ID: "job.cancel", Description: l.T("presse.repair.canceljob.one", j.Document, j.User), Target: j.Printer,
		Destructive: true, Run: func(context.Context) error { return ops.CancelJob(j.Printer, j.ID) }})
	return p
}

// DeleteQueuePlan supprime une file après export de sa configuration.
func DeleteQueuePlan(l i18n.Localizer, ops Ops, s *Snapshot, name, backupRoot string) *safety.Plan {
	dir := filepath.Join(backupRoot, "file-"+stamp())
	p := safety.New("presse", l.T("presse.repair.deletequeue"))
	p.Add(safety.Action{ID: "queue.delete", Description: l.T("presse.repair.deletequeue.one", name), Target: name, Destructive: true, NeedsAdmin: true,
		Simulate: func(context.Context) ([]string, error) {
			for _, q := range s.Queues {
				if q.Name == name {
					return []string{"driver: " + q.Driver, "port: " + q.Port, fmt.Sprintf("jobs: %d", q.Jobs)}, nil
				}
			}
			return nil, fmt.Errorf("file introuvable : %s", name)
		},
		Backup: func(context.Context) ([]string, error) {
			if err := os.MkdirAll(dir, 0o700); err != nil {
				return nil, err
			}
			out, err := ops.ExportQueue(name, dir)
			if err != nil {
				return out, err
			}
			for _, q := range s.Queues {
				if q.Name == name {
					b, _ := json.MarshalIndent(map[string]any{"queue": q, "ports": s.Ports}, "", "  ")
					f := filepath.Join(dir, "file.json")
					if err := os.WriteFile(f, b, 0o600); err != nil {
						return out, err
					}
					out = append(out, f)
				}
			}
			return out, nil
		},
		Run: func(context.Context) error { return ops.DeleteQueue(name) }})
	return p
}

// DeletePortPlan supprime un port inutilisé (configuration sauvegardée en JSON).
func DeletePortPlan(l i18n.Localizer, ops Ops, s *Snapshot, name, backupRoot string) *safety.Plan {
	p := safety.New("presse", l.T("presse.repair.deleteport"))
	var port *Port
	for i := range s.Ports {
		if s.Ports[i].Name == name {
			port = &s.Ports[i]
		}
	}
	p.Add(safety.Action{ID: "port.delete", Description: l.T("presse.repair.deleteport.one", name), Target: name, Destructive: true, NeedsAdmin: true,
		Simulate: func(context.Context) ([]string, error) {
			if port == nil {
				return nil, fmt.Errorf("port introuvable : %s", name)
			}
			for _, q := range s.Queues {
				if q.Port == name {
					return nil, fmt.Errorf("port utilisé par la file %s", q.Name)
				}
			}
			return []string{port.Kind + " " + port.Host}, nil
		},
		Backup: func(context.Context) ([]string, error) {
			if err := os.MkdirAll(backupRoot, 0o700); err != nil {
				return nil, err
			}
			f := filepath.Join(backupRoot, "port-"+stamp()+".json")
			b, _ := json.MarshalIndent(port, "", "  ")
			return []string{f}, os.WriteFile(f, b, 0o600)
		},
		Run: func(context.Context) error {
			for _, q := range s.Queues {
				if q.Port == name {
					return fmt.Errorf("port utilisé par la file %s", q.Name)
				}
			}
			return ops.DeletePort(name)
		}})
	return p
}

// IsolationPlan redémarre les hôtes d'isolation des pilotes.
func IsolationPlan(l i18n.Localizer, ops Ops, n int) *safety.Plan {
	p := safety.New("presse", l.T("presse.repair.isolation"))
	p.Add(safety.Action{ID: "isolation.restart", Description: l.T("presse.repair.isolation.one", n), Target: "PrintIsolationHost.exe", NeedsAdmin: true,
		Run: func(context.Context) error { _, err := ops.KillIsolationHosts(); return err }})
	return p
}

// EnableLogPlan active le journal PrintService/Operational.
func EnableLogPlan(l i18n.Localizer, ops Ops) *safety.Plan {
	p := safety.New("presse", l.T("presse.repair.enablelog"))
	p.Add(safety.Action{ID: "eventlog.enable", Description: l.T("presse.repair.enablelog"), Target: "Microsoft-Windows-PrintService/Operational",
		NeedsAdmin: true, Run: func(context.Context) error { return ops.EnableOperationalLog() }})
	return p
}
