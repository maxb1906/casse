/* Console Casse — lanceur et bilan du poste. */
(function () {
  "use strict";
  const C = window.Casse, el = C.el, t = C.t;

  function renderTools(sec) {
    const out = el("div");
    sec.append(out);
    C.busy(out, C.call("tools")).then((r) => {
      const card = (s) => el("div", { class: "cx-panel co-card" },
        el("h3", null, s.name, s.version ? el("small", { class: "cx-mut" }, " " + s.version) : null),
        el("p", { class: "cx-mut" }, t("console.ui.tool." + s.id)),
        s.found ? el("button", { class: "cx-btn pri", onclick: () => C.call("launch", { id: s.id }).catch((e) => C.toast(e.message, 5000)) }, t("console.ui.launch"))
          : el("p", { class: "cx-err" }, t("console.ui.missing"), el("br"), el("span", { class: "cx-mono" }, s.path)));
      const section = (id) => [el("h2", null, t("console.ui.section." + id)),
        el("div", { class: "co-grid" }, r.tools.filter((s) => s.section === id).map(card))];
      out.replaceChildren(...section("diagnostic"), ...section("office"));
    }).catch((e) => out.replaceChildren(C.errorBox(e)));
  }

  function renderBilan(sec) {
    const steps = {};
    const stepList = el("ul", { class: "co-steps" }, ["presse", "trame", "mire"].map((id) => {
      steps[id] = el("span", { class: "cx-badge mut" }, t("console.ui.state.waiting"));
      return el("li", null, el("b", null, id[0].toUpperCase() + id.slice(1)), steps[id]);
    }));
    const out = el("div");
    let current = null;
    C.on("casse:progress", (p) => {
      const b = steps[p.tool];
      if (!b) return;
      b.className = "cx-badge " + (p.state === "done" ? (p.worst || "ok") : p.state === "failed" ? "critical" : "mut");
      b.textContent = p.state === "done" ? t("sev." + (p.worst || "ok")) + (p.secs ? " · " + p.secs + " s" : "") : t("console.ui.state." + p.state);
    });
    const save = async () => {
      if (!current) return;
      const dir = await C.call("dialog.folder", { title: t("console.ui.save") });
      if (!dir) return;
      try { const paths = await C.call("dossier.save", { report: current, dir }); C.toast(t("console.ui.saved", paths.join(", ")), 6000); }
      catch (e) { C.toast(e.message, 6000); }
    };
    const run = async () => {
      Object.values(steps).forEach((b) => { b.className = "cx-badge mut"; b.textContent = t("console.ui.state.waiting"); });
      let res;
      try { res = await C.busy(out, C.call("bilan")); } catch (e) { out.replaceChildren(C.errorBox(e)); return; }
      current = res.report;
      const ticket = el("textarea", { class: "cx-in co-ticket", readonly: true }, res.ticket);
      const main = el("div");
      C.reportView(main, res.report);
      const children = (res.report.children || []).map((ch) => {
        const v = el("div");
        C.reportView(v, ch);
        return el("details", { class: "cx-panel co-child", open: ch.findings.some((f) => ["critical", "problem", "warning"].includes(f.severity)) },
          el("summary", null, ch.title + " — ", C.sevBadge(worst(ch))), v);
      });
      out.replaceChildren(
        el("div", { class: "cx-panel" }, el("h2", null, t("console.ui.ticket")), ticket,
          el("div", { class: "cx-row" }, el("button", { class: "cx-btn pri", onclick: () => C.copy(res.ticket) }, t("console.ui.copy")),
            el("button", { class: "cx-btn", onclick: save }, t("console.ui.save")))),
        main, ...children);
    };
    sec.append(el("div", { class: "cx-panel" }, el("h2", null, t("console.ui.tab.bilan")), el("p", { class: "cx-mut" }, t("console.ui.bilan.help")),
      stepList, el("button", { class: "cx-btn pri", onclick: run }, t("console.ui.bilan.run"))), out);
  }

  function worst(r) {
    const rank = { ok: 0, info: 1, warning: 2, problem: 3, critical: 4 };
    return (r.findings || []).reduce((w, f) => (rank[f.severity] > rank[w] ? f.severity : w), "ok");
  }

  function build() {
    C.tabs(document.getElementById("tabs"), document.getElementById("main"), [
      { id: "tools", label: t("console.ui.tab.tools"), render: renderTools },
      { id: "bilan", label: t("console.ui.tab.bilan"), render: renderBilan },
    ]);
  }
  C.init({ letter: "C", onLang: build }).then(build).catch((e) => document.body.append(C.errorBox(e)));
})();
