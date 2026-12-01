package display

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/maxb1906/casse/pkg/eventlog"
)

var liveKernelRe = regexp.MustCompile(`(?is)LiveKernelEvent.*?\b(141|117|1a1|1a8)\b`)

// TDRsFromEvents extrait les réinitialisations du pilote graphique :
// Display 4101 (journal Système) et rapports WER LiveKernelEvent 141/117.
func TDRsFromEvents(system, application []eventlog.Event) []TDR {
	var out []TDR
	for _, e := range system {
		if e.EventID == 4101 && strings.EqualFold(e.Provider, "Display") {
			d := ""
			if len(e.Values) > 0 {
				d = e.Values[0]
			}
			out = append(out, TDR{Time: e.Time, Source: "display-4101", Detail: d})
		}
	}
	for _, e := range application {
		if e.EventID != 1001 {
			continue
		}
		text := e.Message + " " + strings.Join(e.Values, " ")
		if m := liveKernelRe.FindStringSubmatch(text); m != nil {
			out = append(out, TDR{Time: e.Time, Source: "livekernel-" + strings.ToLower(m[1])})
		}
	}
	return out
}

// TDRDumps liste les rapports LiveKernelReports\WATCHDOG (droits admin requis).
func TDRDumps(root string, since time.Duration) []TDR {
	var out []TDR
	for _, dir := range []string{"WATCHDOG", ""} {
		files, _ := filepath.Glob(filepath.Join(root, "LiveKernelReports", dir, "*.dmp"))
		for _, f := range files {
			fi, err := os.Stat(f)
			if err != nil || time.Since(fi.ModTime()) > since {
				continue
			}
			out = append(out, TDR{Time: fi.ModTime(), Source: "dump", Detail: filepath.Base(f)})
		}
	}
	return out
}

// CollectTDR lit les journaux et les rapports (30 jours).
func CollectTDR(r eventlog.Reader, windir string) []TDR {
	since := 30 * 24 * time.Hour
	sys, _ := r.Read(eventlog.Query{Channel: "System", XPath: eventlog.BuildXPath("Display", []int{4101}, since), Max: 200})
	app, _ := r.Read(eventlog.Query{Channel: "Application", XPath: eventlog.BuildXPath("Windows Error Reporting", []int{1001}, since), Max: 300})
	out := TDRsFromEvents(sys, app)
	// Les dumps doublonnent les événements : ajoutés seulement si aucun événement.
	if len(out) == 0 {
		out = append(out, TDRDumps(windir, since)...)
	}
	return out
}
