package serial

import (
	"regexp"
	"strings"
)

// Profile est un réglage prédéfini d'équipement.
type Profile struct {
	ID       string `json:"id"`
	Key      string `json:"key"` // clé i18n trame.profile.<id>
	Config   Config `json:"config"`
	Probe    string `json:"probe,omitempty"` // commande d'interrogation (lecture seule)
	ReadOnly bool   `json:"read_only"`       // aucune émission autorisée (terminaux de paiement)
	Parser   string `json:"parser,omitempty"`
}

// Profiles : réglages courants du terrain.
var Profiles = []Profile{
	{ID: "sics", Key: "trame.profile.sics", Config: Config{Baud: 9600, DataBits: 8, Parity: "N", StopBits: 1, Flow: "none"}, Probe: "SI\r\n", Parser: "sics"},
	{ID: "scale-continuous", Key: "trame.profile.scale", Config: Config{Baud: 9600, DataBits: 7, Parity: "E", StopBits: 1, Flow: "none"}, Parser: "weight"},
	{ID: "scanner", Key: "trame.profile.scanner", Config: Config{Baud: 9600, DataBits: 8, Parity: "N", StopBits: 1, Flow: "none"}},
	{ID: "payment", Key: "trame.profile.payment", Config: Config{Baud: 9600, DataBits: 8, Parity: "N", StopBits: 1, Flow: "none"}, ReadOnly: true},
	{ID: "modbus", Key: "trame.profile.modbus", Config: Config{Baud: 9600, DataBits: 8, Parity: "E", StopBits: 1, Flow: "none"}, ReadOnly: true},
	{ID: "printer-label", Key: "trame.profile.label", Config: Config{Baud: 9600, DataBits: 8, Parity: "N", StopBits: 1, Flow: "rtscts"}, Probe: "~HS\r\n"},
}

// FindProfile renvoie un profil par identifiant.
func FindProfile(id string) (Profile, bool) {
	for _, p := range Profiles {
		if p.ID == id {
			return p, true
		}
	}
	return Profile{}, false
}

// Weight est une pesée décodée.
type Weight struct {
	Stable bool   `json:"stable"`
	Value  string `json:"value"`
	Unit   string `json:"unit"`
	Status string `json:"status"` // S, D, +, -, I, L…
	Raw    string `json:"raw"`
}

var sicsRe = regexp.MustCompile(`^(S|SI)\s+([SD+\-IL])\s*([+-]?\s*[0-9]*\.?[0-9]+)\s*([a-zA-Z%]*)`)

// ParseSICS décode une réponse MT-SICS (« S S     12.345 g »). Codes :
// S stable, D dynamique, + surcharge, - sous-charge, I commande non
// exécutable, L erreur logique.
func ParseSICS(line string) (Weight, bool) {
	line = strings.TrimSpace(line)
	m := sicsRe.FindStringSubmatch(line)
	if m == nil {
		f := strings.Fields(line)
		if len(f) == 2 && (f[0] == "S" || f[0] == "SI") && strings.Contains("+-IL", f[1]) {
			return Weight{Status: f[1], Raw: line}, true // surcharge, sous-charge, non exécutable
		}
		if line == "ES" || line == "EL" || line == "ET" {
			return Weight{Status: line, Raw: line}, true // erreurs de syntaxe/logique/transmission
		}
		return Weight{}, false
	}
	return Weight{Stable: m[2] == "S", Status: m[2], Value: strings.ReplaceAll(m[3], " ", ""), Unit: m[4], Raw: line}, true
}

var weightRe = regexp.MustCompile(`([+-]?\s*\d+[.,]?\d*)\s*(kg|g|lb|oz|t)\b`)

// ParseWeight extrait une pesée d'une trame continue générique.
func ParseWeight(line string) (Weight, bool) {
	m := weightRe.FindStringSubmatch(line)
	if m == nil {
		return Weight{}, false
	}
	stable := !strings.Contains(strings.ToUpper(line), "US") && !strings.Contains(line, "?")
	return Weight{Stable: stable, Value: strings.ReplaceAll(strings.ReplaceAll(m[1], " ", ""), ",", "."), Unit: m[2], Raw: strings.TrimSpace(line)}, true
}
