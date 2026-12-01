package ipp

import (
	"net/http"
	"sync"
)

// TestServer est un serveur IPP de banc de test (équivalent minimal
// d'ippeveprinter) : il répond à Get-Printer-Attributes, Get-Jobs et
// Print-Job, et conserve les documents reçus.
type TestServer struct {
	Printer Group // attributs renvoyés (TagPrinter)
	Jobs    []Job
	mu      sync.Mutex
	Docs    [][]byte
	Formats map[string]bool
}

// NewTestServer crée un serveur avec des attributs plausibles.
func NewTestServer(makeModel string) *TestServer {
	s := &TestServer{Printer: Group{Tag: TagPrinter}, Formats: map[string]bool{"application/octet-stream": true, "application/postscript": true,
		"application/vnd.hp-PCL": true, "application/vnd.hp-PCLXL": true, "text/plain": true, "image/pwg-raster": true}}
	p := &s.Printer
	p.Add("printer-make-and-model", TagText, makeModel)
	p.Add("printer-name", TagName, "banc")
	p.Add("printer-state", TagEnum, int32(3))
	p.Add("printer-state-reasons", TagKeyword, "none")
	p.Add("printer-is-accepting-jobs", TagBoolean, true)
	p.Add("ipp-versions-supported", TagKeyword, "1.1", "2.0")
	fm := []any{}
	for f := range s.Formats {
		fm = append(fm, f)
	}
	p.Add("document-format-supported", TagMimeType, fm...)
	p.Add("queued-job-count", TagInteger, int32(0))
	return s
}

// Set remplace un attribut.
func (s *TestServer) Set(name string, tag byte, vals ...any) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i, a := range s.Printer.Attrs {
		if a.Name == name {
			s.Printer.Attrs = append(s.Printer.Attrs[:i], s.Printer.Attrs[i+1:]...)
			break
		}
	}
	s.Printer.Add(name, tag, vals...)
}

// ServeHTTP implémente http.Handler.
func (s *TestServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "POST attendu", http.StatusMethodNotAllowed)
		return
	}
	req, err := Decode(r.Body)
	resp := &Message{Major: 2, Code: StatusOK}
	if err != nil {
		resp.Code = StatusClientBadRequest
	} else {
		resp.RequestID = req.RequestID
		op := Group{Tag: TagOperation}
		op.Add("attributes-charset", TagCharset, "utf-8")
		op.Add("attributes-natural-language", TagLanguage, "en")
		resp.Groups = append(resp.Groups, op)
		s.mu.Lock()
		switch req.Code {
		case OpGetPrinterAttributes:
			resp.Groups = append(resp.Groups, s.Printer)
		case OpGetJobs:
			for _, j := range s.Jobs {
				g := Group{Tag: TagJob}
				g.Add("job-id", TagInteger, int32(j.ID))
				g.Add("job-name", TagName, j.Name)
				g.Add("job-originating-user-name", TagName, j.User)
				st := map[string]int32{"pending": 3, "held": 4, "processing": 5, "stopped": 6}[j.State]
				g.Add("job-state", TagEnum, st)
				rs := []any{}
				for _, x := range j.Reasons {
					rs = append(rs, x)
				}
				g.Add("job-state-reasons", TagKeyword, rs...)
				resp.Groups = append(resp.Groups, g)
			}
		case OpPrintJob:
			f := req.Group(TagOperation).Attr("document-format").Strings()
			if len(f) > 0 && !s.Formats[f[0]] {
				resp.Code = 0x040A // client-error-document-format-not-supported
				break
			}
			s.Docs = append(s.Docs, req.Data)
			g := Group{Tag: TagJob}
			g.Add("job-id", TagInteger, int32(len(s.Docs)))
			g.Add("job-state", TagEnum, int32(9))
			resp.Groups = append(resp.Groups, g)
		default:
			resp.Code = 0x0501
		}
		s.mu.Unlock()
	}
	b, _ := resp.Encode()
	w.Header().Set("Content-Type", "application/ipp")
	_, _ = w.Write(b)
}

// Received renvoie les documents reçus.
func (s *TestServer) Received() [][]byte {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([][]byte(nil), s.Docs...)
}
