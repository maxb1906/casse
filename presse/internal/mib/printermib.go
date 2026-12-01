// Package mib décode l'état d'une imprimante à partir des MIB standard
// (RFC 1213 system, RFC 2790 Host-Resources, RFC 3805 Printer-MIB) et de
// quelques MIB privées constructeurs. Les valeurs spéciales SNMP (-1 autre,
// -2 inconnu, -3 « il en reste ») sont conservées et jamais converties en
// faux pourcentage.
package mib

import (
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/maxb1906/casse/pkg/discovery"
)

// Source est l'accès SNMP minimal (implémenté par discovery.SNMPClient).
type Source interface {
	Get(oids ...string) (map[string]discovery.Var, error)
	Walk(root string) ([]discovery.Var, error)
}

// OID racines.
const (
	oidSysDescr        = "1.3.6.1.2.1.1.1.0"
	oidSysObjectID     = "1.3.6.1.2.1.1.2.0"
	oidSysUpTime       = "1.3.6.1.2.1.1.3.0"
	oidSysName         = "1.3.6.1.2.1.1.5.0"
	oidSysLocation     = "1.3.6.1.2.1.1.6.0"
	oidSysContact      = "1.3.6.1.2.1.1.4.0"
	oidIfPhysAddress   = "1.3.6.1.2.1.2.2.1.6"
	oidHrDeviceDescr   = "1.3.6.1.2.1.25.3.2.1.3"
	oidHrDeviceStatus  = "1.3.6.1.2.1.25.3.2.1.5"
	oidHrPrinterStatus = "1.3.6.1.2.1.25.3.5.1.1"
	oidHrPrinterErrors = "1.3.6.1.2.1.25.3.5.1.2"
	oidPrtCover        = "1.3.6.1.2.1.43.6.1.1"
	oidPrtGeneralName  = "1.3.6.1.2.1.43.5.1.1.16"
	oidPrtGeneralSN    = "1.3.6.1.2.1.43.5.1.1.17"
	oidPrtInput        = "1.3.6.1.2.1.43.8.2.1"
	oidPrtLifeCount    = "1.3.6.1.2.1.43.10.2.1.4"
	oidPrtSupplies     = "1.3.6.1.2.1.43.11.1.1"
	oidPrtColorant     = "1.3.6.1.2.1.43.12.1.1.4"
	oidPrtConsoleText  = "1.3.6.1.2.1.43.16.5.1.2"
	oidPrtAlert        = "1.3.6.1.2.1.43.18.1.1"
)

// Valeurs spéciales RFC 3805.
const (
	ValOther         = -1
	ValUnknown       = -2
	ValSomeRemaining = -3
)

// Level décrit un niveau en respectant les valeurs spéciales.
type Level struct {
	Raw     int  `json:"raw"`
	Max     int  `json:"max"`
	Percent *int `json:"percent,omitempty"` // nil si non calculable honnêtement
	// State : "ok", "low", "empty", "unknown", "some", "other".
	State string `json:"state"`
}

// NewLevel interprète un couple niveau/capacité. lowPct : seuil « bas ».
func NewLevel(level, max, lowPct int) Level {
	l := Level{Raw: level, Max: max}
	switch {
	case level == ValSomeRemaining:
		l.State = "some"
	case level == ValUnknown:
		l.State = "unknown"
	case level == ValOther || level < -3:
		l.State = "other"
	case max <= 0:
		// capacité inconnue : seul 0 est interprétable.
		if level == 0 {
			l.State = "empty"
			p := 0
			l.Percent = &p
		} else {
			l.State = "unknown"
		}
	default:
		p := level * 100 / max
		if p > 100 {
			p = 100
		}
		l.Percent = &p
		switch {
		case level == 0:
			l.State = "empty"
		case p < lowPct:
			l.State = "low"
		default:
			l.State = "ok"
		}
	}
	return l
}

// Text renvoie une représentation honnête (« 42 % », « il en reste », « inconnu »…).
func (l Level) Text(unknown, some, other string) string {
	switch {
	case l.Percent != nil:
		return strconv.Itoa(*l.Percent) + " %"
	case l.State == "some":
		return some
	case l.State == "other":
		return other
	}
	return unknown
}

// Supply est un consommable (prtMarkerSuppliesEntry).
type Supply struct {
	Index       int    `json:"index"`
	Description string `json:"description"`
	Class       string `json:"class"` // consumed, receptacle, other
	Type        string `json:"type"`
	Colorant    string `json:"colorant,omitempty"`
	Unit        string `json:"unit"`
	Level       Level  `json:"level"`
	NonGenuine  bool   `json:"non_genuine,omitempty"` // indice de consommable non d'origine
}

// Tray est un bac d'entrée (prtInputEntry).
type Tray struct {
	Index  int    `json:"index"`
	Name   string `json:"name"`
	Type   string `json:"type"`
	Level  Level  `json:"level"`
	Status int    `json:"status"`
}

// Cover est un capot/porte (prtCoverEntry).
type Cover struct {
	Description string `json:"description"`
	Status      string `json:"status"` // open, closed, interlockOpen, interlockClosed, other, unknown
}

// Open indique un capot ouvert.
func (c Cover) Open() bool { return c.Status == "open" || c.Status == "interlockOpen" }

// Alert est une entrée de prtAlertTable.
type Alert struct {
	Index       int    `json:"index"`
	Severity    string `json:"severity"` // critical, warning, warningBinaryChangeEvent, other
	Group       string `json:"group"`
	Code        int    `json:"code"`
	CodeName    string `json:"code_name"`
	Description string `json:"description"`
	TimeTicks   int64  `json:"time_ticks"`
	AgeSeconds  int64  `json:"age_seconds"` // ancienneté par rapport à sysUpTime (-1 si inconnue)
	ServiceCode string `json:"service_code,omitempty"`
}

// Counter est un compteur (standard ou privé constructeur).
type Counter struct {
	Name   string `json:"name"`
	Value  int64  `json:"value"`
	OID    string `json:"oid"`
	Vendor bool   `json:"vendor"` // MIB privée (à valider sur matériel réel)
}

// Printer est l'état complet lu par SNMP.
type Printer struct {
	SysDescr      string    `json:"sys_descr"`
	ObjectID      string    `json:"object_id"`
	Enterprise    int       `json:"enterprise"`
	Vendor        string    `json:"vendor"`
	Model         string    `json:"model"`
	Name          string    `json:"name"`
	Location      string    `json:"location,omitempty"`
	Contact       string    `json:"contact,omitempty"`
	Serial        string    `json:"serial,omitempty"`
	MAC           string    `json:"mac,omitempty"`
	UpTimeSeconds int64     `json:"uptime_seconds"`
	DeviceStatus  string    `json:"device_status"`  // running, warning, testing, down, unknown
	PrinterStatus string    `json:"printer_status"` // idle, printing, warmup, other, unknown
	Errors        []string  `json:"errors"`         // hrPrinterDetectedErrorState décodé
	ErrorsRaw     string    `json:"errors_raw"`
	Display       []string  `json:"display,omitempty"`
	LifeCount     int64     `json:"life_count"` // -1 si absent
	Supplies      []Supply  `json:"supplies"`
	Trays         []Tray    `json:"trays"`
	Covers        []Cover   `json:"covers"`
	Alerts        []Alert   `json:"alerts"`
	Counters      []Counter `json:"counters,omitempty"`
	HasPrinterMIB bool      `json:"has_printer_mib"`
}

// lastIndex renvoie le dernier sous-identifiant d'un OID.
func lastIndex(oid string) int {
	i := strings.LastIndexByte(oid, '.')
	n, _ := strconv.Atoi(oid[i+1:])
	return n
}

// column extrait le numéro de colonne d'une table : root.col.idx1.idx2
func column(root, oid string) (col int, idx string, ok bool) {
	rest, found := strings.CutPrefix(oid, root+".")
	if !found {
		return 0, "", false
	}
	c, i, _ := strings.Cut(rest, ".")
	n, err := strconv.Atoi(c)
	return n, i, err == nil
}

type table map[string]map[int]discovery.Var // index → colonne → valeur

func walkTable(s Source, root string) (table, []string, error) {
	vars, err := s.Walk(root)
	if err != nil {
		return nil, nil, err
	}
	t := table{}
	var order []string
	for _, v := range vars {
		col, idx, ok := column(root, v.OID)
		if !ok {
			continue
		}
		if t[idx] == nil {
			t[idx] = map[int]discovery.Var{}
			order = append(order, idx)
		}
		t[idx][col] = v
	}
	sort.Slice(order, func(i, j int) bool { return idxLess(order[i], order[j]) })
	return t, order, nil
}

func idxLess(a, b string) bool {
	pa, pb := strings.Split(a, "."), strings.Split(b, ".")
	for i := 0; i < len(pa) && i < len(pb); i++ {
		x, _ := strconv.Atoi(pa[i])
		y, _ := strconv.Atoi(pb[i])
		if x != y {
			return x < y
		}
	}
	return len(pa) < len(pb)
}

func (t table) str(idx string, col int) string { return strings.TrimSpace(t[idx][col].Str) }
func (t table) num(idx string, col int) int    { return int(t[idx][col].Int) }

// Collect lit l'état de l'imprimante. Une imprimante sans Printer-MIB
// renvoie quand même le groupe system (HasPrinterMIB=false).
func Collect(s Source) (*Printer, error) {
	g, err := s.Get(oidSysDescr, oidSysObjectID, oidSysUpTime, oidSysName, oidSysLocation, oidSysContact,
		oidHrDeviceDescr+".1", oidHrDeviceStatus+".1", oidHrPrinterStatus+".1", oidHrPrinterErrors+".1",
		oidPrtGeneralName+".1", oidPrtGeneralSN+".1", oidPrtLifeCount+".1.1", oidIfPhysAddress+".1")
	if err != nil {
		return nil, err
	}
	if g[oidSysDescr].Missing && g[oidSysObjectID].Missing {
		return nil, discovery.ErrNoSNMP
	}
	p := &Printer{SysDescr: g[oidSysDescr].Str, ObjectID: g[oidSysObjectID].Str, Name: g[oidSysName].Str,
		Location: g[oidSysLocation].Str, Contact: g[oidSysContact].Str, UpTimeSeconds: g[oidSysUpTime].Int / 100,
		Serial: strings.TrimSpace(g[oidPrtGeneralSN+".1"].Str), LifeCount: -1}
	p.Enterprise = enterprise(p.ObjectID)
	p.Vendor = VendorName(p.Enterprise, p.SysDescr)
	p.Model = firstNonEmpty(g[oidPrtGeneralName+".1"].Str, g[oidHrDeviceDescr+".1"].Str, p.SysDescr)
	if v := g[oidIfPhysAddress+".1"]; len(v.Bytes) == 6 {
		p.MAC = fmt.Sprintf("%02x:%02x:%02x:%02x:%02x:%02x", v.Bytes[0], v.Bytes[1], v.Bytes[2], v.Bytes[3], v.Bytes[4], v.Bytes[5])
	}
	if v := g[oidPrtLifeCount+".1.1"]; !v.Missing && v.Type != "" {
		p.LifeCount = v.Int
	}
	p.DeviceStatus = map[int64]string{1: "unknown", 2: "running", 3: "warning", 4: "testing", 5: "down"}[g[oidHrDeviceStatus+".1"].Int]
	if p.DeviceStatus == "" {
		p.DeviceStatus = "unknown"
	}
	p.PrinterStatus = map[int64]string{1: "other", 2: "unknown", 3: "idle", 4: "printing", 5: "warmup"}[g[oidHrPrinterStatus+".1"].Int]
	if p.PrinterStatus == "" {
		p.PrinterStatus = "unknown"
	}
	ev := g[oidHrPrinterErrors+".1"]
	p.ErrorsRaw = ev.Hex()
	p.Errors = DecodeErrorState(ev.Bytes)

	if err := collectPrinterMIB(s, p); err != nil {
		return p, err
	}
	collectVendor(s, p)
	return p, nil
}

func collectPrinterMIB(s Source, p *Printer) error {
	// Colorants : index → nom.
	colorants := map[string]string{}
	if vars, err := s.Walk(oidPrtColorant); err == nil {
		for _, v := range vars {
			colorants[strings.TrimPrefix(v.OID, oidPrtColorant+".")] = strings.TrimSpace(v.Str)
		}
	}
	sup, order, err := walkTable(s, oidPrtSupplies)
	if err != nil {
		return err
	}
	p.HasPrinterMIB = len(order) > 0
	for _, idx := range order {
		col := sup.num(idx, 3)
		dev, _, _ := strings.Cut(idx, ".")
		su := Supply{Index: lastIndex("." + idx), Description: sup.str(idx, 6),
			Class: map[int]string{1: "other", 3: "consumed", 4: "receptacle"}[sup.num(idx, 4)],
			Type:  SupplyType(sup.num(idx, 5)), Unit: SupplyUnit(sup.num(idx, 7)),
			Colorant: colorants[dev+"."+strconv.Itoa(col)]}
		if su.Class == "" {
			su.Class = "other"
		}
		su.Level = NewLevel(sup.num(idx, 9), sup.num(idx, 8), 15)
		if su.Class == "receptacle" && su.Level.State == "low" {
			su.Level.State = "almost-full" // pour un réceptacle, le niveau est la place restante
		}
		if su.Class == "receptacle" && su.Level.State == "empty" {
			su.Level.State = "full"
		}
		su.NonGenuine = looksNonGenuine(su.Description)
		p.Supplies = append(p.Supplies, su)
	}
	in, order, err := walkTable(s, oidPrtInput)
	if err == nil {
		for _, idx := range order {
			p.Trays = append(p.Trays, Tray{Index: lastIndex("." + idx), Name: firstNonEmpty(in.str(idx, 13), in.str(idx, 18), "#"+idx),
				Type: map[int]string{1: "other", 2: "unknown", 3: "sheetFeedAutoRemovableTray", 4: "sheetFeedAutoNonRemovableTray",
					5: "sheetFeedManual", 6: "continuousRoll", 7: "continuousFanFold"}[in.num(idx, 2)],
				Level: NewLevel(in.num(idx, 10), in.num(idx, 9), 10), Status: in.num(idx, 11)})
		}
	}
	cv, order, err := walkTable(s, oidPrtCover)
	if err == nil {
		for _, idx := range order {
			st := map[int]string{1: "other", 2: "unknown", 3: "open", 4: "closed", 5: "interlockOpen", 6: "interlockClosed"}[cv.num(idx, 3)]
			if st == "" {
				st = "unknown"
			}
			p.Covers = append(p.Covers, Cover{Description: cv.str(idx, 2), Status: st})
		}
	}
	if vars, err := s.Walk(oidPrtConsoleText); err == nil {
		for _, v := range vars {
			if t := strings.TrimSpace(v.Str); t != "" {
				p.Display = append(p.Display, t)
			}
		}
	}
	al, order, err := walkTable(s, oidPrtAlert)
	if err == nil {
		for _, idx := range order {
			a := Alert{Index: lastIndex("." + idx),
				Severity: map[int]string{1: "other", 3: "critical", 4: "warning", 5: "warningBinaryChangeEvent"}[al.num(idx, 2)],
				Group:    AlertGroup(al.num(idx, 4)), Code: al.num(idx, 7), Description: al.str(idx, 8),
				TimeTicks: al[idx][9].Int, AgeSeconds: -1}
			a.CodeName = AlertCodeName(a.Code)
			if a.Severity == "" {
				a.Severity = "other"
			}
			if p.UpTimeSeconds > 0 && a.TimeTicks > 0 && a.TimeTicks/100 <= p.UpTimeSeconds {
				a.AgeSeconds = p.UpTimeSeconds - a.TimeTicks/100
			}
			a.ServiceCode = ServiceCode(a.Description)
			p.Alerts = append(p.Alerts, a)
		}
	}
	return nil
}

func firstNonEmpty(v ...string) string {
	for _, s := range v {
		if strings.TrimSpace(s) != "" {
			return strings.TrimSpace(s)
		}
	}
	return ""
}

func enterprise(oid string) int {
	rest, ok := strings.CutPrefix(oid, "1.3.6.1.4.1.")
	if !ok {
		return 0
	}
	e, _, _ := strings.Cut(rest, ".")
	n, _ := strconv.Atoi(e)
	return n
}

// ErrorBits est l'ordre des bits de hrPrinterDetectedErrorState (RFC 2790,
// bit 0 = bit de poids fort du premier octet).
var ErrorBits = []string{"lowPaper", "noPaper", "lowToner", "noToner", "doorOpen", "jammed", "offline", "serviceRequested",
	"inputTrayMissing", "outputTrayMissing", "markerSupplyMissing", "outputNearFull", "outputFull", "inputTrayEmpty", "overduePreventMaint"}

// DecodeErrorState décode le champ de bits hrPrinterDetectedErrorState.
func DecodeErrorState(b []byte) []string {
	out := []string{}
	for i, name := range ErrorBits {
		if i/8 < len(b) && b[i/8]&(0x80>>uint(i%8)) != 0 {
			out = append(out, name)
		}
	}
	return out
}

// SupplyType renvoie le nom d'un PrtMarkerSuppliesTypeTC.
func SupplyType(t int) string {
	names := map[int]string{1: "other", 2: "unknown", 3: "toner", 4: "wasteToner", 5: "ink", 6: "inkCartridge", 7: "inkRibbon",
		8: "wasteInk", 9: "opc", 10: "developer", 11: "fuserOil", 12: "solidWax", 13: "ribbonWax", 14: "wasteWax", 15: "fuser",
		16: "coronaWire", 17: "fuserOilWick", 18: "cleanerUnit", 19: "fuserCleaningPad", 20: "transferUnit", 21: "tonerCartridge",
		22: "fuserOiler", 23: "water", 24: "wasteWater", 25: "glueWaterAdditive", 26: "wastePaper", 27: "bindingSupply",
		28: "bandingSupply", 29: "stitchingWire", 30: "shrinkWrap", 31: "paperWrap", 32: "staples", 33: "inserts", 34: "covers"}
	if n, ok := names[t]; ok {
		return n
	}
	return "unknown"
}

// SupplyUnit renvoie le nom d'un PrtMarkerSuppliesSupplyUnitTC.
func SupplyUnit(u int) string {
	names := map[int]string{1: "other", 2: "unknown", 3: "tenThousandthsOfInches", 4: "micrometers", 7: "impressions", 8: "sheets",
		11: "hours", 12: "thousandthsOfOunces", 13: "tenthsOfGrams", 14: "hundrethsOfFluidOunces", 15: "tenthsOfMilliliters",
		16: "feet", 17: "meters", 18: "items", 19: "percent"}
	if n, ok := names[u]; ok {
		return n
	}
	return "unknown"
}

// AlertGroup renvoie le nom d'un PrtAlertGroupTC.
func AlertGroup(g int) string {
	names := map[int]string{1: "other", 3: "hostResourcesMIBStorageTable", 4: "hostResourcesMIBDeviceTable", 5: "generalPrinter",
		6: "cover", 7: "localization", 8: "input", 9: "output", 10: "marker", 11: "markerSupplies", 12: "markerColorant",
		13: "mediaPath", 14: "channel", 15: "interpreter", 16: "consoleDisplayBuffer", 17: "consoleLights", 18: "alert",
		30: "finDevice", 31: "finSupply", 32: "finSupplyMediaInput", 33: "finAttribute"}
	if n, ok := names[g]; ok {
		return n
	}
	return "other"
}

// AlertCodeName renvoie le nom d'un PrtAlertCodeTC (RFC 3805).
func AlertCodeName(c int) string {
	names := map[int]string{1: "other", 2: "unknown", 3: "coverOpen", 4: "coverClosed", 5: "interlockOpen", 6: "interlockClosed",
		7: "configurationChange", 8: "jam", 9: "subunitMissing", 10: "subunitLifeAlmostOver", 11: "subunitLifeOver",
		12: "subunitAlmostEmpty", 13: "subunitEmpty", 14: "subunitAlmostFull", 15: "subunitFull", 16: "subunitNearLimit",
		17: "subunitAtLimit", 18: "subunitOpened", 19: "subunitClosed", 20: "subunitTurnedOn", 21: "subunitTurnedOff",
		22: "subunitOffline", 23: "subunitPowerSaver", 24: "subunitWarmingUp", 25: "subunitAdded", 26: "subunitRemoved",
		27: "subunitResourceAdded", 28: "subunitResourceRemoved", 29: "subunitRecoverableFailure", 30: "subunitUnrecoverableFailure",
		31: "subunitRecoverableStorageError", 32: "subunitUnrecoverableStorageError", 33: "subunitMotorFailure",
		34: "subunitMemoryExhausted", 35: "subunitUnderTemperature", 36: "subunitOverTemperature", 37: "subunitTimingFailure",
		38: "subunitThermistorFailure", 501: "doorOpen", 502: "doorClosed", 503: "powerUp", 504: "powerDown",
		505: "printerNMSReset", 506: "printerManualReset", 507: "printerReadyToPrint", 801: "inputMediaTrayMissing",
		802: "inputMediaSizeChange", 803: "inputMediaWeightChange", 804: "inputMediaTypeChange", 805: "inputMediaColorChange",
		806: "inputMediaFormPartsChange", 807: "inputMediaSupplyLow", 808: "inputMediaSupplyEmpty", 809: "inputMediaChangeRequest",
		810: "inputManualInputRequest", 811: "inputTrayPositionFailure", 812: "inputTrayElevationFailure", 813: "inputCannotFeedSizeSelected",
		901: "outputMediaTrayMissing", 902: "outputMediaTrayAlmostFull", 903: "outputMediaTrayFull", 904: "outputMailboxSelectFailure",
		1001: "markerFuserUnderTemperature", 1002: "markerFuserOverTemperature", 1003: "markerFuserTimingFailure",
		1004: "markerFuserThermistorFailure", 1005: "markerAdjustingPrintQuality", 1101: "markerTonerEmpty", 1102: "markerInkEmpty",
		1103: "markerPrintRibbonEmpty", 1104: "markerTonerAlmostEmpty", 1105: "markerInkAlmostEmpty", 1106: "markerPrintRibbonAlmostEmpty",
		1107: "markerWasteTonerReceptacleAlmostFull", 1108: "markerWasteInkReceptacleAlmostFull", 1109: "markerWasteTonerReceptacleFull",
		1110: "markerWasteInkReceptacleFull", 1111: "markerOpcLifeAlmostOver", 1112: "markerOpcLifeOver", 1113: "markerDeveloperAlmostEmpty",
		1114: "markerDeveloperEmpty", 1115: "markerTonerCartridgeMissing", 1301: "mediaPathMediaTrayMissing",
		1302: "mediaPathMediaTrayAlmostFull", 1303: "mediaPathMediaTrayFull", 1304: "mediaPathCannotDuplexMediaSelected",
		1501: "interpreterMemoryIncrease", 1502: "interpreterMemoryDecrease", 1503: "interpreterCartridgeAdded",
		1504: "interpreterCartridgeDeleted", 1505: "interpreterResourceAdded", 1506: "interpreterResourceDeleted",
		1507: "interpreterResourceUnavailable", 1509: "interpreterComplexPageEncountered", 1801: "alertRemovalOfBinaryChangeEntry"}
	if n, ok := names[c]; ok {
		return n
	}
	return "code " + strconv.Itoa(c)
}
