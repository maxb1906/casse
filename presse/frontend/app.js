/* Presse — interface graphique. Toute la logique est côté Go ; cette page
 * affiche les rapports et déclenche les actions (confirmées via safety). */
(function () {
  "use strict";
  const C = window.Casse, el = C.el, t = C.t;
  let tabs;
  const state = { target: "" };

  /* Appel + rendu : toute erreur (backend ou rendu) est affichée, jamais avalée. */
  async function run(out, promise, render) {
    let res;
    try { res = await C.busy(out, promise); } catch (_) { return; }
    try { render(res); } catch (e) { console.error(e); out.replaceChildren(C.errorBox(e)); }
  }

  function snmpFields() {
    const f = {
      communities: el("input", { class: "cx-in", value: "public", size: 16 }),
      version: el("select", { class: "cx-in" }, ["2c", "1", "3"].map((v) => el("option", { value: v }, "SNMP v" + v))),
      user: el("input", { class: "cx-in", size: 12 }), auth: el("select", { class: "cx-in" }, ["SHA", "SHA256", "SHA512", "MD5"].map((v) => el("option", null, v))),
      authPass: el("input", { class: "cx-in", type: "password", size: 12 }), priv: el("select", { class: "cx-in" }, ["AES", "AES256", "DES"].map((v) => el("option", null, v))),
      privPass: el("input", { class: "cx-in", type: "password", size: 12 }),
    };
    const v3 = el("div", { class: "cx-row", hidden: true },
      el("label", { class: "cx-lbl" }, t("presse.ui.v3user"), f.user), el("label", { class: "cx-lbl" }, "Auth", f.auth),
      el("label", { class: "cx-lbl" }, t("presse.ui.password"), f.authPass), el("label", { class: "cx-lbl" }, "Priv", f.priv),
      el("label", { class: "cx-lbl" }, t("presse.ui.password"), f.privPass));
    f.version.addEventListener("change", () => { v3.hidden = f.version.value !== "3"; });
    f.node = el("div", null, el("div", { class: "cx-row" }, el("label", { class: "cx-lbl" }, t("presse.ui.communities"), f.communities),
      el("label", { class: "cx-lbl" }, t("presse.ui.version"), f.version)), v3);
    f.value = () => ({ communities: f.communities.value, version: f.version.value, v3_user: f.user.value, v3_auth: f.auth.value,
      v3_auth_pass: f.authPass.value, v3_priv: f.priv.value, v3_priv_pass: f.privPass.value });
    return f;
  }

  function progressBar() {
    const bar = el("div", { class: "cx-gauge", style: { width: "260px" } }, el("i", { style: { width: "0%" } }));
    const lbl = el("span", { class: "cx-mono cx-mut" });
    const node = el("div", { class: "cx-row", hidden: true }, bar, lbl);
    C.on("presse:progress", (p) => {
      node.hidden = false;
      bar.firstChild.style.width = (p.total ? Math.round((p.done * 100) / p.total) : 0) + "%";
      lbl.textContent = p.stage.toUpperCase() + " " + p.done + "/" + p.total;
    });
    return node;
  }

  /* ---------- Ce poste ---------- */
  function renderLocal(sec) {
    const probe = el("input", { type: "checkbox", checked: true });
    const out = el("div");
    const go = () => run(out, C.call("local", { probe: probe.checked }), (res) => showLocal(out, res));
    sec.append(el("div", { class: "cx-panel" }, el("h2", null, t("presse.ui.local.title")), el("p", { class: "cx-mut" }, t("presse.ui.local.help")),
      el("div", { class: "cx-row" }, el("button", { class: "cx-btn pri", onclick: go }, t("app.run")),
        el("label", null, probe, " ", t("presse.ui.local.probe")))), out);
  }

  function repairBar(after) {
    const act = async (action, args) => {
      try {
        const r = await C.call("repair", { action, args: args || [] });
        if (r && r.accepted) C.toast(t("safety.done", r.done, r.failed)); else C.toast(t("safety.refused"));
        if (after) after();
      } catch (e) { C.toast(t("app.error") + " : " + e.message, 6000); }
    };
    return { act, node: el("div", { class: "cx-panel" }, el("h2", null, t("presse.ui.repairs")),
      el("p", { class: "cx-mut" }, t("presse.ui.repairs.help")),
      el("div", { class: "cx-row" },
        el("button", { class: "cx-btn danger", onclick: () => act("purge") }, t("presse.repair.purge")),
        el("button", { class: "cx-btn", onclick: () => act("restart") }, t("presse.repair.restart")),
        el("button", { class: "cx-btn", onclick: () => act("isolation") }, t("presse.repair.isolation")),
        el("button", { class: "cx-btn", onclick: () => act("enable-log") }, t("presse.repair.enablelog")))) };
  }

  function showLocal(out, res) {
    out.replaceChildren();
    const snap = res.snapshot || {};
    const rb = repairBar(() => {});
    const view = el("div");
    C.reportView(view, res.report);
    const queues = (snap.queues || []).map((q) => Object.assign({}, q, { st: (q.status_text || []).join(", ") }));
    const qt = C.table([
      { key: "name", label: t("presse.s.queue"), render: (q) => (q.default ? "★ " : "") + q.name },
      { key: "driver", label: t("presse.s.driver") }, { key: "port", label: t("presse.s.port") },
      { key: "st", label: t("presse.s.status") }, { key: "jobs", label: t("presse.s.jobs") },
      { key: "_", label: "", render: (q) => q.network ? "" : el("button", { class: "cx-btn", onclick: (e) => { e.stopPropagation(); rb.act("delete-queue", [q.name]); } }, t("presse.ui.delete")) },
    ], queues, { filter: queues.length > 10 });
    const jobs = (snap.jobs || []);
    const jt = C.table([{ key: "printer", label: t("presse.s.queue") }, { key: "document", label: t("presse.s.document") }, { key: "user", label: t("presse.s.user") },
      { key: "st", label: t("presse.s.status"), render: (j) => (j.status_text || []).join(", ") },
      { key: "_", label: "", render: (j) => el("button", { class: "cx-btn", onclick: () => rb.act("cancel-job", [j.printer, String(j.id)]) }, t("app.cancel")) }], jobs);
    const ports = (snap.ports || []).filter((p) => p.kind === "tcp" || p.kind === "wsd");
    const used = new Set((snap.queues || []).map((q) => (q.port || "").toLowerCase()));
    const pt = C.table([{ key: "name", label: t("presse.s.port") }, { key: "kind", label: t("presse.s.type") }, { key: "host", label: t("presse.s.host") },
      { key: "r", label: t("presse.s.reachable"), render: (p) => p.reachable === undefined || p.reachable === null ? "" : (p.reachable ? "✔" : "✘") },
      { key: "_", label: "", render: (p) => used.has(p.name.toLowerCase()) ? "" : el("button", { class: "cx-btn", onclick: () => rb.act("delete-port", [p.name]) }, t("presse.ui.delete")) }], ports);
    out.append(rb.node, el("div", { class: "cx-panel" }, el("h2", null, t("presse.s.queue")), qt),
      jobs.length ? el("div", { class: "cx-panel" }, el("h2", null, t("presse.s.jobs")), jt) : null,
      el("div", { class: "cx-panel" }, el("h2", null, t("presse.s.ports")), pt), view);
  }

  /* ---------- Imprimante ---------- */
  function renderPrinter(sec) {
    const target = el("input", { class: "cx-in cx-grow", placeholder: "10.1.2.30, imprimante.local, ipp://…", value: state.target });
    const snmp = snmpFields();
    const defaults = el("input", { type: "checkbox" });
    const nopjl = el("input", { type: "checkbox" });
    const lbl = el("select", { class: "cx-in" }, ["auto", "zpl", "epl", "off"].map((v) => el("option", { value: v }, t("presse.ui.label." + v))));
    const out = el("div");
    const lang = el("select", { class: "cx-in" }, ["auto", "ps", "pclxl", "pcl5", "text", "zpl", "epl"].map((v) => el("option", { value: v }, v === "auto" ? t("presse.ui.auto") : v === "zpl" || v === "epl" ? t("presse.lang." + v) : v.toUpperCase())));
    const via = el("select", { class: "cx-in" }, [["9100", "RAW 9100"], ["ipp", "IPP"], ["lpd", "LPD"]].map(([v, l]) => el("option", { value: v }, l)));
    const queue = el("input", { class: "cx-in", value: "lp", size: 8 });
    const go = () => {
      state.target = target.value.trim();
      return run(out, C.call("probe", Object.assign({ target: state.target, check_defaults: defaults.checked, no_pjl: nopjl.checked, label: lbl.value }, snmp.value())), (r) => C.reportView(out, r));
    };
    target.addEventListener("keydown", (e) => { if (e.key === "Enter") go(); });
    sec.append(el("div", { class: "cx-panel" }, el("h2", null, t("presse.ui.printer.title")),
      el("div", { class: "cx-row" }, target, el("button", { class: "cx-btn pri", onclick: go }, t("app.run"))),
      el("details", null, el("summary", { class: "cx-mut" }, t("presse.ui.options")), snmp.node,
        el("div", { class: "cx-row" }, el("label", null, defaults, " ", t("presse.ui.checkdefaults")), el("label", null, nopjl, " ", t("presse.ui.nopjl")),
          el("label", { class: "cx-lbl" }, t("presse.ui.label"), lbl)))),
      el("div", { class: "cx-panel" }, el("h2", null, t("presse.testpage.plan")), el("p", { class: "cx-mut" }, t("presse.ui.testpage.help")),
        el("div", { class: "cx-row" }, el("label", { class: "cx-lbl" }, t("presse.ui.language"), lang), el("label", { class: "cx-lbl" }, t("presse.ui.via"), via),
          el("label", { class: "cx-lbl" }, t("presse.ui.lpdqueue"), queue),
          el("button", { class: "cx-btn", onclick: async () => {
            if (!target.value.trim()) { C.toast(t("presse.err.target")); return; }
            try {
              const r = await C.call("testpage", { target: target.value.trim(), language: lang.value, via: via.value, queue: queue.value });
              C.toast(r && r.accepted ? (r.failed ? t("presse.repair.failed") : t("presse.ui.testpage.sent")) : t("safety.refused"), 5000);
            } catch (e) { C.toast(t("app.error") + " : " + e.message, 6000); }
          } }, t("presse.ui.testpage.print")))), out);
    sec.focusTarget = (ip) => { target.value = ip; go(); };
  }

  /* ---------- Réseau ---------- */
  function renderNetwork(sec) {
    const targets = el("input", { class: "cx-in cx-grow", placeholder: "10.1.2.0/24" });
    const discreet = el("input", { type: "checkbox" }), mdns = el("input", { type: "checkbox", checked: true }), wsd = el("input", { type: "checkbox", checked: true });
    const sugg = el("div", { class: "cx-row cx-mut" });
    const snmp = snmpFields();
    const out = el("div");
    C.call("subnets").then((s) => (s || []).forEach((n) => sugg.append(el("button", { class: "cx-btn", onclick: () => { targets.value = n.cidr; } }, n.cidr + " (" + n.interface + ")"))));
    const prog = progressBar();
    const go = () => {
      if (!targets.value.trim()) { C.toast(t("presse.ui.range.required")); return; }
      return run(out, C.call("scan", Object.assign({ targets: targets.value, discreet: discreet.checked, mdns: mdns.checked, wsd: wsd.checked }, snmp.value())), (r) => {
        out.replaceChildren(el("div", { class: "cx-panel" }, el("div", { class: "cx-row" }, el("h2", { class: "cx-grow" }, t("presse.s.discovery", r.devices ? r.devices.length : 0)), C.reportBar(() => r.report)),
          C.table([{ key: "ip", label: t("presse.s.ip"), sort: (d) => d.ip.split(".").map((x) => x.padStart(3, "0")).join(".") },
            { key: "vendor", label: t("presse.fleet.col.vendor") }, { key: "model", label: t("presse.fleet.col.model") }, { key: "serial", label: t("presse.fleet.col.serial") },
            { key: "location", label: t("presse.fleet.col.location") }, { key: "sources", label: t("presse.s.sources"), render: (d) => (d.sources || []).join(", ") }],
          r.devices || [], { filter: true, rowClick: (d) => { tabs.show("printer"); document.querySelector('section[data-tab="printer"]').focusTarget(d.ip); } })));
      });
    };
    const fleetBtn = el("button", { class: "cx-btn", onclick: async () => {
      if (!targets.value.trim()) { C.toast(t("presse.ui.range.required")); return; }
      try {
        const r = await C.call("fleet", Object.assign({ targets: targets.value }, snmp.value()));
        if (r && r.path) C.toast(t("presse.fleet.written", r.rows.length, r.path), 6000);
      } catch (e) { C.toast(t("app.error") + " : " + e.message, 6000); }
    } }, t("presse.ui.fleet"));
    sec.append(el("div", { class: "cx-panel" }, el("h2", null, t("presse.ui.network.title")), el("p", { class: "cx-mut" }, t("presse.ui.network.help")), sugg,
      el("div", { class: "cx-row" }, targets, el("button", { class: "cx-btn pri", onclick: go }, t("app.run")), fleetBtn),
      el("div", { class: "cx-row" }, el("label", null, discreet, " ", t("presse.ui.discreet")), el("label", null, mdns, " mDNS"), el("label", null, wsd, " WS-Discovery")),
      el("details", null, el("summary", { class: "cx-mut" }, t("presse.ui.options")), snmp.node), prog), out);
  }

  /* ---------- Serveur d'impression ---------- */
  function renderServer(sec) {
    const server = el("input", { class: "cx-in cx-grow", placeholder: "\\\\srv-print01" });
    const out = el("div");
    const go = () => run(out, C.call("spooler", { server: server.value.trim() }), (r) => C.reportView(out, r.report));
    sec.append(el("div", { class: "cx-panel" }, el("h2", null, t("presse.ui.server.title")), el("p", { class: "cx-mut" }, t("presse.ui.server.help")),
      el("div", { class: "cx-row" }, server, el("button", { class: "cx-btn pri", onclick: go }, t("app.run")),
        el("button", { class: "cx-btn", onclick: () => run(out, C.call("server-audit", { server: server.value.trim() }), (r) => C.reportView(out, r.report)) }, t("presse.ui.serveraudit")))), out);
  }

  /* ---------- Scan vers ---------- */
  function renderScanTo(sec) {
    const smbHost = el("input", { class: "cx-in", placeholder: "PC-ACCUEIL / 10.1.2.40" });
    const smtpHost = el("input", { class: "cx-in", placeholder: "relais.hopital.local" });
    const smtpPort = el("select", { class: "cx-in" }, ["25", "587", "465"].map((p) => el("option", null, p)));
    const out = el("div");
    const go = (kind, host, port) => {
      if (!host) return;
      return run(out, C.call("scanto", { kind, host, port }), (r) => C.reportView(out, r));
    };
    sec.append(el("div", { class: "cx-panel" }, el("h2", null, t("presse.ui.smb.title")), el("p", { class: "cx-mut" }, t("presse.ui.smb.help")),
      el("div", { class: "cx-row" }, smbHost, el("button", { class: "cx-btn pri", onclick: () => go("smb", smbHost.value.trim(), 0) }, t("app.run")))),
    el("div", { class: "cx-panel" }, el("h2", null, t("presse.ui.smtp.title")), el("p", { class: "cx-mut" }, t("presse.ui.smtp.help")),
      el("div", { class: "cx-row" }, smtpHost, smtpPort, el("button", { class: "cx-btn pri", onclick: () => go("smtp", smtpHost.value.trim(), parseInt(smtpPort.value, 10)) }, t("app.run")))), out);
  }

  function build() {
    tabs = C.tabs(document.getElementById("tabs"), document.getElementById("main"), [
      { id: "local", label: t("presse.ui.tab.local"), render: renderLocal },
      { id: "printer", label: t("presse.ui.tab.printer"), render: renderPrinter },
      { id: "network", label: t("presse.ui.tab.network"), render: renderNetwork },
      { id: "server", label: t("presse.ui.tab.server"), render: renderServer },
      { id: "scanto", label: t("presse.ui.tab.scanto"), render: renderScanTo },
    ]);
  }

  C.init({ letter: "P", onLang: build }).then(build).catch((e) => { document.body.append(C.errorBox(e)); });
})();
