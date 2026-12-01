// Commande benchd lance le banc de test (agent SNMP, serveur IPP, écouteur
// 9100) sur des ports fixes, pour les essais manuels et les captures d'UI.
//
//	go run ./tools/benchd -snmprec pkg/testbench/testdata/kyocera-m5526.snmprec
package main

import (
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"time"

	"github.com/maxb1906/casse/pkg/testbench"
	"github.com/maxb1906/casse/presse/benchkit"
)

func main() {
	rec := flag.String("snmprec", "pkg/testbench/testdata/hp-m404.snmprec", "enregistrement SNMP")
	snmpAddr := flag.String("snmp", "127.0.0.1:16161", "")
	ippAddr := flag.String("ipp", "127.0.0.1:16631", "")
	rawAddr := flag.String("raw", "127.0.0.1:19100", "")
	flag.Parse()
	recs, err := testbench.LoadSNMPRec(*rec)
	if err != nil {
		log.Fatal(err)
	}
	a, err := testbench.StartSNMPAgent(*snmpAddr, recs)
	if err != nil {
		log.Fatal(err)
	}
	defer a.Close()
	s := benchkit.JammedHP()
	go func() {
		srv := &http.Server{Addr: *ippAddr, Handler: s, ReadHeaderTimeout: time.Second}
		log.Println(srv.ListenAndServe())
	}()
	r, err := testbench.StartRaw(*rawAddr, map[string]string{"@PJL INFO ID": `"HP LaserJet Pro M404dn"`,
		"@PJL INFO STATUS": "CODE=10006\r\nDISPLAY=\"Toner low\"\r\nONLINE=TRUE", "@PJL INFO PAGECOUNT": "48100"})
	if err != nil {
		log.Fatal(err)
	}
	defer r.Close()
	fmt.Printf("banc prêt : snmp %s, ipp %s, raw %s\n", *snmpAddr, *ippAddr, *rawAddr)
	ch := make(chan os.Signal, 1)
	signal.Notify(ch, os.Interrupt)
	<-ch
}
