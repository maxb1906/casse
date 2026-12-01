/* Mire — interface graphique. */
(function () {
  "use strict";
  const C = window.Casse, el = C.el, t = C.t;
  let state = null;

  async function run(out, promise, render) {
    let res;
    try { res = await C.busy(out, promise); } catch (_) { return; }
    try { render(res); } catch (e) { console.error(e); out.replaceChildren(C.errorBox(e)); }
  }

  function monitorCard(m) {
    const e = m.edid;
    const native = e && (e.timings || []).find((x) => x.preferred);
    return el("div", { class: "cx-panel", style: { minWidth: "260px", flex: "1" } },
      el("h2", null, (e && e.name) || m.friendly_name || m.gdi_name),
      C.kv([[t("mire.s.gdi"), m.gdi_name], [t("mire.s.connector"), t("mire.conn." + m.connector)],
        [t("mire.s.current"), m.width + "x" + m.height + " @ " + (m.refresh_hz || 0).toFixed(2) + " Hz"],
        [t("mire.s.native"), native ? native.h_active + "x" + native.v_active + " @ " + native.refresh_hz.toFixed(2) + " Hz" : ""],
        [t("mire.s.scale"), m.scale_percent ? m.scale_percent + " %" : ""],
        ["HDR", m.hdr_supported ? (m.hdr_enabled ? "✔" : t("app.no")) : ""],
        [t("mire.s.manufacturer"), e ? e.manufacturer : ""], [t("mire.s.made"), e ? (e.week ? e.week + "/" : "") + e.year : ""]]));
  }

  function renderScreens(sec) {
    const out = el("div");
    const go = () => run(out, C.call("screens"), (r) => {
      state = r.state;
      const v = el("div");
      C.reportView(v, r.report);
      out.replaceChildren(el("div", { class: "cx-row", style: { alignItems: "stretch" } }, (r.state.monitors || []).map(monitorCard)), v);
    });
    sec.append(el("div", { class: "cx-panel" }, el("h2", null, t("mire.report.screens")), el("button", { class: "cx-btn pri", onclick: go }, t("app.run"))), out);
    go();
  }

  function renderPatterns(sec) {
    const labels = {};
    Patterns.list.forEach((p) => { labels[p.id] = t("mire.pattern." + p.id); });
    labels._help = t("mire.ui.patternkeys");
    const target = el("select", { class: "cx-in" }, el("option", { value: "" }, t("mire.ui.thisscreen")));
    const fill = () => {
      target.replaceChildren(el("option", { value: "" }, t("mire.ui.thisscreen")));
      ((state && state.monitors) || []).forEach((m, i) => target.append(el("option", { value: i }, (m.edid && m.edid.name || m.gdi_name) + " — " + m.width + "x" + m.height)));
    };
    if (!state) C.call("screens").then((r) => { state = r.state; fill(); }).catch(() => {}); else fill();
    const measured = el("p", { class: "cx-mono" });
    const launch = async (idx) => {
      const m = target.value !== "" ? state.monitors[parseInt(target.value, 10)] : null;
      if (m) { try { await C.call("window.move", { X: m.pos_x, Y: m.pos_y, W: m.width, H: m.height }); } catch (e) { C.toast(e.message, 4000); } }
      Patterns.run(Patterns.list, idx, labels, (hz) => { if (hz) measured.textContent = t("mire.ui.measured", hz.toFixed(2)); });
    };
    sec.append(el("div", { class: "cx-panel" }, el("h2", null, t("mire.ui.patterns")), el("p", { class: "cx-mut" }, t("mire.ui.patterns.help")),
      el("div", { class: "cx-row" }, el("label", { class: "cx-lbl" }, t("mire.ui.screen"), target)),
      el("div", { class: "cx-row", style: { marginTop: "10px" } }, Patterns.list.map((p, i) => el("button", { class: "cx-btn", onclick: () => launch(i) }, labels[p.id]))),
      measured,
      el("ul", { class: "cx-mut" }, ["black", "uniformity", "gradients", "sharpness", "geometry", "frames"].map((k) => el("li", null, el("b", null, labels[k]), " — ", t("mire.pattern." + k + ".help"))))));
  }

  function renderEDID(sec) {
    const ta = el("textarea", { class: "cx-in cx-mono", rows: 10, style: { width: "100%" }, placeholder: "00 ff ff ff ff ff ff 00 …" });
    const out = el("div");
    const decode = () => run(out, C.call("edid.decode", { text: ta.value }), (r) => C.reportView(out, r));
    const file = el("input", { type: "file", accept: ".bin,.dat,.txt,.hex", onchange: async (e) => {
      const f = e.target.files[0];
      if (!f) return;
      const buf = new Uint8Array(await f.arrayBuffer());
      const isBin = buf.length >= 8 && buf[0] === 0 && buf[1] === 0xff;
      ta.value = isBin ? Array.from(buf).map((b) => b.toString(16).padStart(2, "0")).join(" ") : new TextDecoder().decode(buf);
      decode();
    } });
    sec.append(el("div", { class: "cx-panel" }, el("h2", null, t("mire.cmd.edid")), el("p", { class: "cx-mut" }, t("mire.ui.edid.help")),
      file, ta, el("button", { class: "cx-btn pri", onclick: decode }, t("mire.ui.decode"))), out);
  }

  function build() {
    C.tabs(document.getElementById("tabs"), document.getElementById("main"), [
      { id: "screens", label: t("mire.ui.tab.screens"), render: renderScreens },
      { id: "patterns", label: t("mire.ui.tab.patterns"), render: renderPatterns },
      { id: "edid", label: "EDID", render: renderEDID },
    ]);
  }
  C.init({ letter: "M", onLang: build }).then(build).catch((e) => document.body.append(C.errorBox(e)));
})();
