//go:build windows

package display

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha512"
	"crypto/x509"
	"encoding/asn1"
	"encoding/binary"
	"errors"
	"fmt"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Output Protection Manager (dxva2.dll) : lecture des protections prises en
// charge par une sortie vidéo (HDCP) et du type de connecteur.
var (
	procOPMGetVideoOutputs = windows.NewLazySystemDLL("dxva2.dll").NewProc("OPMGetVideoOutputsFromHMONITOR")
	procCoTaskMemFree      = windows.NewLazySystemDLL("ole32.dll").NewProc("CoTaskMemFree")
	opmGetSupportedProt    = windows.GUID{Data1: 0x38f2a801, Data2: 0x9a6c, Data3: 0x48bb, Data4: [8]byte{0x91, 0x07, 0xb6, 0x69, 0x6e, 0x6f, 0x17, 0x97}}
)

const (
	opmVOSOPMSemantics = 1
	opmProtectionHDCP  = 0x2
	vtStartInit        = 3
	vtFinishInit       = 4
	vtGetInformation   = 5
	vtRelease          = 2
)

func comCall(obj unsafe.Pointer, idx int, args ...uintptr) uintptr {
	vtbl := *(*unsafe.Pointer)(obj)
	fn := *(*uintptr)(unsafe.Add(vtbl, uintptr(idx)*unsafe.Sizeof(uintptr(0))))
	r, _, _ := syscall.SyscallN(fn, append([]uintptr{uintptr(obj)}, args...)...)
	return r
}

// leafRSAKey extrait la clé publique RSA du certificat du pilote (DER
// simple, chaîne concaténée ou PKCS#7 dégénéré).
func leafRSAKey(cert []byte) (*rsa.PublicKey, error) {
	if certs, err := x509.ParseCertificates(cert); err == nil && len(certs) > 0 {
		if k, ok := certs[0].PublicKey.(*rsa.PublicKey); ok {
			return k, nil
		}
	}
	var ci struct {
		OID     asn1.ObjectIdentifier
		Content asn1.RawValue `asn1:"explicit,tag:0"`
	}
	if _, err := asn1.Unmarshal(cert, &ci); err == nil {
		var sd struct {
			Version      int
			Digests      asn1.RawValue
			ContentInfo  asn1.RawValue
			Certificates asn1.RawValue `asn1:"optional,tag:0"`
		}
		if _, err := asn1.Unmarshal(ci.Content.Bytes, &sd); err == nil {
			if certs, err := x509.ParseCertificates(sd.Certificates.Bytes); err == nil && len(certs) > 0 {
				if k, ok := certs[0].PublicKey.(*rsa.PublicKey); ok {
					return k, nil
				}
			}
		}
	}
	return nil, errors.New("format de certificat OPM non reconnu")
}

func queryHDCP(hmon uintptr) *HDCP {
	h := &HDCP{}
	if err := procOPMGetVideoOutputs.Find(); err != nil {
		h.Error = err.Error()
		return h
	}
	var n uint32
	var arr *unsafe.Pointer
	if r, _, _ := procOPMGetVideoOutputs.Call(hmon, opmVOSOPMSemantics, uintptr(unsafe.Pointer(&n)), uintptr(unsafe.Pointer(&arr))); r != 0 || n == 0 || arr == nil {
		h.Error = fmt.Sprintf("OPMGetVideoOutputsFromHMONITOR : 0x%08x", r)
		return h
	}
	outs := unsafe.Slice(arr, n)
	defer func() {
		for _, o := range outs {
			comCall(o, vtRelease)
		}
		_, _, _ = procCoTaskMemFree.Call(uintptr(unsafe.Pointer(arr)))
	}()
	o := outs[0]
	var rnd [16]byte
	var certPtr *byte
	var certLen uint32
	if r := comCall(o, vtStartInit, uintptr(unsafe.Pointer(&rnd)), uintptr(unsafe.Pointer(&certPtr)), uintptr(unsafe.Pointer(&certLen))); r != 0 {
		h.Error = fmt.Sprintf("StartInitialization : 0x%08x", r)
		return h
	}
	if certPtr == nil {
		h.Error = "certificat OPM absent"
		return h
	}
	cert := append([]byte(nil), unsafe.Slice(certPtr, certLen)...)
	_, _, _ = procCoTaskMemFree.Call(uintptr(unsafe.Pointer(certPtr)))
	pub, err := leafRSAKey(cert)
	if err != nil {
		h.Error = err.Error()
		return h
	}
	key := make([]byte, 16)
	_, _ = rand.Read(key)
	var seqStatus, seqCommand uint32
	var seqBuf [8]byte
	_, _ = rand.Read(seqBuf[:])
	seqStatus, seqCommand = binary.LittleEndian.Uint32(seqBuf[:4]), binary.LittleEndian.Uint32(seqBuf[4:])
	plain := make([]byte, 0, 40)
	plain = append(plain, rnd[:]...)
	plain = append(plain, key...)
	plain = binary.LittleEndian.AppendUint32(plain, seqStatus)
	plain = binary.LittleEndian.AppendUint32(plain, seqCommand)
	enc, err := rsa.EncryptOAEP(sha512.New(), rand.Reader, pub, plain, nil)
	if err != nil {
		h.Error = err.Error()
		return h
	}
	var initParams [256]byte
	copy(initParams[:], enc)
	if r := comCall(o, vtFinishInit, uintptr(unsafe.Pointer(&initParams[0]))); r != 0 {
		h.Error = fmt.Sprintf("FinishInitialization : 0x%08x", r)
		return h
	}
	// OPM_GET_INFO_PARAMETERS : omac(16) rnRandom(16) guid(16) seq(4) cbParams(4) params(4056).
	req := make([]byte, 4112)
	var reqRnd [16]byte
	_, _ = rand.Read(reqRnd[:])
	copy(req[16:32], reqRnd[:])
	g := opmGetSupportedProt
	binary.LittleEndian.PutUint32(req[32:], g.Data1)
	binary.LittleEndian.PutUint16(req[36:], g.Data2)
	binary.LittleEndian.PutUint16(req[38:], g.Data3)
	copy(req[40:48], g.Data4[:])
	binary.LittleEndian.PutUint32(req[48:], seqStatus)
	mac, err := OMAC1(key, req[16:])
	if err != nil {
		h.Error = err.Error()
		return h
	}
	copy(req[0:16], mac)
	resp := make([]byte, 4096)
	if r := comCall(o, vtGetInformation, uintptr(unsafe.Pointer(&req[0])), uintptr(unsafe.Pointer(&resp[0]))); r != 0 {
		h.Error = fmt.Sprintf("GetInformation : 0x%08x", r)
		return h
	}
	// OPM_REQUESTED_INFORMATION : omac(16) cb(4) OPM_STANDARD_INFORMATION{rnd(16) status(4) info(4)…}.
	std := resp[20:]
	if string(std[:16]) != string(reqRnd[:]) {
		h.Error = "réponse OPM non liée à la requête"
		return h
	}
	info := binary.LittleEndian.Uint32(std[20:])
	sup := info&opmProtectionHDCP != 0
	h.Supported, h.Determined = &sup, true
	return h
}
