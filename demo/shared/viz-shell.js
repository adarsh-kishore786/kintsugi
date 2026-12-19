// Shared interaction shell for the Kintsugi visualizations: live/snapshot
// badge, guided tour, evidence drawer, compare mode, speed, optional
// procedural audio, canvas ambient FX, accessibility, and keyboard controls.
(function () {
  const reduce = window.matchMedia && window.matchMedia("(prefers-reduced-motion: reduce)").matches;
  const NS = "http://www.w3.org/2000/svg";

  let speed = 1;
  let audioOn = false;
  let audioCtx = null;
  let tourState = null;
  let dataRef = {};
  let evidenceState = { title: "Evidence", payload: null };
  let evidenceModal = null;
  let evidencePre = null;
  let compareModal = null;
  let compareBody = null;
  let liveRegion = null;
  let canvasStop = null;

  function esc(s) {
    return String(s).replace(/[&<>"']/g, c => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" }[c]));
  }

  function ensureAudio() {
    if (!audioCtx) {
      const Ctx = window.AudioContext || window.webkitAudioContext;
      if (!Ctx) return null;
      audioCtx = new Ctx();
    }
    if (audioCtx.state === "suspended") audioCtx.resume();
    return audioCtx;
  }

  function tone(freq, dur, type, gain, when, slideTo) {
    const ctx = ensureAudio();
    if (!ctx) return;
    const t0 = ctx.currentTime + (when || 0);
    const osc = ctx.createOscillator();
    const g = ctx.createGain();
    osc.type = type || "sine";
    osc.frequency.setValueAtTime(freq, t0);
    if (slideTo) osc.frequency.exponentialRampToValueAtTime(Math.max(30, slideTo), t0 + dur);
    g.gain.setValueAtTime(0.0001, t0);
    g.gain.exponentialRampToValueAtTime(gain || 0.06, t0 + 0.012);
    g.gain.exponentialRampToValueAtTime(0.0001, t0 + dur);
    osc.connect(g); g.connect(ctx.destination);
    osc.start(t0); osc.stop(t0 + dur + 0.03);
  }

  function sound(kind) {
    if (!audioOn) return;
    switch (kind) {
      case "impact":
        tone(110, 0.2, "sawtooth", 0.075, 0, 48);
        tone(62, 0.24, "sine", 0.08, 0.01, 36);
        break;
      case "crack":
        tone(620, 0.08, "square", 0.045, 0, 220);
        break;
      case "gold":
        tone(660, 0.28, "triangle", 0.04);
        tone(990, 0.34, "triangle", 0.028, 0.04);
        break;
      case "ping":
        tone(920, 0.09, "sine", 0.04, 0, 700);
        break;
      case "success":
        tone(523, 0.16, "triangle", 0.045, 0);
        tone(659, 0.18, "triangle", 0.045, 0.1);
        tone(784, 0.26, "triangle", 0.05, 0.2);
        break;
      default:
        tone(440, 0.1, "sine", 0.035);
    }
  }

  function createModal(id) {
    const wrap = document.createElement("div");
    wrap.className = "modal-backdrop";
    wrap.id = id;
    wrap.hidden = true;
    wrap.innerHTML = `<div class="viz-modal" role="dialog" aria-modal="true">
      <div class="viz-modal-head"><h2></h2><button class="viz-pill-btn" data-close>Close ✕</button></div>
      <div class="viz-modal-body"></div>
    </div>`;
    wrap.addEventListener("click", e => {
      if (e.target === wrap || e.target.closest("[data-close]")) wrap.hidden = true;
    });
    document.body.appendChild(wrap);
    return wrap;
  }

  function openEvidence() {
    if (!evidenceModal) return;
    evidenceModal.hidden = false;
    if (evidencePre) evidencePre.focus?.();
  }

  function setEvidence(title, payload) {
    evidenceState = { title: title || "Evidence", payload: payload };
    if (!evidenceModal) return;
    evidenceModal.querySelector("h2").textContent = evidenceState.title;
    const body = evidenceModal.querySelector(".viz-modal-body");
    body.innerHTML = "";
    const pre = document.createElement("pre");
    pre.className = "evidence-pre";
    pre.tabIndex = 0;
    pre.textContent = typeof payload === "string" ? payload : JSON.stringify(payload, null, 2);
    body.appendChild(pre);
    evidencePre = pre;
  }

  function openCompare() {
    if (!compareModal) return;
    const cycles = Array.isArray(dataRef.cycles) ? dataRef.cycles : [];
    const cards = [];
    const totalBase = cycles.length ? (cycles[0].total || 6) : 6;
    cards.push(`<div class="compare-card">
      <h3>main · stub floor</h3>
      <div class="score-line red">0 / ${totalBase}</div>
      <div class="delta">baseline · no protocol</div>
      <dl class="kv">
        <dt>Branch</dt><dd class="mono">main</dd>
        <dt>Before → after</dt><dd>0/${totalBase} → 0/${totalBase}</dd>
        <dt>Attacks</dt><dd>0</dd>
        <dt>Patch attempts</dt><dd>0</dd>
        <dt>Diff hash</dt><dd class="mono">—</dd>
        <dt>Commit</dt><dd class="mono">—</dd>
      </dl>
    </div>`);
    cycles.forEach((c, i) => {
      const before = c.passedBefore != null ? c.passedBefore : 0;
      const after = c.passedAfter != null ? c.passedAfter : 0;
      const total = c.total != null ? c.total : totalBase;
      const delta = after - before;
      cards.push(`<div class="compare-card">
        <h3>gen-${String(c.cycle || i + 1).padStart(3, "0")} · ${esc(c.branch || "")}</h3>
        <div class="score-line ${after === total ? "green" : "gold"}">${after} / ${total}</div>
        <div class="delta">${delta >= 0 ? "+" : ""}${delta} passed after heal</div>
        <dl class="kv">
          <dt>Branch</dt><dd class="mono">${esc(c.branch || "—")}</dd>
          <dt>Before → after</dt><dd>${before}/${total} → ${after}/${total}</dd>
          <dt>Attacks admitted</dt><dd>${c.attackAdmitted != null ? c.attackAdmitted : 0}</dd>
          <dt>Patch attempts</dt><dd>${c.patchAttempts != null ? c.patchAttempts : 0}</dd>
          <dt>Tool calls</dt><dd>${c.toolCalls != null ? c.toolCalls : 0}</dd>
          <dt>Diff hash</dt><dd class="mono">${esc(c.diffHash || "—")}</dd>
          <dt>Commit</dt><dd class="mono">${esc(c.commit || "—")}</dd>
        </dl>
      </div>`);
    });
    if (Array.isArray(dataRef.liveSuite) && dataRef.liveSuite.length) {
      cards.push(`<div class="compare-card">
        <h3>live suite</h3>
        <div class="score-line">${dataRef.liveSuite.length}</div>
        <div class="delta">schedules currently in agents/suite/train</div>
        <pre class="evidence-pre" style="margin-top:.5rem">${esc(dataRef.liveSuite.join("\n"))}</pre>
      </div>`);
    }
    const body = compareModal.querySelector(".viz-modal-body");
    body.innerHTML = `<div class="compare-grid">${cards.join("")}</div>`;
    compareModal.hidden = false;
  }

  function startCanvas(stage, kind) {
    if (!stage || reduce) return;
    const canvas = document.createElement("canvas");
    canvas.className = "viz-canvas";
    canvas.setAttribute("aria-hidden", "true");
    stage.appendChild(canvas);
    const ctx = canvas.getContext("2d");
    if (!ctx) { canvas.remove(); return; }

    let w = 0, h = 0, dpr = 1;
    let particles = [];
    let raf = 0;
    let running = true;
    const palette = {
      gold: ["242,193,78", "255,223,138", "255,159,90"],
      ember: ["255,159,90", "255,107,107", "255,223,138"],
      network: ["92,200,255", "95,227,161", "181,140,255"],
      blue: ["92,200,255", "181,140,255", "233,238,248"],
      dust: ["181,140,255", "233,222,248", "242,193,78"]
    }[kind || "gold"] || ["242,193,78", "255,223,138", "255,159,90"];

    function resize() {
      const rect = stage.getBoundingClientRect();
      dpr = Math.min(2, window.devicePixelRatio || 1);
      w = Math.max(1, Math.round(rect.width));
      h = Math.max(1, Math.round(rect.height));
      canvas.width = Math.round(w * dpr);
      canvas.height = Math.round(h * dpr);
      ctx.setTransform(dpr, 0, 0, dpr, 0, 0);
      const count = Math.min(30, Math.max(12, Math.round(w * h / 24000)));
      if (particles.length !== count) {
        particles = Array.from({ length: count }, (_, i) => ({
          x: (i * 97.3) % w,
          y: (i * 61.7) % h,
          r: 0.8 + (i % 4) * 0.45,
          vx: ((i % 2 ? 1 : -1) * (4 + (i * 3) % 10)) / 1000,
          vy: -(6 + (i * 7) % 14) / 1000,
          phase: (i * 1.37) % (Math.PI * 2),
          color: palette[i % palette.length],
          drift: 8 + (i % 5) * 3
        }));
      }
    }

    function draw(now) {
      if (!running) return;
      if (document.hidden) { raf = requestAnimationFrame(draw); return; }
      ctx.clearRect(0, 0, w, h);
      const t = now * 0.001;
      for (const p of particles) {
        p.x += p.vx * (kind === "network" ? 0.35 : 1);
        p.y += p.vy * (kind === "ember" ? 1.35 : 0.75);
        if (p.y < -12) { p.y = h + 10; p.x = (p.x + 137) % w; }
        if (p.x < -12) p.x = w + 10;
        if (p.x > w + 12) p.x = -10;
        const x = p.x + Math.sin(t * 0.55 + p.phase) * p.drift;
        const alpha = 0.16 + 0.22 * (0.5 + 0.5 * Math.sin(t * 1.1 + p.phase));
        ctx.beginPath();
        ctx.fillStyle = `rgba(${p.color},${alpha.toFixed(3)})`;
        ctx.arc(x, p.y, p.r, 0, Math.PI * 2);
        ctx.fill();
      }
      if (kind === "network") {
        ctx.strokeStyle = "rgba(92,200,255,.05)";
        ctx.lineWidth = 1;
        const y = (t * 28) % h;
        ctx.beginPath(); ctx.moveTo(0, y); ctx.lineTo(w, y); ctx.stroke();
      }
      raf = requestAnimationFrame(draw);
    }

    resize();
    window.addEventListener("resize", resize, { passive: true });
    raf = requestAnimationFrame(draw);
    canvasStop = () => {
      running = false;
      cancelAnimationFrame(raf);
      window.removeEventListener("resize", resize);
      canvas.remove();
    };
  }

  function createTourBox(stage) {
    const box = document.createElement("div");
    box.className = "tour-box";
    box.hidden = true;
    box.setAttribute("role", "region");
    box.setAttribute("aria-label", "Guided tour");
    box.innerHTML = `<div class="tour-kicker"></div>
      <h3></h3><p></p>
      <div class="tour-actions">
        <button class="btn" data-tour-prev>◀ Prev</button>
        <div class="tour-progress"><i></i></div>
        <button class="btn primary" data-tour-next>Next ▶</button>
        <button class="btn" data-tour-exit>Exit</button>
      </div>`;
    stage.appendChild(box);
    return box;
  }

  function renderTour() {
    if (!tourState) return;
    const { steps, index, box } = tourState;
    const step = steps[index];
    box.hidden = false;
    box.querySelector(".tour-kicker").textContent = `Guided tour · step ${index + 1} / ${steps.length}`;
    box.querySelector("h3").textContent = step.title || "";
    box.querySelector("p").textContent = step.text || "";
    box.querySelector(".tour-progress > i").style.width = ((index + 1) / steps.length * 100) + "%";
    box.querySelector("[data-tour-prev]").disabled = index === 0;
    box.querySelector("[data-tour-next]").textContent = index === steps.length - 1 ? "Finish ✓" : "Next ▶";
    if (liveRegion) liveRegion.textContent = `Tour step ${index + 1} of ${steps.length}: ${step.title}. ${step.text}`;
  }

  function goTour(index) {
    if (!tourState) return;
    const steps = tourState.steps;
    if (index >= steps.length) { stopTour(); return; }
    tourState.index = Math.max(0, index);
    const step = steps[tourState.index];
    if (typeof step.go === "function") {
      try { step.go(); } catch (e) { console.warn("tour step failed", e); }
    }
    renderTour();
  }

  function startTour() {
    if (!tourState) return;
    tourState.box.hidden = false;
    goTour(0);
  }

  function stopTour() {
    if (!tourState) return;
    tourState.box.hidden = true;
    if (liveRegion) liveRegion.textContent = "Guided tour ended";
  }

  function init(opts) {
    opts = opts || {};
    dataRef = opts.data || window.KINTSUGI || {};
    const topbar = document.querySelector(".topbar");
    const stage = document.querySelector(".stage");
    const navlink = topbar && topbar.querySelector(".navlink");
    const actions = document.createElement("div");
    actions.className = "viz-top-actions";

    const live = !!(dataRef._live || dataRef.live);
    const badge = document.createElement("span");
    badge.className = "viz-live-badge" + (live ? " live" : "");
    badge.textContent = live ? "live data" : "snapshot";
    badge.title = live ? "Data loaded from /api/live" : "Using embedded demo snapshot fallback";
    actions.appendChild(badge);

    const compareBtn = document.createElement("button");
    compareBtn.className = "viz-pill-btn";
    compareBtn.type = "button";
    compareBtn.textContent = "⇄ Compare";
    compareBtn.title = "Compare main, gen-001, gen-002 before/after";
    actions.appendChild(compareBtn);

    const evidenceBtn = document.createElement("button");
    evidenceBtn.className = "viz-pill-btn";
    evidenceBtn.type = "button";
    evidenceBtn.textContent = "◈ Evidence";
    evidenceBtn.title = "Inspect the exact data behind the current selection";
    actions.appendChild(evidenceBtn);

    const audioBtn = document.createElement("button");
    audioBtn.className = "viz-pill-btn";
    audioBtn.type = "button";
    audioBtn.textContent = "🔇 Sound";
    audioBtn.setAttribute("aria-pressed", "false");
    audioBtn.title = "Toggle procedural audio cues";
    actions.appendChild(audioBtn);

    const speedBtn = document.createElement("button");
    speedBtn.className = "viz-pill-btn";
    speedBtn.type = "button";
    speedBtn.textContent = "1× Speed";
    speedBtn.title = "Cycle playback speed";
    actions.appendChild(speedBtn);

    let tourBtn = null;
    if (Array.isArray(opts.tour) && opts.tour.length) {
      tourBtn = document.createElement("button");
      tourBtn.className = "viz-pill-btn";
      tourBtn.type = "button";
      tourBtn.textContent = "✦ Guided tour";
      tourBtn.title = "Start the guided story tour";
      actions.appendChild(tourBtn);
    }

    if (topbar) {
      if (navlink) topbar.insertBefore(actions, navlink);
      else topbar.appendChild(actions);
    }

    // Modals.
    evidenceModal = createModal("viz-evidence-modal");
    evidenceModal.querySelector("h2").textContent = evidenceState.title;
    compareModal = createModal("viz-compare-modal");
    compareModal.querySelector("h2").textContent = "Before / after comparison";

    // Screen-reader live region and phase observer.
    liveRegion = document.createElement("div");
    liveRegion.className = "sr-only";
    liveRegion.setAttribute("aria-live", "polite");
    liveRegion.setAttribute("aria-atomic", "true");
    document.body.appendChild(liveRegion);
    let announceTimer = 0;
    function announcePhase() {
      clearTimeout(announceTimer);
      announceTimer = setTimeout(() => {
        const el = document.querySelector("#phase, #phaseLabel, #callout, #lineLabel");
        if (el && el.textContent.trim()) liveRegion.textContent = el.textContent.trim();
      }, 120);
    }
    document.querySelectorAll("#phase, #phaseLabel, #callout, #lineLabel").forEach(el => {
      new MutationObserver(announcePhase).observe(el, { childList: true, subtree: true, characterData: true });
    });

    // Accessibility basics.
    document.querySelectorAll("svg").forEach(svg => {
      if (!svg.getAttribute("role")) svg.setAttribute("role", "img");
      if (!svg.getAttribute("aria-label")) svg.setAttribute("aria-label", document.title);
    });
    document.querySelectorAll("button").forEach(btn => {
      if (!btn.getAttribute("aria-label") && btn.textContent.trim()) btn.setAttribute("aria-label", btn.textContent.trim());
    });

    // Tour.
    if (tourBtn) {
      const box = createTourBox(stage || document.body);
      tourState = { steps: opts.tour, index: 0, box };
      tourBtn.addEventListener("click", () => {
        if (box.hidden) { tourBtn.classList.add("active"); startTour(); }
        else { tourBtn.classList.remove("active"); stopTour(); }
      });
      box.querySelector("[data-tour-prev]").addEventListener("click", () => goTour(tourState.index - 1));
      box.querySelector("[data-tour-next]").addEventListener("click", () => goTour(tourState.index + 1));
      box.querySelector("[data-tour-exit]").addEventListener("click", () => {
        stopTour(); tourBtn.classList.remove("active");
      });
    }

    // Canvas ambient particles.
    if (stage && opts.particles !== false) startCanvas(stage, opts.particles || "gold");

    // Button handlers.
    compareBtn.addEventListener("click", openCompare);
    evidenceBtn.addEventListener("click", openEvidence);
    audioBtn.addEventListener("click", () => {
      audioOn = !audioOn;
      audioBtn.classList.toggle("active", audioOn);
      audioBtn.textContent = audioOn ? "🔊 Sound" : "🔇 Sound";
      audioBtn.setAttribute("aria-pressed", audioOn ? "true" : "false");
      if (audioOn) { ensureAudio(); sound("ping"); }
    });
    const speeds = [0.5, 1, 1.5, 2];
    speedBtn.addEventListener("click", () => {
      const idx = (speeds.indexOf(speed) + 1) % speeds.length;
      speed = speeds[idx];
      speedBtn.textContent = speed + "× Speed";
      speedBtn.classList.toggle("active", speed !== 1);
    });

    // Keyboard controls.
    document.addEventListener("keydown", e => {
      const t = e.target;
      if (t && (t.tagName === "INPUT" || t.tagName === "TEXTAREA" || t.tagName === "SELECT" || t.isContentEditable)) return;
      if (e.key === "Escape") {
        if (evidenceModal) evidenceModal.hidden = true;
        if (compareModal) compareModal.hidden = true;
        return;
      }
      if (e.key === " ") {
        const play = document.querySelector("#playBtn");
        if (play && !e.repeat) { e.preventDefault(); play.click(); }
        return;
      }
      if (e.key === "ArrowLeft" || e.key === "ArrowRight") {
        if (tourState && !tourState.box.hidden) {
          e.preventDefault();
          goTour(tourState.index + (e.key === "ArrowLeft" ? -1 : 1));
          return;
        }
        const btn = document.querySelector(e.key === "ArrowLeft" ? "#prevBtn" : "#nextBtn");
        if (btn && !e.repeat) { e.preventDefault(); btn.click(); }
      }
    });

    // Pause CSS animations when tab is hidden.
    document.addEventListener("visibilitychange", () => {
      document.body.classList.toggle("viz-paused", document.hidden);
    });

    // Initial evidence payload.
    setEvidence("Current visualization", {
      page: document.title,
      dataSource: live ? "/api/live" : "embedded demo snapshot",
      generatedAt: dataRef.generatedAt || null,
      cycles: Array.isArray(dataRef.cycles) ? dataRef.cycles.map(c => ({
        cycle: c.cycle, branch: c.branch, passedBefore: c.passedBefore,
        passedAfter: c.passedAfter, total: c.total, commit: c.commit, diffHash: c.diffHash
      })) : []
    });

    window.VizShell = Object.assign(window.VizShell || {}, {
      init,
      sound,
      scale: ms => ms / speed,
      getSpeed: () => speed,
      setEvidence,
      openEvidence,
      openCompare,
      startTour,
      stopTour,
      destroyCanvas: () => { if (canvasStop) canvasStop(); }
    });
  }

  window.VizShell = window.VizShell || { init, sound, scale: ms => ms / speed, getSpeed: () => speed, setEvidence, openEvidence, openCompare, startTour, stopTour };
})();
