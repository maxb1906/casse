// Package display décrit la configuration d'affichage réelle (chemins
// QueryDisplayConfig, EDID, DPI, adaptateurs, couleur avancée, HDCP) et en
// tire les constats de Mire. L'analyse est en pur Go ; la collecte Windows
// est dans collect_windows.go.
package display

import (
	"time"

	"github.com/maxb1906/casse/mire/internal/edid"
	"github.com/maxb1906/socle/v2/eventlog"
)

// Adapter est une carte graphique (classe Display).
type Adapter struct {
	Name        string `json:"name"`
	InstanceID  string `json:"instance_id"`
	Service     string `json:"service"`
	Provider    string `json:"provider,omitempty"`
	DriverVer   string `json:"driver_version,omitempty"`
	DriverDate  string `json:"driver_date,omitempty"`
	Problem     uint32 `json:"problem,omitempty"`
	Basic       bool   `json:"basic"`       // Microsoft Basic Display Adapter / Render
	DisplayLink bool   `json:"displaylink"` // pilote DisplayLink
}

// Monitor est un écran actif (un chemin source → cible).
type Monitor struct {
	GDIName       string     `json:"gdi_name"` // \\.\DISPLAY1
	FriendlyName  string     `json:"friendly_name"`
	DevicePath    string     `json:"device_path,omitempty"`
	InstanceID    string     `json:"instance_id,omitempty"`
	Adapter       string     `json:"adapter,omitempty"`
	Connector     string     `json:"connector"` // hdmi, dp, dp-embedded, dvi, vga, internal, displaylink, miracast, other
	Primary       bool       `json:"primary"`
	PosX          int        `json:"pos_x"`
	PosY          int        `json:"pos_y"`
	Width         int        `json:"width"` // mode source (bureau)
	Height        int        `json:"height"`
	TargetW       int        `json:"target_w,omitempty"`
	TargetH       int        `json:"target_h,omitempty"`
	Refresh       float64    `json:"refresh_hz"`
	Interlaced    bool       `json:"interlaced,omitempty"`
	DPI           int        `json:"dpi"`
	Scale         int        `json:"scale_percent"`
	Rotation      int        `json:"rotation"`
	BitsPerColor  int        `json:"bits_per_color,omitempty"`
	ColorEncoding string     `json:"color_encoding,omitempty"` // rgb, ycbcr444, ycbcr422, ycbcr420, intensity
	HDRSupported  bool       `json:"hdr_supported"`
	HDREnabled    bool       `json:"hdr_enabled"`
	SDRWhiteNits  float64    `json:"sdr_white_nits,omitempty"`
	EDID          *edid.EDID `json:"edid,omitempty"`
	EDIDError     string     `json:"edid_error,omitempty"`
	HDCP          *HDCP      `json:"hdcp,omitempty"`
}

// HDCP est le résultat de l'interrogation Output Protection Manager.
type HDCP struct {
	Supported  *bool  `json:"supported,omitempty"`
	Connector  string `json:"connector,omitempty"`
	Error      string `json:"error,omitempty"`
	Determined bool   `json:"determined"`
}

// AppDPI est une application avec fenêtre et son mode de prise en charge du DPI.
type AppDPI struct {
	PID       uint32 `json:"pid"`
	Name      string `json:"name"`
	Awareness string `json:"awareness"` // unaware, system, per-monitor, per-monitor-v2, unaware-gdi-scaled
}

// TDR est un événement de réinitialisation du pilote graphique.
type TDR struct {
	Time   time.Time `json:"time"`
	Source string    `json:"source"` // display-4101, livekernel-141, livekernel-117, dump
	Detail string    `json:"detail,omitempty"`
}

// State est l'état complet.
type State struct {
	CollectedAt time.Time         `json:"collected_at"`
	Monitors    []Monitor         `json:"monitors"`
	Adapters    []Adapter         `json:"adapters"`
	Apps        []AppDPI          `json:"apps,omitempty"`
	TDRs        []TDR             `json:"tdrs,omitempty"`
	Events      []eventlog.Event  `json:"-"`
	Errors      map[string]string `json:"errors,omitempty"`
	Elevated    bool              `json:"elevated"`
	Room        Room              `json:"room"` // docks, salles de réunion
}
