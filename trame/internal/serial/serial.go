// Package serial fournit la console série RS-232 de Trame : ouverture et
// paramétrage des ports, lignes de contrôle, session horodatée ASCII/HEX
// avec enregistrement, test de boucle, détection du débit et profils
// d'équipements. Implémentations : Windows (API Comm) et Unix (termios,
// utilisée pour les tests sur paires pty).
package serial

import (
	"errors"
	"fmt"
	"io"
	"strings"
	"time"
)

// Config est le paramétrage d'un port.
type Config struct {
	Port     string  `json:"port"`
	Baud     int     `json:"baud"`
	DataBits int     `json:"data_bits"` // 5–8
	Parity   string  `json:"parity"`    // N, E, O, M, S
	StopBits float64 `json:"stop_bits"` // 1, 1.5, 2
	Flow     string  `json:"flow"`      // none, rtscts, xonxoff, dtrdsr
	// Timeout de lecture (une lecture rend la main après ce délai, éventuellement à vide).
	ReadTimeout time.Duration `json:"-"`
}

// Default renvoie 9600 8N1 sans contrôle de flux.
func Default(port string) Config {
	return Config{Port: port, Baud: 9600, DataBits: 8, Parity: "N", StopBits: 1, Flow: "none", ReadTimeout: 100 * time.Millisecond}
}

// Validate vérifie la configuration.
func (c *Config) Validate() error {
	if c.Port == "" {
		return errors.New("port non indiqué")
	}
	if c.Baud < 50 || c.Baud > 4000000 {
		return fmt.Errorf("débit invalide : %d", c.Baud)
	}
	if c.DataBits == 0 {
		c.DataBits = 8
	}
	if c.DataBits < 5 || c.DataBits > 8 {
		return fmt.Errorf("bits de données invalides : %d", c.DataBits)
	}
	c.Parity = strings.ToUpper(c.Parity)
	if c.Parity == "" {
		c.Parity = "N"
	}
	if !strings.Contains("NEOMS", c.Parity) || len(c.Parity) != 1 {
		return fmt.Errorf("parité invalide : %s", c.Parity)
	}
	if c.StopBits == 0 {
		c.StopBits = 1
	}
	if c.StopBits != 1 && c.StopBits != 1.5 && c.StopBits != 2 {
		return fmt.Errorf("bits d'arrêt invalides : %v", c.StopBits)
	}
	if c.Flow == "" {
		c.Flow = "none"
	}
	switch c.Flow {
	case "none", "rtscts", "xonxoff", "dtrdsr":
	default:
		return fmt.Errorf("contrôle de flux invalide : %s", c.Flow)
	}
	if c.ReadTimeout == 0 {
		c.ReadTimeout = 100 * time.Millisecond
	}
	return nil
}

// String rend « 9600 8N1 ».
func (c Config) String() string {
	sb := fmt.Sprint(c.StopBits)
	return fmt.Sprintf("%d %d%s%s %s", c.Baud, c.DataBits, c.Parity, sb, c.Flow)
}

// Lines est l'état des lignes de contrôle.
type Lines struct {
	DTR bool `json:"dtr"` // sortie
	RTS bool `json:"rts"` // sortie
	CTS bool `json:"cts"`
	DSR bool `json:"dsr"`
	RI  bool `json:"ri"`
	DCD bool `json:"dcd"`
	// Known est faux si l'état des entrées n'est pas lisible (pty, pilote).
	Known bool `json:"known"`
}

// Port est un port série ouvert.
type Port interface {
	io.ReadWriteCloser
	SetDTR(on bool) error
	SetRTS(on bool) error
	Lines() (Lines, error)
	Reconfigure(c Config) error
	Flush() error
	Config() Config
}

// Bauds courants (détection automatique, ordre de probabilité terrain).
var CommonBauds = []int{9600, 19200, 115200, 4800, 38400, 57600, 2400, 1200, 230400}
