package spooler

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/maxb1906/casse/pkg/i18n"
	"github.com/maxb1906/casse/pkg/safety"
)

type fakeOps struct {
	dir     string
	running bool
	calls   []string
	failDel bool
}

func (f *fakeOps) StopSpooler(context.Context) error {
	f.calls = append(f.calls, "stop")
	f.running = false
	return nil
}
func (f *fakeOps) StartSpooler(context.Context) error {
	f.calls = append(f.calls, "start")
	f.running = true
	return nil
}
func (f *fakeOps) SpoolerRunning() bool { return f.running }
func (f *fakeOps) SpoolDir() string     { return f.dir }
func (f *fakeOps) CancelJob(p string, id uint32) error {
	f.calls = append(f.calls, "cancel")
	return nil
}
func (f *fakeOps) DeleteQueue(n string) error {
	f.calls = append(f.calls, "delq:"+n)
	if f.failDel {
		return errors.New("accès refusé")
	}
	return nil
}
func (f *fakeOps) ExportQueue(n, dir string) ([]string, error) {
	p := filepath.Join(dir, "file.printui.dat")
	return []string{p}, os.WriteFile(p, []byte("x"), 0o600)
}
func (f *fakeOps) DeletePort(n string) error        { f.calls = append(f.calls, "delp:"+n); return nil }
func (f *fakeOps) KillIsolationHosts() (int, error) { return 2, nil }
func (f *fakeOps) EnableOperationalLog() error      { f.calls = append(f.calls, "log"); return nil }

var yes = safety.ConfirmFunc(func(context.Context, safety.Summary) (bool, error) { return true, nil })

func TestPurgePlan(t *testing.T) {
	dir := t.TempDir()
	for _, n := range []string{"00007.SPL", "00007.SHD"} {
		_ = os.WriteFile(filepath.Join(dir, n), []byte("data-"+n), 0o600)
	}
	ops := &fakeOps{dir: dir, running: true}
	bk := t.TempDir()
	s := snapshot()
	p := PurgePlan(i18n.For("fr"), s, ops, bk)
	sum := p.Simulate(context.Background())
	if len(sum.Steps) != 4 || !sum.Steps[1].Destructive || !sum.Steps[1].HasBackup || len(sum.Steps[1].Effects) < 3 {
		t.Fatalf("%+v", sum)
	}
	// Refus : rien n'est touché.
	if _, err := safety.Execute(context.Background(), p, safety.Deny, safety.MemoryJournal()); !errors.Is(err, safety.ErrRefused) || len(ops.calls) != 0 {
		t.Fatal("refus")
	}
	res, err := safety.Execute(context.Background(), p, yes, safety.MemoryJournal())
	if err != nil || res.Done != 4 {
		t.Fatal(res, err)
	}
	if ents, _ := os.ReadDir(dir); len(ents) != 0 {
		t.Fatal("dossier non purgé")
	}
	found := 0
	_ = filepath.Walk(bk, func(p string, fi os.FileInfo, _ error) error {
		if fi != nil && !fi.IsDir() && strings.HasSuffix(p, ".SPL") {
			found++
		}
		return nil
	})
	if found != 1 || strings.Join(ops.calls, ",") != "stop,start" {
		t.Fatalf("sauvegarde %d, appels %v", found, ops.calls)
	}
}

func TestDeleteQueueAndPort(t *testing.T) {
	ops := &fakeOps{}
	s := snapshot()
	bk := t.TempDir()
	res, err := safety.Execute(context.Background(), DeleteQueuePlan(i18n.For("nl"), ops, s, "HP Accueil (Copie 1)", bk), yes, safety.MemoryJournal())
	if err != nil || res.Done != 1 || ops.calls[0] != "delq:HP Accueil (Copie 1)" {
		t.Fatal(res, err)
	}
	if len(res.Entries) < 3 || len(res.Entries[2].Backups) != 2 {
		t.Fatalf("export préalable absent: %+v", res.Entries)
	}
	// Port utilisé : refusé à la simulation et à l'exécution.
	p := DeletePortPlan(i18n.For("fr"), ops, s, "IP_10.1.2.30", bk)
	if sum := p.Simulate(context.Background()); sum.Steps[0].SimError == "" {
		t.Fatal("port utilisé non signalé")
	}
	if _, err := safety.Execute(context.Background(), p, yes, safety.MemoryJournal()); err == nil {
		t.Fatal("suppression d'un port utilisé")
	}
	if _, err := safety.Execute(context.Background(), DeletePortPlan(i18n.For("fr"), ops, s, "IP_10.5.5.5", bk), yes, safety.MemoryJournal()); err != nil {
		t.Fatal(err)
	}
	ops.failDel = true
	if _, err := safety.Execute(context.Background(), DeleteQueuePlan(i18n.For("fr"), ops, s, "Fantôme", bk), yes, safety.MemoryJournal()); err == nil {
		t.Fatal("échec non remonté")
	}
}
