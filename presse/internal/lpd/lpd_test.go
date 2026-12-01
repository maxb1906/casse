package lpd

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/maxb1906/casse/pkg/testbench"
)

func TestSend(t *testing.T) {
	s, err := testbench.StartLPD("127.0.0.1:0", "raw")
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if err := Send(context.Background(), s.Addr, "raw", "jdupont", "Page de test", []byte("%!PS\n"), 2*time.Second); err != nil {
		t.Fatal(err)
	}
	time.Sleep(50 * time.Millisecond)
	j := s.Jobs()
	if len(j) != 1 || string(j[0].Data) != "%!PS\n" || !strings.Contains(j[0].Control, "Pjdupont") || !strings.Contains(j[0].Control, "JPage_de_test") {
		t.Fatalf("%+v", j)
	}
	if err := Send(context.Background(), s.Addr, "inconnue", "u", "x", []byte("a"), time.Second); err == nil {
		t.Fatal("file inconnue acceptée")
	}
}
