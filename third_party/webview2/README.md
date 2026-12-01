# third_party/webview2

Fork allégé de [github.com/wailsapp/go-webview2](https://github.com/wailsapp/go-webview2) v1.0.22 (licence MIT,
voir `LICENSE`), lui-même dérivé de jchv/go-webview2.

Modifications pour Feuillet (aucune pile réseau autorisée, cadrage §5.4) :

- `pkg/edge/ICoreWebView2WebResourceResponse.go` : `net/http.StatusText` remplacé par une fonction locale ;
- chemins d'import réécrits vers `suites/third_party/webview2` ;
- fichiers de test supprimés.

Le reste est inchangé. Utilisé uniquement par `shared/app/edgegui`.
