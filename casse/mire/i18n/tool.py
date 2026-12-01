T = {
"mire.title": ("Mire — audit d'écrans et d'affichage", "Mire — audit van schermen en weergave", "Mire — display and monitor audit"),
"mire.cmd.screens": ("Écrans, EDID, configuration, constats", "Schermen, EDID, configuratie, vaststellingen", "Monitors, EDID, configuration, findings"),
"mire.cmd.edid": ("Décoder un EDID (fichier binaire ou hexadécimal)", "Een EDID decoderen (binair of hexadecimaal bestand)", "Decode an EDID (binary or hex file)"),
"mire.cmd.export": ("Exporter les EDID des écrans branchés", "EDID's van aangesloten schermen exporteren", "Export the EDIDs of connected monitors"),
"mire.cmd.tdr": ("Réinitialisations du pilote graphique (30 jours)", "Resets van het beeldstuurprogramma (30 dagen)", "Graphics driver resets (30 days)"),
"mire.report.screens": ("Écrans et affichage", "Schermen en weergave", "Monitors and display"),
"mire.report.edid": ("Décodage EDID", "EDID-decodering", "EDID decoding"),
"mire.limit.collect": ("Collecte incomplète (%s) : %s", "Onvolledige verzameling (%s): %s", "Incomplete collection (%s): %s"),
"mire.limit.hdcp": ("HDCP lu via Output Protection Manager « au mieux » : certains pilotes refusent la session ; seule la prise en charge par la sortie est lue, pas la version HDCP négociée avec l'écran.", "HDCP gelezen via Output Protection Manager « bij benadering »: sommige stuurprogramma's weigeren de sessie; enkel ondersteuning door de uitgang wordt gelezen, niet de onderhandelde HDCP-versie.", "HDCP read via Output Protection Manager \"best effort\": some drivers refuse the session; only output support is read, not the HDCP version negotiated with the monitor."),
"mire.limit.wmi": ("EDID lu dans le registre (copie mise en cache par Windows au branchement), non relu en direct sur le câble.", "EDID gelezen uit het register (kopie die Windows bij het aansluiten bewaart), niet live via de kabel.", "EDID read from the registry (copy cached by Windows at connection time), not re-read live over the cable."),
"mire.edid.valid": ("EDID valide : %s %s", "Geldig EDID: %s %s", "Valid EDID: %s %s"),
"mire.edid.exported": ("EDID exporté : %s", "EDID geëxporteerd: %s", "EDID exported: %s"),
"mire.tdr.none": ("Aucune réinitialisation du pilote graphique sur 30 jours", "Geen resets van het beeldstuurprogramma in 30 dagen", "No graphics driver reset in 30 days"),
}
for k, v in {"gdi":("Sortie Windows","Windows-uitgang","Windows output"),"connector":("Connecteur","Connector","Connector"),
"current":("Mode actuel","Huidige modus","Current mode"),"scale":("Mise à l'échelle","Schaal","Scaling"),"color":("Couleur","Kleur","Colour"),
"week":("semaine","week","week"),"modelyear":("année modèle","modeljaar","model year"),"manufacturer":("Fabricant","Fabrikant","Manufacturer"),
"model":("Modèle","Model","Model"),"serial":("N° de série","Serienummer","Serial number"),"made":("Fabrication","Productie","Manufactured"),
"size":("Taille","Grootte","Size"),"native":("Mode natif","Native modus","Native mode"),"interface":("Interface déclarée","Opgegeven interface","Declared interface"),
"range":("Plage acceptée","Aanvaard bereik","Accepted range"),"gamut":("Gamut (CIE 1931)","Gamut (CIE 1931)","Gamut (CIE 1931)"),
"mode":("Mode","Modus","Mode"),"source":("Source","Bron","Source"),"clock":("Horloge pixel","Pixelklok","Pixel clock"),
"adapter":("Carte graphique","Grafische kaart","Graphics adapter"),"provider":("Éditeur du pilote","Uitgever","Driver provider"),
"driver":("Version du pilote","Versie","Driver version"),"date":("Date","Datum","Date"),"adapters":("Cartes graphiques","Grafische kaarten","Graphics adapters"),
"detail":("Détail","Detail","Detail")}.items():
    T["mire.s."+k] = v
for k, v in {"hdmi":("HDMI","HDMI","HDMI"),"dp":("DisplayPort","DisplayPort","DisplayPort"),"dp-embedded":("eDP (intégré)","eDP (ingebouwd)","eDP (built-in)"),
"dvi":("DVI","DVI","DVI"),"vga":("VGA (analogique)","VGA (analoog)","VGA (analog)"),"internal":("Écran intégré","Ingebouwd scherm","Built-in display"),
"lvds":("LVDS (intégré)","LVDS (ingebouwd)","LVDS (built-in)"),"displaylink":("DisplayLink (USB)","DisplayLink (USB)","DisplayLink (USB)"),
"miracast":("Miracast (sans fil)","Miracast (draadloos)","Miracast (wireless)"),"indirect-wired":("Affichage indirect (USB/dock)","Indirecte weergave (USB/dock)","Indirect display (USB/dock)"),
"indirect-virtual":("Écran virtuel","Virtueel scherm","Virtual display"),"dp-usb-tunnel":("DisplayPort via USB4/Thunderbolt","DisplayPort via USB4/Thunderbolt","DisplayPort over USB4/Thunderbolt"),
"udi":("UDI","UDI","UDI"),"udi-embedded":("UDI (intégré)","UDI (ingebouwd)","UDI (built-in)"),"other":("Autre","Andere","Other")}.items():
    T["mire.conn."+k] = v
