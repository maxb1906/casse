/* Mires de test plein écran. Chaque mire dessine sur un canvas à la
 * résolution physique (devicePixelRatio) pour que 1 pixel dessiné = 1 pixel
 * de l'écran. */
(function (root) {
  "use strict";
  const P = {};
  function px(ctx) { return window.devicePixelRatio || 1; }

  P.list = [
    { id: "black", draw: (c, w, h) => fill(c, w, h, "#000") },
    { id: "white", draw: (c, w, h) => fill(c, w, h, "#fff") },
    { id: "red", draw: (c, w, h) => fill(c, w, h, "#f00") },
    { id: "green", draw: (c, w, h) => fill(c, w, h, "#0f0") },
    { id: "blue", draw: (c, w, h) => fill(c, w, h, "#00f") },
    { id: "uniformity", draw: uniformity },
    { id: "gradients", draw: gradients },
    { id: "sharpness", draw: sharpness },
    { id: "geometry", draw: geometry },
    { id: "frames", draw: null, animate: frames },
  ];

  function fill(c, w, h, col) { c.fillStyle = col; c.fillRect(0, 0, w, h); }

  function uniformity(c, w, h) {
    const levels = [64, 128, 192];
    const lv = levels[(P._u = ((P._u || 0) + 0) % 3)];
    fill(c, w, h, `rgb(${lv},${lv},${lv})`);
    c.strokeStyle = "rgba(0,0,0,.25)";
    for (let i = 1; i < 3; i++) { c.beginPath(); c.moveTo((w * i) / 3, 0); c.lineTo((w * i) / 3, h); c.moveTo(0, (h * i) / 3); c.lineTo(w, (h * i) / 3); c.stroke(); }
  }

  function gradients(c, w, h) {
    const rows = [[1, 0, 0], [0, 1, 0], [0, 0, 1], [1, 1, 1]];
    const rh = h / (rows.length * 2);
    rows.forEach((col, r) => {
      for (let x = 0; x < w; x++) {
        const v = Math.floor((x / (w - 1)) * 255);
        c.fillStyle = `rgb(${v * col[0]},${v * col[1]},${v * col[2]})`;
        c.fillRect(x, r * 2 * rh, 1, rh);
        const v64 = Math.floor(Math.floor((x / w) * 64) * (255 / 63));
        c.fillStyle = `rgb(${v64 * col[0]},${v64 * col[1]},${v64 * col[2]})`;
        c.fillRect(x, r * 2 * rh + rh, 1, rh);
      }
    });
  }

  function sharpness(c, w, h) {
    fill(c, w, h, "#fff");
    const q = Math.floor(w / 4);
    // 1 pixel : lignes verticales, horizontales, damier
    for (let x = 0; x < q; x += 2) { c.fillStyle = "#000"; c.fillRect(x, 0, 1, h / 2); }
    for (let y = 0; y < h / 2; y += 2) { c.fillStyle = "#000"; c.fillRect(q, y, q, 1); }
    for (let y = 0; y < h / 2; y++) for (let x = 2 * q + (y % 2); x < 3 * q; x += 2) c.fillRect(x, y, 1, 1);
    for (let x = 3 * q; x < w; x += 4) { c.fillRect(x, 0, 2, h / 2); }
    c.fillStyle = "#000";
    let y = h / 2 + 30;
    for (const s of [8, 9, 10, 11, 12, 14, 16, 20, 24]) {
      c.font = s + "px Segoe UI, sans-serif";
      c.fillText(s + " px — Le vif renard brun saute par-dessus le chien paresseux 0123456789 ilI1| O0", 20, y);
      y += s + 10;
    }
  }

  function geometry(c, w, h) {
    fill(c, w, h, "#000");
    c.strokeStyle = "#fff"; c.lineWidth = 1;
    const step = Math.round(Math.min(w, h) / 10);
    for (let x = 0.5; x < w; x += step) { c.beginPath(); c.moveTo(x, 0); c.lineTo(x, h); c.stroke(); }
    for (let y = 0.5; y < h; y += step) { c.beginPath(); c.moveTo(0, y); c.lineTo(w, y); c.stroke(); }
    c.beginPath(); c.arc(w / 2, h / 2, Math.min(w, h) * 0.45, 0, 2 * Math.PI); c.stroke();
    for (const [cx, cy] of [[step, step], [w - step, step], [step, h - step], [w - step, h - step]]) { c.beginPath(); c.arc(cx, cy, step * 0.8, 0, 2 * Math.PI); c.stroke(); }
    // Bords : 1 à 5 px de largeur (détection de surbalayage / overscan)
    const cols = ["#f00", "#0f0", "#00f", "#ff0", "#0ff"];
    cols.forEach((col, i) => { c.strokeStyle = col; c.strokeRect(i + 0.5, i + 0.5, w - 2 * i - 1, h - 2 * i - 1); });
    c.fillStyle = "#fff"; c.font = "16px monospace"; c.fillText(w + " x " + h + " px (dpr " + (window.devicePixelRatio || 1) + ")", w / 2 - 110, h / 2 + 6);
  }

  // Saut d'images : une case s'allume par image ; une photo à 1/10 s doit
  // montrer des cases consécutives sans trou. La fréquence réelle est mesurée.
  function frames(c, w, h, state) {
    const n = 60, cols = 15, rows = 4;
    const cw = w / cols, ch = (h * 0.6) / rows;
    state.frame = (state.frame || 0) + 1;
    const now = performance.now();
    state.times = (state.times || []).concat(now).slice(-121);
    fill(c, w, h, "#111");
    for (let i = 0; i < n; i++) {
      c.fillStyle = i === state.frame % n ? "#fff" : "#333";
      c.fillRect((i % cols) * cw + 2, Math.floor(i / cols) * ch + 2 + h * 0.2, cw - 4, ch - 4);
    }
    if (state.times.length > 10) {
      const t = state.times, hz = ((t.length - 1) * 1000) / (t[t.length - 1] - t[0]);
      let drops = 0;
      const per = (t[t.length - 1] - t[0]) / (t.length - 1);
      for (let i = 1; i < t.length; i++) if (t[i] - t[i - 1] > per * 1.5) drops++;
      c.fillStyle = "#fff"; c.font = "28px monospace";
      c.fillText(hz.toFixed(2) + " Hz — " + drops + " ⚠", 30, 50);
      state.hz = hz;
    }
  }

  P.run = function (list, startIdx, labels, onExit) {
    const ov = document.createElement("div");
    ov.style.cssText = "position:fixed;inset:0;z-index:100;background:#000;cursor:none";
    const cv = document.createElement("canvas");
    cv.style.cssText = "width:100%;height:100%;display:block";
    const help = document.createElement("div");
    help.style.cssText = "position:absolute;left:50%;bottom:24px;transform:translateX(-50%);background:rgba(0,0,0,.7);color:#fff;padding:8px 14px;border-radius:6px;font:14px Segoe UI,sans-serif";
    ov.append(cv, help);
    document.body.append(ov);
    let idx = startIdx || 0, raf = 0, state = {};
    const ctx = cv.getContext("2d");
    function draw() {
      cancelAnimationFrame(raf);
      const d = px();
      cv.width = Math.round(ov.clientWidth * d); cv.height = Math.round(ov.clientHeight * d);
      const p = list[idx];
      state = {};
      help.textContent = labels[p.id] + "  —  " + (labels._help || "← → · H · Esc");
      if (p.animate) {
        const loop = () => { p.animate(ctx, cv.width, cv.height, state); raf = requestAnimationFrame(loop); };
        loop();
      } else p.draw(ctx, cv.width, cv.height);
    }
    function key(e) {
      if (e.key === "Escape") { close(); return; }
      if (e.key === "ArrowRight" || e.key === " ") { idx = (idx + 1) % list.length; draw(); }
      if (e.key === "ArrowLeft") { idx = (idx + list.length - 1) % list.length; draw(); }
      if (e.key === "h" || e.key === "H") help.hidden = !help.hidden;
      if (list[idx].id === "uniformity" && (e.key === "ArrowUp" || e.key === "ArrowDown")) { P._u = ((P._u || 0) + 1) % 3; draw(); }
    }
    function close() {
      cancelAnimationFrame(raf);
      document.removeEventListener("keydown", key);
      window.removeEventListener("resize", draw);
      if (document.fullscreenElement) document.exitFullscreen().catch(() => {});
      ov.remove();
      if (onExit) onExit(state.hz);
    }
    ov.addEventListener("click", () => { idx = (idx + 1) % list.length; draw(); });
    document.addEventListener("keydown", key);
    window.addEventListener("resize", draw);
    if (ov.requestFullscreen) ov.requestFullscreen().then(draw).catch(draw); else draw();
    setTimeout(() => { help.hidden = true; }, 4000);
  };
  root.Patterns = P;
})(window);
