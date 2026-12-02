# Casse

**Troubleshooting suite — printing, peripherals, displays, connectivity, traffic, hardware, slowness.**

[Français](README.md) · **English** · [Nederlands](README.nl.md)

Casse answers "**why doesn't it work?**": a symptom, in front of the user, on the computer. The `casse.exe` console
runs a **one-click assessment** and produces an intervention file with a **ticket summary** ready to paste; small
repairs go through a safeguard (simulation → confirmation → journal). GPL-3.0, French, Dutch and English
interface, no telemetry.

> **Suite reorganisation (December 2026)**: Jalon, Tamis and Rodage (from Géomètre) and Loupe (from Établi) join
> Casse; Feuillet becomes a [standalone product](https://github.com/maxb1906/feuillet). The console is the
> **troubleshooting edition** of the engine shared by the three suites ([`socle/console`](https://github.com/maxb1906/socle));
> sister suites: [Géomètre](https://github.com/maxb1906/geometre) (audit) and [Établi](https://github.com/maxb1906/etabli) (intervention).

| Tool | Role | Repository |
|---|---|---|
| **Casse** (`casse.exe`) | Console: one-click assessments, live progress, intervention file, tools, Feuillet launcher | this one |
| **Presse** | Printers: SNMP/IPP/PJL, queues, ports, spooler, scan-to, fleet readings, test page | this one |
| **Trame** | USB, COM ports, serial console, baud-rate detection, barcode scanners | this one |
| **Mire** | Displays: EDID, configuration, graphics driver resets, test patterns | this one |
| **Loupe** | Slow boot and logon, blue screens, resource usage, power | [loupe](https://github.com/maxb1906/loupe) |
| **Jalon** | Layer-by-layer connectivity (DNS, TCP, TLS, HTTP, proxy…) | [jalon](https://github.com/maxb1906/jalon) |
| **Tamis** | Network traffic metadata for diagnosis and security | [tamis](https://github.com/maxb1906/tamis) |
| **Rodage** | Hardware: inventory, health, load and stability tests | [rodage](https://github.com/maxb1906/rodage) |

## Assessments

| Assessment | Tools (order) |
|---|---|
| **Workstation check** | Presse → Trame → Mire |
| **Slow / unstable computer** | Loupe → Rodage (inventory, no load) |
| **Network / "the Internet is down"** | Jalon → Tamis (5-minute capture) |
| **Printing** | full Presse (+ range sweep: `--param presse.plage=10.0.0.0/24`) |
| **Hardware / stability** | Rodage inventory + load test (local, explicit confirmation) |

**Local** diagnosis by default: remote targets are refused unless a profile allows them. Tools of the other suites
present in `outils\` can be used (`suite-complete` bundle).

## Getting started

Download `casse-suite_<version>_windows_amd64.zip` (or `arm64`), check `SHA256SUMS`, unzip, double-click `casse.exe`.
Command line: `casse run --profile bilan-poste-travail --target local`, `casse profiles`, `casse tools --verify`, `casse launch feuillet`.

Exit codes (suite contract v2): 0 OK, 1 warnings, 2 problems, 3 execution error, 4 interrupted, 5 insufficient rights,
6 refused, 7 usage error (**4 before 2.0**; `--legacy-exit-codes` restores it), 8 restart required. See
[docs/NOTES_VERSION_2.0.0.md](docs/NOTES_VERSION_2.0.0.md) (French).

Build: `make test lint vet windows` (Go, no cgo, no npm). License: [GPL-3.0](LICENSE).
