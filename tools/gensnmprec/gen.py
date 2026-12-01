#!/usr/bin/env python3
"""Génère les enregistrements .snmprec synthétiques du banc de test.

Structure fidèle aux MIB standard (RFC 1213, RFC 2790 Host-Resources,
RFC 3805 Printer-MIB). Les valeurs sont inventées mais plausibles ; les
cas pièges (valeurs spéciales -2/-3, bourrage, porte ouverte, consommable
non d'origine) sont volontairement présents. À remplacer/compléter par de
vrais enregistrements snmpsim (snmprec) dès qu'ils sont disponibles.
Usage : python3 tools/gensnmprec/gen.py shared/testbench/testdata
"""
import sys, os

def s(v): return ("4x", v.encode().hex())

def rec(path, rows):
    with open(path, "w") as f:
        f.write("# Enregistrement synthétique — voir tools/gensnmprec/gen.py\n")
        for oid, typ, val in rows:
            f.write(f"{oid}|{typ}|{val}\n")

def printer(ent, descr, name, serial, life, supplies, colorants, trays, covers, alerts,
            hrstatus=3, devstatus=2, errbits=b"\x00\x00", display="READY", mac="00:11:22:33:44:55", uptime=8640000, extra=()):
    r = []
    S = lambda oid, v: r.append((oid,) + s(v))
    I = lambda oid, v: r.append((oid, "2", str(v)))
    S("1.3.6.1.2.1.1.1.0", descr)
    r.append(("1.3.6.1.2.1.1.2.0", "6", f"1.3.6.1.4.1.{ent}.1"))
    r.append(("1.3.6.1.2.1.1.3.0", "67", str(uptime)))
    S("1.3.6.1.2.1.1.4.0", "")
    S("1.3.6.1.2.1.1.5.0", name)
    S("1.3.6.1.2.1.1.6.0", "Accueil RDC")
    r.append(("1.3.6.1.2.1.2.2.1.6.1", "4x", mac.replace(":", "").lower()))
    S("1.3.6.1.2.1.25.3.2.1.3.1", descr.split(";")[0])
    I("1.3.6.1.2.1.25.3.2.1.5.1", devstatus)
    I("1.3.6.1.2.1.25.3.5.1.1.1", hrstatus)
    r.append(("1.3.6.1.2.1.25.3.5.1.2.1", "4x", errbits.hex()))
    for i, (cover_desc, st) in enumerate(covers, 1):
        S(f"1.3.6.1.2.1.43.6.1.1.2.1.{i}", cover_desc)
        I(f"1.3.6.1.2.1.43.6.1.1.3.1.{i}", st)
    S("1.3.6.1.2.1.43.5.1.1.16.1", name)
    S("1.3.6.1.2.1.43.5.1.1.17.1", serial)
    for i, (tname, ttype, maxc, cur, status) in enumerate(trays, 1):
        I(f"1.3.6.1.2.1.43.8.2.1.2.1.{i}", ttype)
        I(f"1.3.6.1.2.1.43.8.2.1.8.1.{i}", 8)
        I(f"1.3.6.1.2.1.43.8.2.1.9.1.{i}", maxc)
        I(f"1.3.6.1.2.1.43.8.2.1.10.1.{i}", cur)
        I(f"1.3.6.1.2.1.43.8.2.1.11.1.{i}", status)
        S(f"1.3.6.1.2.1.43.8.2.1.13.1.{i}", tname)
    I("1.3.6.1.2.1.43.10.2.1.4.1.1", life)
    for i, (desc, cls, typ, unit, maxc, lvl, col) in enumerate(supplies, 1):
        I(f"1.3.6.1.2.1.43.11.1.1.3.1.{i}", col)
        I(f"1.3.6.1.2.1.43.11.1.1.4.1.{i}", cls)
        I(f"1.3.6.1.2.1.43.11.1.1.5.1.{i}", typ)
        S(f"1.3.6.1.2.1.43.11.1.1.6.1.{i}", desc)
        I(f"1.3.6.1.2.1.43.11.1.1.7.1.{i}", unit)
        I(f"1.3.6.1.2.1.43.11.1.1.8.1.{i}", maxc)
        I(f"1.3.6.1.2.1.43.11.1.1.9.1.{i}", lvl)
    for i, c in enumerate(colorants, 1):
        S(f"1.3.6.1.2.1.43.12.1.1.4.1.{i}", c)
    S("1.3.6.1.2.1.43.16.5.1.2.1.1", display)
    for i, (sev, grp, code, desc, t) in enumerate(alerts, 1):
        I(f"1.3.6.1.2.1.43.18.1.1.2.1.{i}", sev)
        I(f"1.3.6.1.2.1.43.18.1.1.4.1.{i}", grp)
        I(f"1.3.6.1.2.1.43.18.1.1.7.1.{i}", code)
        S(f"1.3.6.1.2.1.43.18.1.1.8.1.{i}", desc)
        r.append((f"1.3.6.1.2.1.43.18.1.1.9.1.{i}", "67", str(t)))
    r.extend(extra)
    return r

out = sys.argv[1]
# HP M404 : monochrome, toner bas, bourrage dans l'historique, tout fonctionne.
rec(os.path.join(out, "hp-m404.snmprec"), printer(
    11, "HP ETHERNET MULTI-ENVIRONMENT,ROM none,JETDIRECT,JD153,EEPROM JSI24090032,CIDATE 03/02/2023", "HP LaserJet Pro M404dn",
    "PHBQK12345", 48213,
    [("Black Cartridge HP CF259A", 3, 3, 19, 100, 8, 1)], ["black"],
    [("Tray 1", 4, 100, -2, 0), ("Tray 2", 4, 250, -3, 0)],
    [("Front Door", 4)],
    [(4, 11, 1104, "Black Cartridge Low", 8600000), (3, 13, 8, "Paper jam in tray 2 area", 8100000)],
    errbits=b"\x20\x00", display="Black Cartridge Low"))
# Kyocera : couleur, une cartouche non d'origine, bac récupération presque plein.
rec(os.path.join(out, "kyocera-m5526.snmprec"), printer(
    1347, "KYOCERA Document Solutions Printing System", "ECOSYS M5526cdw", "VCF9X01234", 152340,
    [("TK-5240K", 3, 3, 19, 100, 64, 1), ("TK-5240C", 3, 3, 19, 100, 22, 2), ("TK-5240M", 3, 3, 19, 100, 0, 3),
     ("Unknown toner (Y)", 3, 3, 19, 100, -2, 4), ("Waste Toner Box", 4, 4, 19, 100, -3, 0)],
    ["black", "cyan", "magenta", "yellow"],
    [("Cassette 1", 4, 250, 120, 0), ("MP Tray", 6, 50, 0, 0)],
    [("Front cover", 4)],
    [(3, 11, 1101, "Toner empty (M)", 8500000), (4, 11, 1107, "Waste toner box almost full", 8550000)],
    hrstatus=1, devstatus=3, errbits=b"\x10\x00", display="Add toner. (M)", mac="00:17:c8:11:22:33",
    extra=[("1.3.6.1.4.1.1347.42.3.1.1.1.1.1", "2", "152340"),
           ("1.3.6.1.4.1.1347.42.3.1.2.1.1.1.1", "2", "98110"),
           ("1.3.6.1.4.1.1347.42.3.1.2.1.1.1.3", "2", "54230")]))
# Brother : porte ouverte, hors ligne.
rec(os.path.join(out, "brother-hll5100.snmprec"), printer(
    2435, "Brother NC-8300h, Firmware Ver.1.22  (19.05.15),MID 8C5-F64,FID 2", "Brother HL-L5100DN series", "E78123K9N456789", 30551,
    [("Toner", 3, 3, 19, 100, 45, 1), ("Drum Unit", 3, 9, 7, 30000, 2900, 1)], ["black"],
    [("Tray1", 4, 250, 200, 0)],
    [("Front Cover", 3)],
    [(3, 6, 3, "Cover is Open", 8630000)],
    hrstatus=1, devstatus=5, errbits=b"\x0a\x00", display="Cover is Open", mac="30:05:5c:01:02:03"))
# Ricoh : couleur, tout va bien, compteurs privés.
rec(os.path.join(out, "ricoh-imc3000.snmprec"), printer(
    367, "RICOH IM C3000 1.06 / RICOH Network Printer C model / RICOH Network Scanner C model", "RICOH IM C3000", "3101R123456", 210000,
    [("Toner (Black)", 3, 3, 19, 100, 80, 1), ("Toner (Cyan)", 3, 3, 19, 100, 70, 2), ("Toner (Magenta)", 3, 3, 19, 100, 60, 3),
     ("Toner (Yellow)", 3, 3, 19, 100, 50, 4), ("Waste Toner Bottle", 4, 4, 19, 100, 30, 0)],
    ["black", "cyan", "magenta", "yellow"],
    [("Tray 1", 4, 550, 300, 0), ("Tray 2", 4, 550, 550, 0)],
    [("Front Cover", 4)], [], display="Ready", mac="00:26:73:aa:bb:cc",
    extra=[("1.3.6.1.4.1.367.3.2.1.2.19.5.1.5.1", "4x", "Total".encode().hex()),
           ("1.3.6.1.4.1.367.3.2.1.2.19.5.1.5.2", "4x", "Printer: Black & White".encode().hex()),
           ("1.3.6.1.4.1.367.3.2.1.2.19.5.1.5.3", "4x", "Printer: Full Color".encode().hex()),
           ("1.3.6.1.4.1.367.3.2.1.2.19.5.1.5.4", "4x", "Copy: Black & White".encode().hex()),
           ("1.3.6.1.4.1.367.3.2.1.2.19.5.1.9.1", "2", "210000"),
           ("1.3.6.1.4.1.367.3.2.1.2.19.5.1.9.2", "2", "120000"),
           ("1.3.6.1.4.1.367.3.2.1.2.19.5.1.9.3", "2", "60000"),
           ("1.3.6.1.4.1.367.3.2.1.2.19.5.1.9.4", "2", "30000")]))
print("ok")
