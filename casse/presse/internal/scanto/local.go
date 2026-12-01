package scanto

// LocalSMB décrit la configuration SMB du poste (serveur de destination des scans).
type LocalSMB struct {
	ServerSMB1      *bool    `json:"server_smb1,omitempty"`       // LanmanServer\Parameters\SMB1
	ServerSigning   *bool    `json:"server_signing,omitempty"`    // RequireSecuritySignature
	ClientSMB1      *bool    `json:"client_smb1,omitempty"`       // pilote mrxsmb10 actif
	ServerRunning   bool     `json:"server_running"`              // service LanmanServer
	Shares          []string `json:"shares,omitempty"`            // partages (hors administratifs $)
	FirewallSMBOpen *bool    `json:"firewall_smb_open,omitempty"` // non déterminé (réservé)
}
