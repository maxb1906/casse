T = {}
for k, v in {"ip":("Adresse IP","IP-adres","IP address"),"ports":("Ports","Poorten","Ports"),"status":("État","Status","Status"),
"formats":("Langages acceptés","Aanvaarde talen","Accepted languages"),"supply":("Consommable","Verbruiksartikel","Supply"),"type":("Type","Type","Type"),
"level":("Niveau","Niveau","Level"),"raw":("Valeur brute","Ruwe waarde","Raw value"),"color":("Couleur","Kleur","Colour"),"tray":("Bac","Lade","Tray"),
"alert":("Alerte","Waarschuwing","Alert"),"code":("Code","Code","Code"),"group":("Groupe / gravité","Groep / ernst","Group / severity"),"age":("Ancienneté","Ouderdom","Age"),
"counter":("Compteur (* MIB privée, à valider)","Teller (* privé MIB, te valideren)","Counter (* private MIB, to be validated)"),"value":("Valeur","Waarde","Value"),
"document":("Document","Document","Document"),"user":("Utilisateur","Gebruiker","User"),"queue":("File","Wachtrij","Queue"),"driver":("Pilote","Stuurprogramma","Driver"),
"port":("Port","Poort","Port"),"jobs":("Travaux","Taken","Jobs"),"shared":("partagée","gedeeld","shared"),"host":("Hôte","Host","Host"),"reachable":("Joignable","Bereikbaar","Reachable"),
"env":("Environnement","Omgeving","Environment"),"provider":("Éditeur","Uitgever","Provider"),"version":("Version","Versie","Version"),"date":("Date","Datum","Date"),
"submitted":("Soumis","Ingediend","Submitted"),"component":("Composant","Onderdeel","Component"),"builtin":("Fourni par Windows","Geleverd door Windows","Built into Windows"),
"spooler":("Spouleur d'impression","Afdrukspooler","Print spooler"),"service":("Service","Service","Service"),"spooldir":("Dossier du spouleur","Spoolermap","Spool folder"),
"spoolfiles":("Fichiers dans le spouleur","Bestanden in de spooler","Files in the spooler"),"drivers":("Pilotes","Stuurprogramma's","Drivers"),
"components":("Moniteurs et processeurs d'impression","Monitors en afdrukprocessors","Port monitors and print processors"),"name":("Nom","Naam","Name"),
"sources":("Sources","Bronnen","Sources"),"discovery":("Imprimantes découvertes (%d)","Gevonden printers (%d)","Discovered printers (%d)")}.items():
    T["presse.s."+k] = v
