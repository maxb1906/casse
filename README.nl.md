# Casse

**Suite voor probleemoplossing — afdrukken, randapparatuur, schermen, connectiviteit, verkeer, hardware, traagheid.**

[Français](README.md) · [English](README.en.md) · **Nederlands**

Casse beantwoordt de vraag "**waarom werkt het niet?**": een symptoom, bij de gebruiker, op de pc. De console
`casse.exe` start een **overzicht met één klik** en maakt een interventiedossier met een **ticketsamenvatting**;
kleine herstellingen verlopen via een beveiliging (simulatie → bevestiging → logboek). GPL-3.0, interface in het
Frans, Nederlands en Engels, geen telemetrie.

> **Reorganisatie van de suites (december 2026)**: Jalon, Tamis en Rodage (uit Géomètre) en Loupe (uit Établi)
> komen bij Casse; Feuillet wordt een [zelfstandig product](https://github.com/maxb1906/feuillet). De console is de
> **editie Probleemoplossing** van de gemeenschappelijke motor ([`socle/console`](https://github.com/maxb1906/socle)).

| Overzicht | Hulpmiddelen (volgorde) |
|---|---|
| **Overzicht werkplek** | Presse → Trame → Mire |
| **Trage / instabiele pc** | Loupe → Rodage (inventaris, zonder belasting) |
| **Netwerk / „Internet werkt niet”** | Jalon → Tamis (5 minuten vastleggen) |
| **Afdrukken** | Presse volledig |
| **Hardware / stabiliteit** | Rodage inventaris + belastingstest (lokaal, uitdrukkelijke bevestiging) |

Starten: download `casse-suite_<versie>_windows_amd64.zip` (of `arm64`), controleer `SHA256SUMS`, pak uit en
dubbelklik op `casse.exe`. Opdrachtregel: `casse --lang nl run --profile bilan-poste-travail --target local`.
Afsluitcodes (suitecontract v2): 0 OK, 1 waarschuwingen, 2 problemen, 3 uitvoeringsfout, 4 onderbroken,
5 onvoldoende rechten, 6 geweigerd, 7 verkeerd gebruik (**4 vóór 2.0**), 8 herstart vereist.

Licentie [GPL-3.0](LICENSE).
