/* Trame — interface graphique. */
(function () {
  "use strict";
  const C = window.Casse, el = C.el, t = C.t;

  async function run(out, promise, render) {
    let res;
    try { res = await C.busy(out, promise); } catch (_) { return; }
    try { render(res); } catch (e) { console.error(e); out.replaceChildren(C.errorBox(e)); }
  }

  /* ---------- USB ---------- */
  function treeView(tree) {
    const node = (n) => {
      if (n.kind === "port" && n.connection_status === 0) return null;
      const label = n.kind === "port" ? "⚠ " + (n.name || "") : (n.name || n.product || n.product_name || n.kind);
      const meta = [];
      if (n.device) meta.push("VID_" + n.device.vid.toString(16).padStart(4, "0").toUpperCase() + "&PID_" + n.device.pid.toString(16).padStart(4, "0").toUpperCase());
      if (n.speed >= 0 && n.kind !== "controller" && n.kind !== "roothub") meta.push(["1.5 Mb/s", "12 Mb/s", "480 Mb/s", "5 Gb/s", "10+ Gb/s"][n.speed]);
      if (n.com_port) meta.push(n.com_port);
      const bad = n.problem || (n.connection_status > 1);
      const kids = (n.children || []).map(node).filter(Boolean);
      return el("li", null, el("span", { class: n.kind === "controller" ? "" : "" },
        n.port ? el("span", { class: "cx-mut cx-mono" }, "[" + n.port + "] ") : null,
        bad ? el("span", { class: "cx-badge problem" }, n.problem ? "code " + n.problem : t("app.error")) : null, " ", label, " ",
        el("span", { class: "cx-mut cx-mono" }, meta.join(" · "))), kids.length ? el("ul", null, kids) : null);
    };
    return el("div", { class: "cx-tree cx-panel" }, el("h2", null, t("trame.s.tree")), el("ul", null, (tree.controllers || []).map(node).filter(Boolean)));
  }

  function renderUSB(sec) {
    const out = el("div");
    const go = () => run(out, C.call("usb"), (r) => { const v = el("div"); C.reportView(v, r.report); out.replaceChildren(treeView(r.tree), v); });
    sec.append(el("div", { class: "cx-panel" }, el("h2", null, t("trame.report.usb")), el("button", { class: "cx-btn pri", onclick: go }, t("app.run"))), out);
    go();
  }

  /* ---------- Ports COM ---------- */
  function renderCOM(sec) {
    const out = el("div");
    const holders = el("input", { type: "checkbox" });
    const go = () => run(out, C.call("com", { holders: holders.checked }), (r) => {
      const phantoms = (r.state && r.state.phantoms) || [];
      const chosen = new Set();
      const orphans = el("input", { type: "checkbox", checked: true });
      const rp = el("input", { type: "checkbox", checked: true });
      const tbl = C.table([{ key: "_", label: "", render: (p) => el("input", { type: "checkbox", onchange: (e) => { if (e.target.checked) chosen.add(p.instance_id); else chosen.delete(p.instance_id); } }) },
        { key: "name", label: t("trame.s.device") }, { key: "class", label: t("trame.s.class") }, { key: "port_name", label: "COM" }, { key: "instance_id", label: t("trame.s.instance") }], phantoms, { filter: phantoms.length > 10 });
      const clean = el("div", { class: "cx-panel" }, el("h2", null, t("trame.comdb.clean")), tbl,
        el("div", { class: "cx-row" }, el("label", null, orphans, " ", t("trame.ui.freeorphans")), el("label", null, rp, " ", t("trame.comdb.restorepoint")),
          el("button", { class: "cx-btn danger", onclick: async () => {
            try {
              const res = await C.call("com.clean", { remove: [...chosen], free_orphans: orphans.checked, restore_point: rp.checked });
              C.toast(res && res.accepted ? t("safety.done", res.done, res.failed) : t("safety.refused"), 5000);
              go();
            } catch (e) { C.toast(t("app.error") + " : " + e.message, 6000); }
          } }, t("trame.comdb.clean") + "…")));
      const v = el("div");
      C.reportView(v, r.report);
      out.replaceChildren(v, clean);
    });
    sec.append(el("div", { class: "cx-panel" }, el("h2", null, t("trame.report.com")),
      el("div", { class: "cx-row" }, el("button", { class: "cx-btn pri", onclick: go }, t("app.run")), el("label", null, holders, " ", t("trame.ui.holders")))), out);
  }

  /* ---------- Console série ---------- */
  function renderSerial(sec) {
    const port = el("select", { class: "cx-in" });
    const profile = el("select", { class: "cx-in" }, el("option", { value: "" }, t("trame.ui.manual")));
    const baud = el("select", { class: "cx-in" }, [300, 1200, 2400, 4800, 9600, 19200, 38400, 57600, 115200, 230400].map((b) => el("option", { value: b, selected: b === 9600 }, String(b))));
    const data = el("select", { class: "cx-in" }, [8, 7, 6, 5].map((b) => el("option", null, String(b))));
    const parity = el("select", { class: "cx-in" }, [["N", "N"], ["E", "E (paire)"], ["O", "O (impaire)"], ["M", "M"], ["S", "S"]].map(([v, l]) => el("option", { value: v }, l)));
    const stop = el("select", { class: "cx-in" }, ["1", "1.5", "2"].map((b) => el("option", null, b)));
    const flow = el("select", { class: "cx-in" }, ["none", "rtscts", "xonxoff", "dtrdsr"].map((b) => el("option", null, b)));
    const record = el("input", { type: "checkbox" });
    const hex = el("input", { type: "checkbox" });
    const log = el("div", { class: "cx-log", role: "log" });
    const weight = el("div", { class: "cx-mono", style: { fontSize: "28px" } });
    const input = el("input", { class: "cx-in cx-grow", placeholder: "SI\\r\\n" });
    const lines = el("div", { class: "cx-row cx-mono" });
    const status = el("span", { class: "cx-mut" });
    let profiles = [];
    let open = false, readOnly = false;
    const cfg = () => ({ port: port.value, baud: parseInt(baud.value, 10), data_bits: parseInt(data.value, 10), parity: parity.value, stop_bits: parseFloat(stop.value), flow: flow.value });
    const append = (ch) => {
      const line = el("div", { class: ch.dir === "tx" ? "cx-mut" : "" }, new Date(ch.time).toLocaleTimeString() + "." + String(new Date(ch.time).getMilliseconds()).padStart(3, "0") + " " + ch.dir.toUpperCase() + "  " + (hex.checked ? ch.hex + "   " : "") + ch.text);
      log.append(line);
      while (log.childNodes.length > 2000) log.firstChild.remove();
      log.scrollTop = log.scrollHeight;
    };
    C.on("trame:serial", (ev) => { append(ev.chunk); if (ev.weight) weight.textContent = (ev.weight.value || ev.weight.status) + " " + (ev.weight.unit || "") + (ev.weight.stable ? " ✔" : " …"); });
    const refreshLines = async (change) => {
      try {
        const l = await C.call("serial.lines", change || {});
        const led = (n, on, known) => el("span", { class: "cx-badge " + (!known ? "mut" : on ? "ok" : "mut") }, n);
        lines.replaceChildren(
          el("button", { class: "cx-btn", onclick: () => refreshLines({ dtr: !l.dtr }) }, "DTR " + (l.dtr ? "ON" : "OFF")),
          el("button", { class: "cx-btn", onclick: () => refreshLines({ rts: !l.rts }) }, "RTS " + (l.rts ? "ON" : "OFF")),
          led("CTS", l.cts, l.known), led("DSR", l.dsr, l.known), led("DCD", l.dcd, l.known), led("RI", l.ri, l.known));
      } catch (_) { lines.replaceChildren(); }
    };
    let linesTimer = null;
    const openBtn = el("button", { class: "cx-btn pri", onclick: async () => {
      try {
        if (open) {
          await C.call("serial.close"); open = false; openBtn.textContent = t("trame.ui.open"); status.textContent = ""; clearInterval(linesTimer); lines.replaceChildren(); return;
        }
        const r = await C.call("serial.open", Object.assign(cfg(), { profile: profile.value, record: record.checked }));
        open = true; readOnly = r.read_only; openBtn.textContent = t("app.close");
        status.textContent = r.config.port + " — " + r.config.baud + " " + r.config.data_bits + r.config.parity + r.config.stop_bits + (r.record ? " — " + r.record : "") + (readOnly ? " — " + t("trame.serial.readonly") : "");
        if (r.probe) input.value = r.probe.replace(/\r/g, "\\r").replace(/\n/g, "\\n");
        refreshLines(); linesTimer = setInterval(refreshLines, 1000);
      } catch (e) { C.toast(e.message, 6000); }
    } }, t("trame.ui.open"));
    const send = async () => { try { await C.call("serial.send", { text: input.value }); } catch (e) { C.toast(e.message, 5000); } };
    input.addEventListener("keydown", (e) => { if (e.key === "Enter") send(); });
    profile.addEventListener("change", () => {
      const p = profiles.find((x) => x.id === profile.value);
      if (!p) return;
      baud.value = p.config.baud; data.value = p.config.data_bits; parity.value = p.config.parity; stop.value = String(p.config.stop_bits); flow.value = p.config.flow;
    });
    C.call("serial.ports").then((r) => {
      port.replaceChildren(...(r.ports || []).map((p) => el("option", null, p)));
      if (!(r.ports || []).length) port.append(el("option", { value: "" }, t("app.none")));
      profiles = r.profiles || [];
      profiles.forEach((p) => profile.append(el("option", { value: p.id }, t(p.key))));
    }).catch(() => {});
    const out = el("div");
    sec.append(el("div", { class: "cx-panel" }, el("h2", null, t("trame.cmd.serial")),
      el("div", { class: "cx-row" }, el("label", { class: "cx-lbl" }, "Port", port), el("label", { class: "cx-lbl" }, t("trame.ui.profile"), profile),
        el("label", { class: "cx-lbl" }, t("trame.s.baud"), baud), el("label", { class: "cx-lbl" }, t("trame.ui.data"), data), el("label", { class: "cx-lbl" }, t("trame.ui.parity"), parity),
        el("label", { class: "cx-lbl" }, "Stop", stop), el("label", { class: "cx-lbl" }, t("trame.ui.flow"), flow)),
      el("div", { class: "cx-row", style: { marginTop: "8px" } }, openBtn, el("label", null, record, " ", t("trame.ui.record")), el("label", null, hex, " HEX"), status),
      lines, weight, log,
      el("div", { class: "cx-row", style: { marginTop: "6px" } }, input, el("button", { class: "cx-btn", onclick: send }, t("trame.ui.send")),
        el("button", { class: "cx-btn", onclick: () => log.replaceChildren() }, t("trame.ui.clear")))),
    el("div", { class: "cx-panel" }, el("h2", null, t("trame.ui.tests")), el("p", { class: "cx-mut" }, t("trame.ui.tests.help")),
      el("div", { class: "cx-row" },
        el("button", { class: "cx-btn", onclick: () => run(out, C.call("serial.loopback", cfg()), (r) => C.reportView(out, r)) }, t("trame.cmd.loopback")),
        el("button", { class: "cx-btn", onclick: () => run(out, C.call("serial.autobaud", Object.assign(cfg(), { probe: input.value })), (r) => C.reportView(out, r)) }, t("trame.cmd.autobaud")))), out);
  }

  /* ---------- Moniteur ---------- */
  function renderMonitor(sec) {
    const log = el("div", { class: "cx-log" });
    const out = el("div");
    let running = false;
    C.on("trame:usb", (e) => {
      log.append(el("div", { style: { color: e.kind === "removed" ? "var(--problem)" : "var(--ok)" } },
        new Date(e.time).toLocaleTimeString() + "  " + t("trame.monitor." + e.kind).padEnd(12) + " " + e.device.name + "   " + e.device.instance_id));
      log.scrollTop = log.scrollHeight;
    });
    const btn = el("button", { class: "cx-btn pri", onclick: async () => {
      try {
        if (!running) {
          const r = await C.call("monitor.start"); running = true; btn.textContent = t("trame.ui.stop");
          log.append(el("div", { class: "cx-mut" }, t("trame.monitor.started")));
          (r.history || []).slice(0, 50).reverse().forEach((h) => log.append(el("div", { class: "cx-mut" }, new Date(h.time).toLocaleString() + "  PnP " + h.event_id + "  " + ((h.data && (h.data.DeviceInstanceId || h.data.DeviceInstanceID)) || ""))));
        } else {
          const r = await C.call("monitor.stop"); running = false; btn.textContent = t("trame.ui.start"); C.reportView(out, r);
        }
      } catch (e) { C.toast(e.message, 6000); }
    } }, t("trame.ui.start"));
    sec.append(el("div", { class: "cx-panel" }, el("h2", null, t("trame.cmd.monitor")), el("p", { class: "cx-mut" }, t("trame.ui.monitor.help")), btn, log), out);
  }

  /* ---------- Douchette ---------- */
  function renderScanner(sec) {
    const ref = el("input", { class: "cx-in", size: 24 });
    const code = el("div", { style: { background: "#fff", padding: "16px", display: "inline-block", borderRadius: "6px" } });
    const layout = el("p", { class: "cx-mut" });
    const zone = el("input", { class: "cx-in", style: { fontSize: "20px", width: "100%" }, placeholder: t("trame.ui.scanhere"), autocomplete: "off" });
    const out = el("div");
    const load = async () => {
      try {
        const r = await C.call("scanner.reference", { reference: ref.value });
        ref.value = r.reference;
        code.innerHTML = r.svg; // SVG généré côté Go à partir d'une chaîne ASCII validée
        code.append(el("div", { class: "cx-mono", style: { color: "#000", textAlign: "center" } }, r.reference));
        layout.textContent = t("trame.ui.pclayout", r.layout || r.klid || t("app.unknown"));
        zone.focus();
      } catch (e) { C.toast(e.message, 5000); }
    };
    const analyze = () => run(out, C.call("scanner.analyze", { reference: ref.value, received: zone.value }), (r) => { C.reportView(out, r); zone.value = ""; zone.focus(); });
    zone.addEventListener("keydown", (e) => { if (e.key === "Enter") { e.preventDefault(); analyze(); } });
    sec.append(el("div", { class: "cx-panel" }, el("h2", null, t("trame.cmd.scanner")), el("p", { class: "cx-mut" }, t("trame.ui.scanner.help")),
      el("div", { class: "cx-row" }, el("label", { class: "cx-lbl" }, t("trame.ui.reference"), ref), el("button", { class: "cx-btn", onclick: load }, t("app.refresh"))),
      code, layout, zone, el("button", { class: "cx-btn pri", onclick: analyze }, t("trame.ui.analyze"))), out);
    load();
  }

  function build() {
    C.tabs(document.getElementById("tabs"), document.getElementById("main"), [
      { id: "usb", label: "USB", render: renderUSB },
      { id: "com", label: t("trame.ui.tab.com"), render: renderCOM },
      { id: "serial", label: t("trame.ui.tab.serial"), render: renderSerial },
      { id: "monitor", label: t("trame.ui.tab.monitor"), render: renderMonitor },
      { id: "scanner", label: t("trame.ui.tab.scanner"), render: renderScanner },
    ]);
  }
  C.init({ letter: "T", onLang: build }).then(build).catch((e) => document.body.append(C.errorBox(e)));
})();
