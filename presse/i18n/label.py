# Imprimantes d'étiquettes (ZPL / EPL) — clés (fr, nl, en).
T = {
"presse.f.label.identity": ("Imprimante d'étiquettes %s : %s %s", "Etikettenprinter %s: %s %s", "Label printer %s: %s %s"),
"presse.f.label.noanswer": ("L'imprimante d'étiquettes ne répond pas aux requêtes d'état sur le port 9100", "De etikettenprinter antwoordt niet op statusverzoeken op poort 9100", "The label printer does not answer status requests on port 9100"),
"presse.f.label.noanswer.detail": ("Langage d'émulation différent (ZPL/EPL), port réservé à un autre logiciel, ou modèle sans retour d'état réseau.", "Andere emulatietaal (ZPL/EPL), poort in gebruik door andere software, of model zonder netwerkstatus.", "Different emulation language (ZPL/EPL), port held by other software, or model without network status."),
"presse.f.label.nostatus": ("EPL ne renvoie pas l'état papier/ruban : identification seulement", "EPL geeft geen papier-/lintstatus terug: alleen identificatie", "EPL does not report paper/ribbon status: identification only"),
"presse.f.label.ready": ("Étiquettes : papier, ruban et tête en ordre, imprimante prête", "Etiketten: papier, lint en kop in orde, printer gereed", "Labels: media, ribbon and head OK, printer ready"),
"presse.f.label.paper": ("Étiquettes épuisées ou mal détectées", "Etiketten op of slecht gedetecteerd", "Labels out or not detected"),
"presse.f.label.paper.fix": ("Recharger le rouleau ; s'il est présent, relancer le calibrage (bouton avance maintenu, ou ~JC).", "De rol herladen; als hij aanwezig is, opnieuw kalibreren (doorvoerknop ingedrukt houden, of ~JC).", "Reload the roll; if present, recalibrate (hold the feed button, or ~JC)."),
"presse.f.label.ribbon": ("Ruban épuisé ou absent (transfert thermique)", "Lint op of afwezig (thermische overdracht)", "Ribbon out or missing (thermal transfer)"),
"presse.f.label.ribbon.fix": ("Remplacer le ruban, côté encré vers l'étiquette ; pour du papier thermique direct, régler le mode d'impression en thermique direct.", "Het lint vervangen, inktzijde naar het etiket; voor direct thermisch papier de afdrukmodus op direct thermisch zetten.", "Replace the ribbon, ink side towards the label; for direct thermal media, set print mode to direct thermal."),
"presse.f.label.head": ("Tête d'impression ouverte", "Printkop open", "Print head open"),
"presse.f.label.head.fix": ("Refermer la tête jusqu'au déclic.", "De kop sluiten tot hij vastklikt.", "Close the head until it clicks."),
"presse.f.label.hot": ("Tête d'impression trop chaude : impression suspendue", "Printkop te heet: afdrukken onderbroken", "Print head too hot: printing suspended"),
"presse.f.label.hot.fix": ("Réduire la densité (darkness) ou la vitesse ; laisser refroidir.", "De densiteit (darkness) of snelheid verlagen; laten afkoelen.", "Lower darkness or speed; let it cool down."),
"presse.f.label.paused": ("Imprimante d'étiquettes en pause", "Etikettenprinter gepauzeerd", "Label printer paused"),
"presse.f.label.paused.fix": ("Appuyer sur Pause/Reprise sur l'imprimante (ou ~PS).", "Op Pauze/Hervatten drukken op de printer (of ~PS).", "Press Pause/Resume on the printer (or ~PS)."),
"presse.f.label.buffer": ("Mémoire de réception pleine : travaux en attente", "Ontvangstbuffer vol: taken in wachtrij", "Receive buffer full: jobs waiting"),
"presse.lang.zpl": ("Étiquette ZPL (Zebra)", "ZPL-etiket (Zebra)", "ZPL label (Zebra)"),
"presse.lang.epl": ("Étiquette EPL (Zebra/Eltron)", "EPL-etiket (Zebra/Eltron)", "EPL label (Zebra/Eltron)"),
}
T.update({
"presse.ui.label": ("Imprimante d'étiquettes", "Etikettenprinter", "Label printer"),
"presse.ui.label.auto": ("auto (si identifiée)", "auto (indien herkend)", "auto (if identified)"),
"presse.ui.label.zpl": ("forcer ZPL (Zebra)", "ZPL forceren (Zebra)", "force ZPL (Zebra)"),
"presse.ui.label.epl": ("forcer EPL", "EPL forceren", "force EPL"),
"presse.ui.label.off": ("ne pas interroger", "niet bevragen", "do not query"),
})
