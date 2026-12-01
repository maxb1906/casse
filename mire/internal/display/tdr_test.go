package display

import (
	"testing"
	"time"

	"github.com/maxb1906/casse/pkg/eventlog"
)

func TestTDRsFromEvents(t *testing.T) {
	now := time.Now()
	sys := []eventlog.Event{{EventID: 4101, Provider: "Display", Time: now, Values: []string{"igfx"}}, {EventID: 7, Provider: "disk"}}
	app := []eventlog.Event{{EventID: 1001, Message: "Récipient d'erreurs , type 0\nNom d'événement : LiveKernelEvent\nRéponse : Non disponible\nSignature du problème :\nP1 : 141\nP2 : ffffc5…"},
		{EventID: 1001, Message: "Nom d'événement : APPCRASH"}}
	got := TDRsFromEvents(sys, app)
	if len(got) != 2 || got[0].Detail != "igfx" || got[1].Source != "livekernel-141" {
		t.Fatalf("%+v", got)
	}
}
