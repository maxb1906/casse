//go:build windows

package spooler

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unsafe"

	"github.com/maxb1906/releve/inventory"
	"github.com/maxb1906/socle/v2/eventlog"
	"github.com/maxb1906/socle/v2/winapi"
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
	"golang.org/x/sys/windows/svc"
	"golang.org/x/sys/windows/svc/mgr"
)

var (
	winspool                = windows.NewLazySystemDLL("winspool.drv")
	procEnumPrinters        = winspool.NewProc("EnumPrintersW")
	procEnumPorts           = winspool.NewProc("EnumPortsW")
	procEnumPrinterDrivers  = winspool.NewProc("EnumPrinterDriversW")
	procEnumMonitors        = winspool.NewProc("EnumMonitorsW")
	procEnumPrintProcessors = winspool.NewProc("EnumPrintProcessorsW")
	procOpenPrinter         = winspool.NewProc("OpenPrinterW")
	procClosePrinter        = winspool.NewProc("ClosePrinter")
	procEnumJobs            = winspool.NewProc("EnumJobsW")
	procGetDefaultPrinter   = winspool.NewProc("GetDefaultPrinterW")
	procDeletePrinter       = winspool.NewProc("DeletePrinter")
	procSetJob              = winspool.NewProc("SetJobW")
)

const (
	printerEnumLocal       = 0x2
	printerEnumConnections = 0x4
	printerEnumName        = 0x8
	errInsufficientBuffer  = 122
)

type printerInfo2 struct {
	ServerName, PrinterName, ShareName, PortName, DriverName, Comment, Location *uint16
	DevMode                                                                     uintptr
	SepFile, PrintProcessor, Datatype, Parameters                               *uint16
	SecurityDescriptor                                                          uintptr
	Attributes, Priority, DefaultPriority, StartTime, UntilTime, Status, Jobs   uint32
	AveragePPM                                                                  uint32
}

type portInfo2 struct {
	PortName, MonitorName, Description *uint16
	PortType, Reserved                 uint32
}

type driverInfo6 struct {
	Version                                                                  uint32
	Name, Environment, DriverPath, DataFile, ConfigFile, HelpFile, Dependent *uint16
	MonitorName, DefaultDataType, PreviousNames                              *uint16
	DriverDate                                                               windows.Filetime
	DriverVersion                                                            uint64
	MfgName, OEMURL, HardwareID, Provider                                    *uint16
}

type monitorInfo2 struct{ Name, Environment, DLLName *uint16 }

type printProcessorInfo1 struct{ Name *uint16 }

type jobInfo2 struct {
	JobID                                                              uint32
	PrinterName, MachineName, UserName, Document, NotifyName, Datatype *uint16
	PrintProcessor, Parameters, DriverName                             *uint16
	DevMode                                                            uintptr
	StatusText                                                         *uint16
	SecurityDescriptor                                                 uintptr
	Status, Priority, Position, StartTime, UntilTime, TotalPages, Size uint32
	Submitted                                                          windows.Systemtime
	Time, PagesPrinted                                                 uint32
}

func u16(p *uint16) string {
	if p == nil {
		return ""
	}
	return windows.UTF16PtrToString(p)
}

func ptr16(s string) *uint16 {
	if s == "" {
		return nil
	}
	p, _ := windows.UTF16PtrFromString(s)
	return p
}

// enum appelle une fonction Enum* winspool (deux passes : taille puis données).
func enum(call func(buf *byte, size uint32, needed, returned *uint32) (uintptr, error)) ([]byte, uint32, error) {
	var needed, returned uint32
	r, err := call(nil, 0, &needed, &returned)
	if r != 0 {
		return nil, 0, nil
	}
	if !errors.Is(err, windows.Errno(errInsufficientBuffer)) || needed == 0 {
		return nil, 0, err
	}
	buf := make([]byte, needed)
	r, err = call(&buf[0], needed, &needed, &returned)
	if r == 0 {
		return nil, 0, err
	}
	return buf, returned, nil
}

func callProc(p *windows.LazyProc, args ...uintptr) func(*byte, uint32, *uint32, *uint32) (uintptr, error) {
	return func(buf *byte, size uint32, needed, returned *uint32) (uintptr, error) {
		a := append(append([]uintptr{}, args...), uintptr(unsafe.Pointer(buf)), uintptr(size), uintptr(unsafe.Pointer(needed)), uintptr(unsafe.Pointer(returned)))
		r, _, err := p.Call(a...)
		return r, err
	}
}

// Collect lit l'état du spouleur. server : "" pour le poste local ou « \\serveur ».
func Collect(server string) *Snapshot {
	s := &Snapshot{Target: server, CollectedAt: time.Now().UTC(), Elevated: winapi.IsElevated(), Policies: map[string]uint32{}, CollectErrors: map[string]string{}}
	note := func(k string, err error) {
		if err != nil {
			s.CollectErrors[k] = err.Error()
		}
	}
	si := winapi.System()
	s.Server = si.Server
	note("service", collectService(s, server))
	note("queues", collectQueues(s, server))
	note("ports", collectPorts(s, server))
	note("drivers", collectDrivers(s, server))
	note("monitors", collectMonitors(s, server))
	note("processors", collectProcessors(s, server))
	for _, q := range s.Queues {
		if !q.Network {
			note("jobs:"+q.Name, collectJobs(s, server, q.Name))
		}
	}
	if server == "" {
		collectSpoolDir(s)
		collectPolicies(s)
		collectEvents(s)
		s.IsolationHosts = countProcesses("printisolationhost.exe")
	}
	return s
}

func collectService(s *Snapshot, server string) error {
	m, err := windows.OpenSCManager(ptr16(server), nil, windows.SC_MANAGER_CONNECT)
	if err != nil {
		return err
	}
	defer windows.CloseServiceHandle(m)
	h, err := windows.OpenService(m, ptr16("Spooler"), windows.SERVICE_QUERY_STATUS|windows.SERVICE_QUERY_CONFIG)
	if err != nil {
		return err
	}
	sv := &mgr.Service{Name: "Spooler", Handle: h}
	defer sv.Close()
	st, err := sv.Query()
	if err == nil {
		s.Service.State = map[svc.State]string{svc.Stopped: "stopped", svc.StartPending: "start-pending", svc.StopPending: "stop-pending",
			svc.Running: "running", svc.ContinuePending: "continue-pending", svc.PausePending: "pause-pending", svc.Paused: "paused"}[st.State]
		s.Service.PID = st.ProcessId
	}
	if cfg, err := sv.Config(); err == nil {
		s.Service.StartType = map[uint32]string{mgr.StartAutomatic: "auto", mgr.StartManual: "manual", mgr.StartDisabled: "disabled", 0: "boot", 1: "system"}[cfg.StartType]
	}
	return err
}

func collectQueues(s *Snapshot, server string) error {
	flags, name := uintptr(printerEnumLocal|printerEnumConnections), (*uint16)(nil)
	if server != "" {
		flags, name = printerEnumName, ptr16(server)
	}
	buf, n, err := enum(callProc(procEnumPrinters, flags, uintptr(unsafe.Pointer(name)), 2))
	if err != nil {
		return err
	}
	def := defaultPrinter()
	size := unsafe.Sizeof(printerInfo2{})
	for i := uint32(0); i < n; i++ {
		p := (*printerInfo2)(unsafe.Pointer(&buf[uintptr(i)*size]))
		q := Queue{Name: u16(p.PrinterName), Server: u16(p.ServerName), Driver: u16(p.DriverName), Port: u16(p.PortName),
			ShareName: u16(p.ShareName), Location: u16(p.Location), Comment: u16(p.Comment), Status: p.Status, Jobs: int(p.Jobs),
			Attributes: p.Attributes, Processor: u16(p.PrintProcessor)}
		q.Shared = p.Attributes&AttrShared != 0
		q.Network = p.Attributes&AttrNetwork != 0
		q.Default = strings.EqualFold(q.Name, def)
		q.StatusText = Decode(q.Status, QueueStatusBits)
		s.Queues = append(s.Queues, q)
	}
	return nil
}

func defaultPrinter() string {
	var n uint32 = 512
	buf := make([]uint16, n)
	r, _, _ := procGetDefaultPrinter.Call(uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&n)))
	if r == 0 {
		return ""
	}
	return windows.UTF16ToString(buf)
}

func collectPorts(s *Snapshot, server string) error {
	buf, n, err := enum(callProc(procEnumPorts, uintptr(unsafe.Pointer(ptr16(server))), 2))
	if err != nil {
		return err
	}
	size := unsafe.Sizeof(portInfo2{})
	for i := uint32(0); i < n; i++ {
		p := (*portInfo2)(unsafe.Pointer(&buf[uintptr(i)*size]))
		pt := Port{Name: u16(p.PortName), Monitor: u16(p.MonitorName), Description: u16(p.Description)}
		pt.Kind = PortKind(pt.Name, pt.Monitor)
		if pt.Kind == "tcp" && server == "" {
			tcpPortDetails(&pt)
		}
		s.Ports = append(s.Ports, pt)
	}
	return nil
}

func tcpPortDetails(p *Port) {
	k, err := registry.OpenKey(registry.LOCAL_MACHINE, `SYSTEM\CurrentControlSet\Control\Print\Monitors\Standard TCP/IP Port\Ports\`+p.Name, registry.QUERY_VALUE)
	if err != nil {
		p.Host = HostFromPortName(p.Name)
		return
	}
	defer k.Close()
	if v, _, err := k.GetStringValue("HostName"); err == nil && v != "" {
		p.Host = v
	}
	if v, _, err := k.GetStringValue("IPAddress"); err == nil && v != "" && p.Host == "" {
		p.Host = v
	}
	if v, _, err := k.GetIntegerValue("PortNumber"); err == nil {
		p.PortNumber = int(v)
	}
	if v, _, err := k.GetIntegerValue("Protocol"); err == nil {
		p.Protocol = map[uint64]string{1: "raw", 2: "lpr"}[v]
	}
	if v, _, err := k.GetStringValue("Queue"); err == nil {
		p.LPRQueue = v
	}
	if v, _, err := k.GetIntegerValue("SNMP Enabled"); err == nil {
		p.SNMPEnabled = v != 0
	}
	if p.Protocol == "lpr" && p.PortNumber == 0 {
		p.PortNumber = 515
	}
}

func collectDrivers(s *Snapshot, server string) error {
	envs := []string{"all"}
	var all []Driver
	for _, e := range envs {
		buf, n, err := enum(callProc(procEnumPrinterDrivers, uintptr(unsafe.Pointer(ptr16(server))), uintptr(unsafe.Pointer(ptr16(e))), 6))
		if err != nil {
			return err
		}
		size := unsafe.Sizeof(driverInfo6{})
		for i := uint32(0); i < n; i++ {
			d := (*driverInfo6)(unsafe.Pointer(&buf[uintptr(i)*size]))
			dv := Driver{Name: u16(d.Name), Environment: u16(d.Environment), Version: d.Version, Provider: u16(d.Provider), Path: u16(d.DriverPath)}
			if d.DriverDate.HighDateTime != 0 || d.DriverDate.LowDateTime != 0 {
				dv.Date = time.Unix(0, d.DriverDate.Nanoseconds()).UTC()
			}
			v := d.DriverVersion
			dv.DriverVer = formatVersion(v)
			all = append(all, dv)
		}
	}
	enrichDrivers(all)
	s.Drivers = all
	return nil
}

// enrichDrivers complète les pilotes du spouleur avec la collecte de pilotes
// de Relevé (signature et signataire, Win32_PnPSignedDriver de classe
// PRINTER) : un seul inventaire de pilotes pour les suites.
func enrichDrivers(all []Driver) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	pnp, _ := inventory.Drivers(ctx, "PRINTER")
	byName := map[string]inventory.Driver{}
	for _, d := range pnp {
		byName[strings.ToLower(d.Name)] = d
	}
	for i := range all {
		if d, ok := byName[strings.ToLower(all[i].Name)]; ok {
			all[i].Signed, all[i].Signer = d.Signed, d.Signer
			if all[i].InfPath == "" {
				all[i].InfPath = d.INF
			}
		}
	}
}

func formatVersion(v uint64) string {
	if v == 0 {
		return ""
	}
	return strings.Join([]string{itoa(v >> 48), itoa(v >> 32 & 0xffff), itoa(v >> 16 & 0xffff), itoa(v & 0xffff)}, ".")
}

func itoa(v uint64) string {
	if v == 0 {
		return "0"
	}
	var b []byte
	for v > 0 {
		b = append([]byte{byte('0' + v%10)}, b...)
		v /= 10
	}
	return string(b)
}

func collectMonitors(s *Snapshot, server string) error {
	buf, n, err := enum(callProc(procEnumMonitors, uintptr(unsafe.Pointer(ptr16(server))), 2))
	if err != nil {
		return err
	}
	size := unsafe.Sizeof(monitorInfo2{})
	for i := uint32(0); i < n; i++ {
		m := (*monitorInfo2)(unsafe.Pointer(&buf[uintptr(i)*size]))
		c := Component{Name: u16(m.Name), DLL: u16(m.DLLName)}
		c.Builtin = BuiltinMonitors[strings.ToLower(c.Name)] || isSystemDLL(c.DLL, builtinMonitorDLLs)
		s.Monitors = append(s.Monitors, c)
	}
	return nil
}

var builtinMonitorDLLs = map[string]bool{"localspl.dll": true, "tcpmon.dll": true, "usbmon.dll": true, "wsdmon.dll": true, "appmon.dll": true,
	"fxsmon.dll": true, "pjlmon.dll": true, "inetpp.dll": true, "lprmon.dll": true, "apmon.dll": true}

func isSystemDLL(dll string, known map[string]bool) bool {
	return known[strings.ToLower(filepath.Base(dll))]
}

func collectProcessors(s *Snapshot, server string) error {
	buf, n, err := enum(callProc(procEnumPrintProcessors, uintptr(unsafe.Pointer(ptr16(server))), 0, 1))
	if err != nil {
		return err
	}
	size := unsafe.Sizeof(printProcessorInfo1{})
	for i := uint32(0); i < n; i++ {
		p := (*printProcessorInfo1)(unsafe.Pointer(&buf[uintptr(i)*size]))
		c := Component{Name: u16(p.Name)}
		c.Builtin = BuiltinProcessors[strings.ToLower(c.Name)]
		if server == "" {
			if k, err := registry.OpenKey(registry.LOCAL_MACHINE, `SYSTEM\CurrentControlSet\Control\Print\Environments\Windows x64\Print Processors\`+c.Name, registry.QUERY_VALUE); err == nil {
				c.DLL, _, _ = k.GetStringValue("Driver")
				k.Close()
			}
		}
		s.Processors = append(s.Processors, c)
	}
	return nil
}

func openPrinter(name string) (windows.Handle, error) {
	var h windows.Handle
	r, _, err := procOpenPrinter.Call(uintptr(unsafe.Pointer(ptr16(name))), uintptr(unsafe.Pointer(&h)), 0)
	if r == 0 {
		return 0, err
	}
	return h, nil
}

func collectJobs(s *Snapshot, server, printer string) error {
	full := printer
	if server != "" {
		full = server + `\` + printer
	}
	h, err := openPrinter(full)
	if err != nil {
		return err
	}
	defer procClosePrinter.Call(uintptr(h))
	buf, n, err := enum(callProc(procEnumJobs, uintptr(h), 0, 255, 2))
	if err != nil {
		return err
	}
	size := unsafe.Sizeof(jobInfo2{})
	for i := uint32(0); i < n; i++ {
		j := (*jobInfo2)(unsafe.Pointer(&buf[uintptr(i)*size]))
		st := j.Submitted
		s.Jobs = append(s.Jobs, Job{Printer: printer, ID: j.JobID, Document: u16(j.Document), User: u16(j.UserName), Status: j.Status,
			StatusTxt: Decode(j.Status, JobStatusBits), Pages: j.TotalPages, Size: j.Size,
			Submitted: time.Date(int(st.Year), time.Month(st.Month), int(st.Day), int(st.Hour), int(st.Minute), int(st.Second), 0, time.UTC)})
	}
	return nil
}

// SpoolDirectory renvoie le dossier spool\PRINTERS effectif.
func SpoolDirectory() string {
	if k, err := registry.OpenKey(registry.LOCAL_MACHINE, `SYSTEM\CurrentControlSet\Control\Print\Printers`, registry.QUERY_VALUE); err == nil {
		defer k.Close()
		if v, _, err := k.GetStringValue("DefaultSpoolDirectory"); err == nil && v != "" {
			return v
		}
	}
	return filepath.Join(os.Getenv("SystemRoot"), "System32", "spool", "PRINTERS")
}

func collectSpoolDir(s *Snapshot) {
	s.SpoolDir = SpoolDirectory()
	files, err := listSpool(s.SpoolDir)
	if err != nil {
		s.SpoolDirError = err.Error()
		return
	}
	s.SpoolFiles = files
}

func listSpool(dir string) ([]SpoolFile, error) {
	ents, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var out []SpoolFile
	for _, e := range ents {
		if e.IsDir() {
			continue
		}
		if fi, err := e.Info(); err == nil {
			out = append(out, SpoolFile{Name: e.Name(), Size: fi.Size(), ModTime: fi.ModTime().UTC()})
		}
	}
	return out, nil
}

func collectPolicies(s *Snapshot) {
	read := func(path, value, key string) {
		k, err := registry.OpenKey(registry.LOCAL_MACHINE, path, registry.QUERY_VALUE)
		if err != nil {
			return
		}
		defer k.Close()
		if v, _, err := k.GetIntegerValue(value); err == nil {
			s.Policies[key] = uint32(v)
		}
	}
	pp := `SOFTWARE\Policies\Microsoft\Windows NT\Printers\PointAndPrint`
	for _, v := range []string{"RestrictDriverInstallationToAdministrators", "NoWarningNoElevationOnInstall", "UpdatePromptSettings", "TrustedServers", "Restricted"} {
		read(pp, v, "PointAndPrint\\"+v)
	}
	pr := `SOFTWARE\Policies\Microsoft\Windows NT\Printers`
	for _, v := range []string{PolRemoteRPC, PolIsolationExec, PolIsolationOverride} {
		read(pr, v, v)
	}
	read(`SYSTEM\CurrentControlSet\Control\Print`, "RpcAuthnLevelPrivacyEnabled", PolRPCPrivacy)
}

func collectEvents(s *Snapshot) {
	r := eventlog.New()
	op := "Microsoft-Windows-PrintService/Operational"
	if en, err := r.ChannelEnabled(op); err == nil {
		s.OperationalLog = &en
	}
	since := 7 * 24 * time.Hour
	if evs, err := r.Read(eventlog.Query{Channel: "Microsoft-Windows-PrintService/Admin", XPath: "*[System[(Level=1 or Level=2 or Level=3) and TimeCreated[timediff(@SystemTime) <= " + itoa(uint64(since.Milliseconds())) + "]]]", Max: 200}); err == nil {
		s.Events = evs
	}
	evs, err := r.Read(eventlog.Query{Channel: "System", XPath: eventlog.BuildXPath("Service Control Manager", []int{7031, 7034}, 30*24*time.Hour), Max: 200})
	if err == nil {
		for _, e := range evs {
			if IsSpoolerCrash(e) {
				s.ServiceCrashes = append(s.ServiceCrashes, e)
			}
		}
	}
}

func countProcesses(name string) int {
	snap, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return 0
	}
	defer windows.CloseHandle(snap)
	var pe windows.ProcessEntry32
	pe.Size = uint32(unsafe.Sizeof(pe))
	n := 0
	for err = windows.Process32First(snap, &pe); err == nil; err = windows.Process32Next(snap, &pe) {
		if strings.EqualFold(windows.UTF16ToString(pe.ExeFile[:]), name) {
			n++
		}
	}
	return n
}
