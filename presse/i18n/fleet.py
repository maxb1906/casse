T = {}
for k, v in {"date":("Date du relevé","Datum","Reading date"),"ip":("Adresse IP","IP-adres","IP address"),"vendor":("Constructeur","Fabrikant","Vendor"),
"model":("Modèle","Model","Model"),"serial":("N° de série","Serienummer","Serial number"),"mac":("Adresse MAC","MAC-adres","MAC address"),
"location":("Emplacement","Locatie","Location"),"status":("État","Status","Status"),"total":("Compteur total","Totale teller","Total counter"),
"mono":("Compteur N&B","Teller Z/W","B&W counter"),"color":("Compteur couleur","Teller kleur","Colour counter"),
"supplies":("Consommables","Verbruiksartikelen","Supplies"),"lowest":("Consommable le plus bas","Laagste verbruiksartikel","Lowest supply"),
"alerts":("Alertes","Waarschuwingen","Alerts")}.items():
    T["presse.fleet.col."+k] = v
