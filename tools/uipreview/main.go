// Commande uipreview sert l'interface d'un outil dans un navigateur, avec
// son vrai backend Go (mode CLI de la devbox), pour tester l'UI sans
// Windows. Outil de développement uniquement (jamais lié dans les exe).
//
//	go run ./tools/uipreview -tool presse -addr 127.0.0.1:8765
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/maxb1906/casse/console"
	"github.com/maxb1906/casse/feuillet"
	"github.com/maxb1906/casse/mire"
	"github.com/maxb1906/casse/pkg/app"
	"github.com/maxb1906/casse/pkg/uikit"
	"github.com/maxb1906/casse/presse"
	"github.com/maxb1906/casse/trame"
)

var tools = map[string]func() *app.Tool{
	"presse":   presse.Tool,
	"mire":     mire.Tool,
	"trame":    trame.Tool,
	"console":  console.Tool,
	"feuillet": feuillet.Tool,
}

const shim = `<script>
window.__casseMock = async (method, args) => {
  const r = await fetch("/__call", {method: "POST", body: JSON.stringify({method, args: JSON.stringify(args === undefined ? null : args)})});
  const t = await r.text();
  if (!r.ok) throw new Error(t);
  return t === "" ? null : JSON.parse(t);
};
(async function poll(){ for(;;){ try { const r = await fetch("/__events"); for (const e of await r.json()) window.Casse && window.Casse._emit(e.name, e.data); } catch(_) { await new Promise(r=>setTimeout(r,500)); } } })();
</script>`

type event struct {
	Name string `json:"name"`
	Data any    `json:"data"`
}

func main() {
	name := flag.String("tool", "presse", "outil")
	addr := flag.String("addr", "127.0.0.1:8765", "adresse")
	flag.Parse()
	mk, ok := tools[*name]
	if !ok {
		log.Fatalf("outil inconnu : %s", *name)
	}
	t := mk()
	var mu sync.Mutex
	var queue []event
	cond := sync.NewCond(&mu)
	b := app.NewBridge(t, nil, func(n string, d any) {
		mu.Lock()
		queue = append(queue, event{n, d})
		mu.Unlock()
		cond.Broadcast()
	})
	fsys := uikit.Merge(t.Assets)
	files := http.FileServer(http.FS(fsys))
	mux := http.NewServeMux()
	mux.HandleFunc("/__call", func(w http.ResponseWriter, r *http.Request) {
		var req struct{ Method, Args string }
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, err.Error(), 400)
			return
		}
		res, err := b.CallJSON(context.Background(), req.Method, req.Args)
		if err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
		_, _ = io.WriteString(w, res)
	})
	mux.HandleFunc("/__events", func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		deadline := time.Now().Add(20 * time.Second)
		for len(queue) == 0 && time.Now().Before(deadline) {
			go func() { time.Sleep(time.Second); cond.Broadcast() }()
			cond.Wait()
		}
		q := queue
		queue = nil
		mu.Unlock()
		if q == nil {
			q = []event{}
		}
		_ = json.NewEncoder(w).Encode(q)
	})
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/" || r.URL.Path == "/index.html" {
			data, err := fsReadFile(fsys, "index.html")
			if err != nil {
				http.Error(w, err.Error(), 500)
				return
			}
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = io.WriteString(w, strings.Replace(string(data), "<script src=\"uikit/casse.js\"></script>", shim+"<script src=\"uikit/casse.js\"></script>", 1))
			return
		}
		files.ServeHTTP(w, r)
	})
	fmt.Printf("http://%s/\n", *addr)
	srv := &http.Server{Addr: *addr, Handler: mux, ReadHeaderTimeout: 5 * time.Second}
	log.Fatal(srv.ListenAndServe())
}
