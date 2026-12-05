# Audit de serveur d'impression — clés (fr, nl, en).
T = {
"presse.cmd.serveraudit": ("Audit d'un serveur d'impression (lecture seule)", "Audit van een printserver (alleen lezen)", "Print server audit (read-only)"),
"presse.report.serveraudit": ("Audit du serveur d'impression", "Audit van de printserver", "Print server audit"),
"presse.f.server.noshare": ("Aucune file partagée : ce poste n'est pas un serveur d'impression", "Geen gedeelde wachtrij: deze computer is geen printserver", "No shared queue: this computer is not a print server"),
"presse.f.server.summary": ("%d file(s) partagée(s), %d publiée(s) dans l'annuaire ; pilotes v3 : %d, v4 : %d", "%d gedeelde wachtrij(en), %d gepubliceerd in de directory; v3-stuurprogramma's: %d, v4: %d", "%d shared queue(s), %d published in the directory; v3 drivers: %d, v4: %d"),
"presse.f.server.v3": ("%d file(s) partagée(s) avec pilote v3 : %s", "%d gedeelde wachtrij(en) met v3-stuurprogramma: %s", "%d shared queue(s) with a v3 driver: %s"),
"presse.f.server.v3.detail": ("Depuis KB5005652, un utilisateur non administrateur ne peut plus installer un pilote v3 par Point and Print : la connexion échoue si le pilote n'est pas déjà présent sur le poste.", "Sinds KB5005652 kan een gebruiker zonder beheerdersrechten geen v3-stuurprogramma meer via Point and Print installeren: de verbinding mislukt als het stuurprogramma niet al op de pc staat.", "Since KB5005652, a non-administrator can no longer install a v3 driver through Point and Print: the connection fails unless the driver is already on the computer."),
"presse.f.server.v3.fix": ("Préinstaller le pilote sur les postes (package, Intune, GPO) ou passer à un pilote v4 / classe IPP Microsoft.", "Het stuurprogramma vooraf op de pc's installeren (pakket, Intune, GPO) of overstappen op een v4-stuurprogramma / Microsoft IPP-klasse.", "Pre-install the driver on clients (package, Intune, GPO) or move to a v4 driver / Microsoft IPP class driver."),
"presse.f.server.mixed": ("Pilotes v3 et v4 mélangés sur le serveur", "v3- en v4-stuurprogramma's gemengd op de server", "v3 and v4 drivers mixed on the server"),
"presse.f.server.mixed.detail": ("Les fonctions (bacs, finitions) et le déploiement diffèrent selon le type : à harmoniser par modèle.", "Functies (laden, afwerking) en uitrol verschillen per type: per model harmoniseren.", "Features (trays, finishing) and deployment differ by type: harmonise per model."),
"presse.f.server.noarm64": ("Pilotes v3 partagés sans version ARM64 : %s", "Gedeelde v3-stuurprogramma's zonder ARM64-versie: %s", "Shared v3 drivers without an ARM64 version: %s"),
"presse.f.server.noarm64.detail": ("Les postes Windows sur ARM (Copilot+ PC) ne pourront pas se connecter à ces files par Point and Print.", "Windows op ARM-pc's (Copilot+ PC) kunnen via Point and Print geen verbinding maken met deze wachtrijen.", "Windows on ARM computers (Copilot+ PCs) will not be able to connect to these queues through Point and Print."),
"presse.f.server.noarm64.fix": ("Ajouter le pilote ARM64 du constructeur dans la gestion de l'impression, ou utiliser un pilote v4 / classe IPP.", "Het ARM64-stuurprogramma van de fabrikant toevoegen in Afdrukbeheer, of een v4-/IPP-klassestuurprogramma gebruiken.", "Add the vendor's ARM64 driver in Print Management, or use a v4 / IPP class driver."),
"presse.f.server.nox86": ("Pilotes v3 partagés sans version 32 bits : %s", "Gedeelde v3-stuurprogramma's zonder 32-bitversie: %s", "Shared v3 drivers without a 32-bit version: %s"),
"presse.f.server.nox86.detail": ("Seuls d'éventuels postes Windows 32 bits sont concernés.", "Alleen eventuele 32-bit Windows-pc's zijn betrokken.", "Only any remaining 32-bit Windows computers are affected."),
"presse.f.server.unpublished": ("%d file(s) partagée(s) non publiée(s) dans l'annuaire : %s", "%d gedeelde wachtrij(en) niet gepubliceerd in de directory: %s", "%d shared queue(s) not published in the directory: %s"),
"presse.f.server.unpublished.detail": ("Les utilisateurs ne les trouvent pas par « Ajouter une imprimante » (recherche Active Directory).", "Gebruikers vinden ze niet via « Printer toevoegen » (zoeken in Active Directory).", "Users cannot find them through \"Add a printer\" (Active Directory search)."),
"presse.f.server.unpublished.fix": ("Propriétés de la file → Partage → « Répertorier dans l'annuaire », si le domaine est utilisé.", "Eigenschappen van de wachtrij → Delen → « Weergeven in de directory », als het domein wordt gebruikt.", "Queue properties → Sharing → \"List in the directory\", if the domain is used."),
"presse.f.server.nolocation": ("%d file(s) partagée(s) sans emplacement renseigné : %s", "%d gedeelde wachtrij(en) zonder ingevulde locatie: %s", "%d shared queue(s) without a location: %s"),
"presse.f.server.nolocation.detail": ("L'emplacement sert à la recherche par lieu et aide l'utilisateur à choisir la bonne imprimante.", "De locatie dient voor zoeken op plaats en helpt de gebruiker de juiste printer te kiezen.", "The location is used for location-based search and helps users pick the right printer."),
}
T.update({
"presse.s.share": ("Partage", "Share", "Share"),
"presse.s.published": ("Annuaire", "Directory", "Directory"),
"presse.s.location": ("Emplacement", "Locatie", "Location"),
"presse.s.sharedqueues": ("Files partagées", "Gedeelde wachtrijen", "Shared queues"),
})
T.update({"presse.ui.serveraudit": ("Audit serveur d'impression", "Printserveraudit", "Print server audit")})
