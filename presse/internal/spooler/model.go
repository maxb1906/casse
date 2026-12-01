// Package spooler diagnostique le spouleur d'impression Windows local ou
// d'un serveur d'impression : l'instantané (Snapshot) est collecté par
// l'API Windows (collect_windows.go) puis analysé en pur Go (analyze.go),
// ce qui permet de tester l'analyse sous Linux.
package spooler

import (
	"time"

	"github.com/maxb1906/socle/v2/eventlog"
)

// Service décrit le service Spooler.
type Service struct {
	State     string `json:"state"`      // running, stopped, start-pending…
	StartType string `json:"start_type"` // auto, manual, disabled
	PID       uint32 `json:"pid"`
}

// Queue est une file d'impression (PRINTER_INFO_2).
type Queue struct {
	Name       string   `json:"name"`
	Server     string   `json:"server,omitempty"`
	Driver     string   `json:"driver"`
	Port       string   `json:"port"`
	ShareName  string   `json:"share_name,omitempty"`
	Shared     bool     `json:"shared"`
	Default    bool     `json:"default"`
	Network    bool     `json:"network"` // connexion à une file distante (\\serveur\file)
	Location   string   `json:"location,omitempty"`
	Comment    string   `json:"comment,omitempty"`
	Status     uint32   `json:"status"`
	StatusText []string `json:"status_text,omitempty"`
	Jobs       int      `json:"jobs"`
	Attributes uint32   `json:"attributes"`
	Processor  string   `json:"print_processor,omitempty"`
}

// Port est un port d'impression.
type Port struct {
	Name        string `json:"name"`
	Monitor     string `json:"monitor"`
	Description string `json:"description,omitempty"`
	Kind        string `json:"kind"` // tcp, wsd, ipp, usb, local, file, other
	Host        string `json:"host,omitempty"`
	PortNumber  int    `json:"port_number,omitempty"`
	Protocol    string `json:"protocol,omitempty"` // raw, lpr
	LPRQueue    string `json:"lpr_queue,omitempty"`
	SNMPEnabled bool   `json:"snmp_enabled,omitempty"`
	Reachable   *bool  `json:"reachable,omitempty"` // renseigné par une sonde réseau
}

// Driver est un pilote installé.
type Driver struct {
	Name        string    `json:"name"`
	Environment string    `json:"environment"`
	Version     uint32    `json:"version"` // 3 = pilote v3, 4 = pilote v4
	Provider    string    `json:"provider,omitempty"`
	DriverVer   string    `json:"driver_version,omitempty"`
	Date        time.Time `json:"date"`
	InfPath     string    `json:"inf_path,omitempty"`
	Path        string    `json:"path,omitempty"`
	Isolation   string    `json:"isolation,omitempty"` // shared, isolated, none (si connu)
	// Signature (collecte de pilotes de Relevé : Win32_PnPSignedDriver) :
	// "true", "false" ou "" si inconnue ; Signer : signataire.
	Signed string `json:"signed,omitempty"`
	Signer string `json:"signer,omitempty"`
}

// Component est un moniteur de ports ou un processeur d'impression.
type Component struct {
	Name    string `json:"name"`
	DLL     string `json:"dll,omitempty"`
	Builtin bool   `json:"builtin"`
}

// Job est un travail en file.
type Job struct {
	Printer   string    `json:"printer"`
	ID        uint32    `json:"id"`
	Document  string    `json:"document"`
	User      string    `json:"user"`
	Status    uint32    `json:"status"`
	StatusTxt []string  `json:"status_text,omitempty"`
	Submitted time.Time `json:"submitted"`
	Pages     uint32    `json:"pages"`
	Size      uint32    `json:"size"`
}

// SpoolFile est un fichier du dossier spool\PRINTERS.
type SpoolFile struct {
	Name    string    `json:"name"`
	Size    int64     `json:"size"`
	ModTime time.Time `json:"mod_time"`
}

// Snapshot est l'état complet du spouleur.
type Snapshot struct {
	Target         string            `json:"target"` // "" = poste local, sinon \\serveur
	Server         bool              `json:"server_os"`
	CollectedAt    time.Time         `json:"collected_at"`
	Elevated       bool              `json:"elevated"`
	Service        Service           `json:"service"`
	Queues         []Queue           `json:"queues"`
	Ports          []Port            `json:"ports"`
	Drivers        []Driver          `json:"drivers"`
	Monitors       []Component       `json:"monitors"`
	Processors     []Component       `json:"processors"`
	Jobs           []Job             `json:"jobs"`
	SpoolDir       string            `json:"spool_dir"`
	SpoolFiles     []SpoolFile       `json:"spool_files"`
	SpoolDirError  string            `json:"spool_dir_error,omitempty"`
	Policies       map[string]uint32 `json:"policies"` // valeurs de stratégie Point and Print / spouleur présentes
	OperationalLog *bool             `json:"operational_log_enabled,omitempty"`
	Events         []eventlog.Event  `json:"events,omitempty"`  // PrintService Admin/Operational récents
	ServiceCrashes []eventlog.Event  `json:"crashes,omitempty"` // SCM 7031/7034 Spooler
	IsolationHosts int               `json:"isolation_hosts"`   // processus PrintIsolationHost.exe
	CollectErrors  map[string]string `json:"collect_errors,omitempty"`
}

// Composants fournis par Windows (moniteurs et processeurs).
var (
	BuiltinMonitors = map[string]bool{"local port": true, "standard tcp/ip port": true, "usb monitor": true, "wsd port": true,
		"appmon": true, "microsoft shared fax monitor": true, "ipp port": true, "lpr port": true, "bj language monitor": false,
		"pjl language monitor": true, "wsd port monitor": true, "ip port": true, "application monitor": true}
	BuiltinProcessors = map[string]bool{"winprint": true}
)

// Statuts de file (PRINTER_STATUS_*).
var QueueStatusBits = []struct {
	Bit  uint32
	Name string
}{
	{0x1, "paused"}, {0x2, "error"}, {0x4, "pending-deletion"}, {0x8, "paper-jam"}, {0x10, "paper-out"}, {0x20, "manual-feed"},
	{0x40, "paper-problem"}, {0x80, "offline"}, {0x100, "io-active"}, {0x200, "busy"}, {0x400, "printing"}, {0x800, "output-bin-full"},
	{0x1000, "not-available"}, {0x2000, "waiting"}, {0x4000, "processing"}, {0x8000, "initializing"}, {0x10000, "warming-up"},
	{0x20000, "toner-low"}, {0x40000, "no-toner"}, {0x80000, "page-punt"}, {0x100000, "user-intervention"}, {0x200000, "out-of-memory"},
	{0x400000, "door-open"}, {0x800000, "server-unknown"}, {0x1000000, "power-save"},
}

// Statuts de travail (JOB_STATUS_*).
var JobStatusBits = []struct {
	Bit  uint32
	Name string
}{
	{0x1, "paused"}, {0x2, "error"}, {0x4, "deleting"}, {0x8, "spooling"}, {0x10, "printing"}, {0x20, "offline"},
	{0x40, "paper-out"}, {0x80, "printed"}, {0x100, "deleted"}, {0x200, "blocked-devq"}, {0x400, "user-intervention"},
	{0x800, "restart"}, {0x1000, "complete"}, {0x2000, "retained"}, {0x4000, "rendering-locally"},
}

// Decode traduit un champ de bits en noms.
func Decode(v uint32, bits []struct {
	Bit  uint32
	Name string
}) []string {
	var out []string
	for _, b := range bits {
		if v&b.Bit != 0 {
			out = append(out, b.Name)
		}
	}
	return out
}

// Attributs de file utiles.
const (
	AttrShared  = 0x8
	AttrNetwork = 0x10
	AttrDefault = 0x4
)
