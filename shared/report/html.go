package report

import (
	_ "embed"
	"html/template"
	"io"
	"sort"
	"time"
)

//go:embed report.css
var reportCSS string

var htmlTpl = template.Must(template.New("r").Funcs(template.FuncMap{
	"L":    func(r *Report, k string) string { return label(r.Language, k) },
	"css":  func() template.CSS { return template.CSS(reportCSS) }, //nolint:gosec // CSS embarqué, constant
	"ts":   func(t time.Time) string { return t.Local().Format("2006-01-02 15:04:05") },
	"sevL": func(r *Report, s Severity) string { return label(r.Language, string(s)) },
	"keys": func(m map[string]string) []string {
		k := make([]string, 0, len(m))
		for x := range m {
			k = append(k, x)
		}
		sort.Strings(k)
		return k
	},
	"yn": func(r *Report, b bool) string {
		if b {
			return label(r.Language, "yes")
		}
		return label(r.Language, "no")
	},
}).Parse(`<!doctype html>
<html lang="{{.Language}}"><head><meta charset="utf-8">
<meta name="viewport" content="width=device-width,initial-scale=1">
<title>{{.Title}}</title><style>{{css}}</style></head>
<body><main>
{{template "report" .}}
<footer>{{L . "generated"}} {{.Suite}} / {{.Tool}} {{.ToolVersion}} — schema {{.SchemaVersion}}</footer>
</main></body></html>
{{define "report"}}
<header class="rh sev-{{.Worst}}">
 <h1>{{.Title}}</h1>
 <dl class="meta">
  <div><dt>{{L . "tool"}}</dt><dd>{{.Tool}} {{.ToolVersion}}</dd></div>
  <div><dt>{{L . "host"}}</dt><dd>{{.Host.Name}}</dd></div>
  <div><dt>{{L . "os"}}</dt><dd>{{.Host.OS}}</dd></div>
  {{if .Host.User}}<div><dt>{{L . "user"}}</dt><dd>{{.Host.User}}</dd></div>{{end}}
  <div><dt>{{L . "elevated"}}</dt><dd>{{yn . .Host.Elevated}}</dd></div>
  <div><dt>{{L . "started"}}</dt><dd>{{ts .StartedAt}}</dd></div>
  <div><dt>{{L . "finished"}}</dt><dd>{{ts .FinishedAt}}</dd></div>
 </dl>
</header>
<section><h2>{{L . "findings"}}</h2>
{{$r := .}}
{{if not .Findings}}<p>{{L . "none"}}</p>{{end}}
{{range .Findings}}
<article class="finding sev-{{.Severity}}">
 <h3><span class="badge sev-{{.Severity}}">{{sevL $r .Severity}}</span> {{.Title}}{{if .Subject}} <small>— {{.Subject}}</small>{{end}}</h3>
 {{if .Detail}}<p>{{.Detail}}</p>{{end}}
 {{if .Remediation}}<p class="rem"><b>{{L $r "remediation"}} :</b> {{.Remediation}}</p>{{end}}
 {{if .NeedsAdmin}}<p class="adm">⚠ {{L $r "needs_admin"}}</p>{{end}}
 {{if .Evidence}}<details><summary>{{L $r "evidence"}}</summary><table class="kv">{{$e := .Evidence}}{{range keys .Evidence}}<tr><th>{{.}}</th><td><code>{{index $e .}}</code></td></tr>{{end}}</table></details>{{end}}
 <div class="code">{{.Code}}{{if .Source}} · {{.Source}}{{end}}</div>
</article>
{{end}}
</section>
{{range .Sections}}{{template "section" .}}{{end}}
{{if .Limits}}<section class="limits"><h2>{{L . "limits"}}</h2><ul>{{range .Limits}}<li>{{.}}</li>{{end}}</ul></section>{{end}}
{{if .Actions}}<section><h2>{{L . "actions"}}</h2><table class="grid"><thead><tr><th>{{L . "time"}}</th><th>{{L . "action"}}</th><th>{{L . "phase"}}</th><th>{{L . "target"}}</th><th>{{L . "detail"}}</th></tr></thead><tbody>
{{range .Actions}}<tr class="ph-{{.Phase}}"><td>{{ts .Time}}</td><td>{{.Action}}</td><td>{{.Phase}}</td><td>{{.Target}}</td><td>{{.Detail}}{{if .Error}} <b>{{.Error}}</b>{{end}}{{range .Backups}}<br><code>{{.}}</code>{{end}}</td></tr>{{end}}
</tbody></table></section>{{end}}
{{if .Databases}}<section><h2>{{L . "databases"}}</h2><ul>{{range .Databases}}<li>{{.Name}} — {{.Version}}{{if .License}} ({{.License}}){{end}}</li>{{end}}</ul></section>{{end}}
{{range .Children}}<div class="child">{{template "report" .}}</div>{{end}}
{{end}}
{{define "section"}}<section id="{{.ID}}"><h2>{{.Title}}</h2>
{{if .Text}}<p class="pre">{{.Text}}</p>{{end}}
{{if .KV}}<table class="kv">{{range .KV}}<tr><th>{{index . 0}}</th><td>{{index . 1}}</td></tr>{{end}}</table>{{end}}
{{range .Tables}}<table class="grid"><thead><tr>{{range .Columns}}<th>{{.}}</th>{{end}}</tr></thead><tbody>{{range .Rows}}<tr>{{range .}}<td>{{.}}</td>{{end}}</tr>{{end}}</tbody></table>{{end}}
{{range .Children}}<div class="sub">{{template "section" .}}</div>{{end}}
</section>{{end}}`))

// WriteHTML produit un document HTML autonome (CSS intégré, aucun script,
// aucune ressource externe).
func (r *Report) WriteHTML(w io.Writer) error { return htmlTpl.Execute(w, r) }
