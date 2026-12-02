# Casse 2.0.0 — notes de version (réorganisation des suites)

## Changement incompatible : codes de sortie

Les trois suites (Géomètre, Casse, Établi) partagent désormais **les mêmes codes de sortie** (contrat suite v2) :

| Code | Sens | Casse 1.x |
|---|---|---|
| 0 | OK | 0 |
| 1 | Avertissements | 1 |
| 2 | Problèmes | 2 |
| 3 | Erreur d'exécution | 3 |
| 4 | **Interrompu** (délai, annulation) | 4 = *utilisation incorrecte* |
| 5 | Droits insuffisants | 5 |
| 6 | Action refusée | 6 |
| 7 | **Utilisation incorrecte** (arguments) | — |
| 8 | Redémarrage requis | — |

**Scripts RMM** : un test `if %ERRORLEVEL% == 4` qui détectait une erreur d'arguments doit devenir `== 7`.
Pendant cette version, l'option **`--legacy-exit-codes`** rétablit l'ancienne correspondance (7 → 4, 8 → 0).
Elle sera retirée en 2.1.

## Autres changements

- Suite **Casse = dépannage** : Presse, Trame, Mire, plus Jalon, Tamis, Rodage et Loupe (outils autonomes, livrés dans le bundle).
- **Feuillet** devient un produit autonome (dépôt `feuillet`, releases séparées) ; il reste lançable depuis la console s'il est présent.
- Interface machine `suite info --json` / `suite run` pour Presse, Trame et Mire (pilotage par les consoles, `result.json` v2).
- Données à côté de l'exe : `<outil>-data\` (journal, sauvegardes, cache WebView2) au lieu de `%LOCALAPPDATA%\Casse\`.
- Console `casse.exe` reconstruite sur le moteur commun des suites (édition Dépannage) : bilans en un clic
  (Bilan poste de travail, Poste lent / instable, Réseau, Impression, Matériel / stabilité), suivi en direct, dossier
  d'intervention (synthèse HTML/PDF, ticket, rapports, journal chaîné), intégrité des outils par `outils\manifest.json`.
  **Changements visibles** : `casse.exe bilan --out …` devient `casse.exe run --profile bilan-poste-travail --target local` ;
  les outils sont livrés dans `outils\<arch>\` (bundle `casse-suite`) ; le distant est désactivé par défaut ; Feuillet
  s'ouvre depuis l'onglet Outils (section « Hors bilan ») ou `casse.exe launch feuillet`.
- Presse : pilotes d'impression complétés par la collecte de Relevé (signature) ; nouveau constat « pilote non signé ».
- Mire : journaux d'événements lus par le lecteur commun des suites.
