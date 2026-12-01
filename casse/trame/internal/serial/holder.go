package serial

// Holder est un processus qui détient un port série ouvert.
type Holder struct {
	PID    uint32 `json:"pid"`
	Name   string `json:"name"`
	Path   string `json:"path,omitempty"`
	Device string `json:"device"` // \Device\Serial0, \Device\VCP0…
	Port   string `json:"port"`
}
