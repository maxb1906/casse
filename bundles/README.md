# Bundle de la suite Casse

`casse.json` décrit le bundle portable (console `casse.exe`, outils dans `outils\<arch>\`, `manifest.json`) pour l'outil `bundle` du socle :

```sh
go run github.com/maxb1906/socle/v2/console/cmd/bundle -lock bundles/casse.json -version 2.1.0 -out bundle
```

Les outils sont construits depuis les dépôts voisins de l'espace de travail (`dir`). Presse, Trame et Mire sont produits par la construction de la console (`make windows`). Les nouveaux outils des pistes (diapason, plumier, poincon…, noms provisoires) vivent dans `../../nouveaux/` tant que leurs dépôts ne sont pas créés : passer alors à `repo` + `ref`.
