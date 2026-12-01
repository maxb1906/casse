package serial

import (
	"bytes"
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"sync"
	"time"
	"unicode"
)

// Chunk est un bloc reçu ou envoyé, horodaté.
type Chunk struct {
	Time time.Time `json:"time"`
	Dir  string    `json:"dir"` // rx, tx
	Data []byte    `json:"data"`
	Hex  string    `json:"hex"`
	Text string    `json:"text"`
}

// NewChunk construit un bloc avec ses deux représentations.
func NewChunk(dir string, data []byte) Chunk {
	return Chunk{Time: time.Now(), Dir: dir, Data: append([]byte(nil), data...), Hex: HexDump(data), Text: Printable(data)}
}

// HexDump : « 53 20 53 0D 0A ».
func HexDump(b []byte) string {
	var sb strings.Builder
	for i, c := range b {
		if i > 0 {
			sb.WriteByte(' ')
		}
		fmt.Fprintf(&sb, "%02X", c)
	}
	return sb.String()
}

// Printable rend les octets lisibles (« <CR><LF> », « <02> »…).
func Printable(b []byte) string {
	names := map[byte]string{0x00: "<NUL>", 0x02: "<STX>", 0x03: "<ETX>", 0x04: "<EOT>", 0x05: "<ENQ>", 0x06: "<ACK>",
		0x0A: "<LF>", 0x0D: "<CR>", 0x10: "<DLE>", 0x11: "<XON>", 0x13: "<XOFF>", 0x15: "<NAK>", 0x1B: "<ESC>"}
	var sb strings.Builder
	for _, c := range b {
		switch {
		case names[c] != "":
			sb.WriteString(names[c])
		case c >= 0x20 && c < 0x7f:
			sb.WriteByte(c)
		default:
			fmt.Fprintf(&sb, "<%02X>", c)
		}
	}
	return sb.String()
}

// Session lit en continu un port et diffuse les blocs.
type Session struct {
	Port   Port
	OnData func(Chunk)
	mu     sync.Mutex
	rec    *os.File
	cancel context.CancelFunc
	done   chan struct{}
}

// Start lance la lecture.
func (s *Session) Start(ctx context.Context) {
	ctx, s.cancel = context.WithCancel(ctx)
	s.done = make(chan struct{})
	go func() {
		defer close(s.done)
		buf := make([]byte, 4096)
		for ctx.Err() == nil {
			n, err := s.Port.Read(buf)
			if n > 0 {
				s.emit(NewChunk("rx", buf[:n]))
			}
			if err != nil && !errors.Is(err, io.EOF) && ctx.Err() == nil {
				time.Sleep(50 * time.Millisecond)
			}
		}
	}()
}

// Send écrit des données et les journalise.
func (s *Session) Send(b []byte) error {
	if _, err := s.Port.Write(b); err != nil {
		return err
	}
	s.emit(NewChunk("tx", b))
	return nil
}

func (s *Session) emit(c Chunk) {
	s.mu.Lock()
	if s.rec != nil {
		fmt.Fprintf(s.rec, "%s %s %-48s %s\n", c.Time.Format("15:04:05.000"), strings.ToUpper(c.Dir), c.Hex, c.Text)
	}
	s.mu.Unlock()
	if s.OnData != nil {
		s.OnData(c)
	}
}

// Record démarre l'enregistrement de la session dans un fichier texte.
func (s *Session) Record(path string) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	fmt.Fprintf(f, "# Trame — session %s — %s\n", s.Port.Config().String(), time.Now().Format(time.RFC3339))
	s.mu.Lock()
	s.rec = f
	s.mu.Unlock()
	return nil
}

// Stop arrête la lecture et l'enregistrement.
func (s *Session) Stop() {
	if s.cancel != nil {
		s.cancel()
		<-s.done
	}
	s.mu.Lock()
	if s.rec != nil {
		_ = s.rec.Close()
		s.rec = nil
	}
	s.mu.Unlock()
}

// LoopResult est le résultat d'un test de boucle (bouchon TX↔RX).
type LoopResult struct {
	Sent     int           `json:"sent"`
	Received int           `json:"received"`
	Errors   int           `json:"errors"` // octets différents
	OK       bool          `json:"ok"`
	Latency  time.Duration `json:"latency"`
	Lines    *Lines        `json:"lines,omitempty"` // test DTR→DSR/DCD, RTS→CTS (bouchon câblé)
}

// Loopback envoie un motif aléatoire et vérifie qu'il revient à l'identique.
func Loopback(p Port, size int, timeout time.Duration) (LoopResult, error) {
	if size <= 0 {
		size = 256
	}
	pat := make([]byte, size)
	_, _ = rand.Read(pat)
	_ = p.Flush()
	t0 := time.Now()
	if _, err := p.Write(pat); err != nil {
		return LoopResult{}, err
	}
	got := make([]byte, 0, size)
	buf := make([]byte, size)
	first := time.Duration(0)
	deadline := time.Now().Add(timeout)
	for len(got) < size && time.Now().Before(deadline) {
		n, _ := p.Read(buf)
		if n > 0 && first == 0 {
			first = time.Since(t0)
		}
		got = append(got, buf[:n]...)
	}
	r := LoopResult{Sent: size, Received: len(got), Latency: first}
	for i := 0; i < size; i++ {
		if i >= len(got) || got[i] != pat[i] {
			r.Errors++
		}
	}
	r.OK = r.Errors == 0 && len(got) == size
	return r, nil
}

// BaudScore est le score d'un débit essayé.
type BaudScore struct {
	Baud      int     `json:"baud"`
	Bytes     int     `json:"bytes"`
	Printable float64 `json:"printable"`
	Score     float64 `json:"score"`
	Sample    string  `json:"sample"`
}

// Score évalue des octets reçus : proportion d'ASCII imprimable et de
// fins de ligne plausibles (un mauvais débit produit des octets aléatoires).
func Score(b []byte) (printable, score float64) {
	if len(b) == 0 {
		return 0, 0
	}
	good, eol := 0, 0
	for _, c := range b {
		if (c >= 0x20 && c < 0x7f) || c == '\r' || c == '\n' || c == '\t' || c == 0x02 || c == 0x03 {
			good++
		}
		if c == '\n' || c == '\r' || c == 0x03 {
			eol++
		}
	}
	printable = float64(good) / float64(len(b))
	score = printable
	if eol > 0 {
		score += 0.1
	}
	if bytes.ContainsFunc(b, func(r rune) bool { return unicode.IsDigit(r) }) {
		score += 0.05
	}
	return printable, score
}

// DetectBaud essaie les débits courants : écoute (et envoie probe si non
// vide) pendant listen à chaque débit, et renvoie le meilleur score.
func DetectBaud(ctx context.Context, p Port, bauds []int, probe []byte, listen time.Duration) (BaudScore, []BaudScore, error) {
	if len(bauds) == 0 {
		bauds = CommonBauds
	}
	cfg := p.Config()
	var all []BaudScore
	best := BaudScore{}
	for _, b := range bauds {
		if ctx.Err() != nil {
			break
		}
		c := cfg
		c.Baud = b
		if err := p.Reconfigure(c); err != nil {
			continue
		}
		_ = p.Flush()
		if len(probe) > 0 {
			_, _ = p.Write(probe)
		}
		var got []byte
		buf := make([]byte, 1024)
		end := time.Now().Add(listen)
		for time.Now().Before(end) && len(got) < 4096 {
			n, _ := p.Read(buf)
			got = append(got, buf[:n]...)
		}
		pr, sc := Score(got)
		bs := BaudScore{Baud: b, Bytes: len(got), Printable: pr, Score: sc, Sample: Printable(trim(got, 64))}
		all = append(all, bs)
		if sc > best.Score {
			best = bs
		}
	}
	_ = p.Reconfigure(cfg)
	if best.Baud == 0 {
		return best, all, errors.New("aucune donnée exploitable reçue : l'appareil n'émet pas spontanément (essayer un profil qui l'interroge)")
	}
	return best, all, nil
}

func trim(b []byte, n int) []byte {
	if len(b) > n {
		return b[:n]
	}
	return b
}
