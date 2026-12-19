// Lightweight procedural motion helpers for the Kintsugi visualization
// pages. No external models or libraries: everything is SVG/CSS/WAAPI.
(function () {
  const NS = "http://www.w3.org/2000/svg";
  const reduce = window.matchMedia && window.matchMedia("(prefers-reduced-motion: reduce)").matches;

  function fxLayer(svg) {
    if (!svg) return null;
    let layer = svg.querySelector(":scope > .fx-layer");
    if (!layer) {
      layer = document.createElementNS(NS, "g");
      layer.setAttribute("class", "fx-layer");
      layer.setAttribute("pointer-events", "none");
      svg.appendChild(layer);
    }
    return layer;
  }

  function rand(seed) {
    // Small deterministic PRNG so bursts look consistent on replay.
    let s = (seed || 1) >>> 0;
    return function () {
      s = (s + 0x6D2B79F5) >>> 0;
      let t = s;
      t = Math.imul(t ^ (t >>> 15), t | 1);
      t ^= t + Math.imul(t ^ (t >>> 7), t | 61);
      return ((t ^ (t >>> 14)) >>> 0) / 4294967296;
    };
  }

  function animate(el, frames, opts) {
    if (!el || reduce || !el.animate) return null;
    const anim = el.animate(frames, Object.assign({
      duration: 650,
      easing: "cubic-bezier(.16,1,.3,1)",
      fill: "forwards"
    }, opts || {}));
    if (opts && opts.removeOnFinish) {
      anim.onfinish = () => el.remove();
      anim.oncancel = () => el.remove();
    }
    return anim;
  }

  function burst(svg, x, y, opts) {
    if (reduce) return;
    const layer = fxLayer(svg);
    if (!layer) return;
    const o = Object.assign({
      count: 14,
      colors: ["#ffdf8a", "#f2c14e", "#ff9f5a"],
      radius: 70,
      size: 3,
      duration: 720,
      gravity: 36,
      seed: Math.round(x * 17 + y * 31 + 7)
    }, opts || {});
    const rng = rand(o.seed);
    const g = document.createElementNS(NS, "g");
    g.setAttribute("transform", `translate(${x} ${y})`);
    layer.appendChild(g);
    for (let i = 0; i < o.count; i++) {
      const angle = (Math.PI * 2 * i) / o.count + rng() * 0.7;
      const dist = o.radius * (0.45 + rng() * 0.75);
      const dx = Math.cos(angle) * dist;
      const dy = Math.sin(angle) * dist - o.gravity * (0.4 + rng() * 0.5);
      const c = document.createElementNS(NS, "circle");
      c.setAttribute("cx", 0);
      c.setAttribute("cy", 0);
      c.setAttribute("r", (o.size * (0.55 + rng() * 0.9)).toFixed(2));
      c.setAttribute("fill", o.colors[i % o.colors.length]);
      c.setAttribute("filter", "drop-shadow(0 0 5px currentColor)");
      g.appendChild(c);
      animate(c, [
        { transform: "translate(0px, 0px) scale(1)", opacity: 1 },
        { transform: `translate(${dx.toFixed(1)}px, ${dy.toFixed(1)}px) scale(.25)`, opacity: 0 }
      ], {
        duration: o.duration * (0.7 + rng() * 0.55),
        easing: "cubic-bezier(.12,.72,.2,1)",
        delay: rng() * 70
      });
    }
    setTimeout(() => g.remove(), o.duration + 220);
  }

  function shockwave(svg, x, y, opts) {
    if (reduce) return;
    const layer = fxLayer(svg);
    if (!layer) return;
    const o = Object.assign({
      r0: 10,
      r1: 92,
      color: "#f2c14e",
      width: 3,
      duration: 720,
      seed: 0
    }, opts || {});
    if (window.VizShell && window.VizShell.sound) {
      const c = String(o.color).toLowerCase();
      if (c.includes("ff6b6b") || c.includes("ff9f5a")) window.VizShell.sound("impact");
      else if (c.includes("f2c14e") || c.includes("ffdf8a")) window.VizShell.sound("gold");
    }
    const ring = document.createElementNS(NS, "circle");
    ring.setAttribute("cx", x);
    ring.setAttribute("cy", y);
    ring.setAttribute("fill", "none");
    ring.setAttribute("stroke", o.color);
    ring.setAttribute("stroke-width", o.width);
    ring.setAttribute("filter", `drop-shadow(0 0 8px ${o.color})`);
    layer.appendChild(ring);
    animate(ring, [
      { r: o.r0, opacity: 0.95, "stroke-width": o.width },
      { r: o.r1, opacity: 0, "stroke-width": 0.5 }
    ], { duration: o.duration, easing: "cubic-bezier(.16,1,.3,1)", removeOnFinish: true });
    if (o.seed || o.particles !== false) {
      burst(svg, x, y, {
        count: o.count || 8,
        radius: o.r1 * 0.55,
        size: 2.4,
        duration: o.duration * 0.85,
        seed: o.seed || Math.round(x + y)
      });
    }
  }

  function beam(svg, x1, y1, x2, y2, opts) {
    if (reduce) return;
    const layer = fxLayer(svg);
    if (!layer) return;
    const o = Object.assign({
      color: "#f2c14e",
      width: 2.5,
      duration: 520,
      dashed: true
    }, opts || {});
    const line = document.createElementNS(NS, "line");
    line.setAttribute("x1", x1);
    line.setAttribute("y1", y1);
    line.setAttribute("x2", x2);
    line.setAttribute("y2", y2);
    line.setAttribute("stroke", o.color);
    line.setAttribute("stroke-width", o.width);
    line.setAttribute("stroke-linecap", "round");
    line.setAttribute("filter", `drop-shadow(0 0 7px ${o.color})`);
    if (o.dashed) {
      line.setAttribute("stroke-dasharray", "12 9");
      line.classList.add("motion-dash");
    }
    layer.appendChild(line);
    animate(line, [
      { opacity: 0.1 },
      { opacity: 1, offset: 0.15 },
      { opacity: 0 }
    ], { duration: o.duration, removeOnFinish: true });
  }

  function pulse(el) {
    if (!el || reduce) return;
    el.classList.remove("motion-pulse");
    void el.getBoundingClientRect();
    el.classList.add("motion-pulse");
    setTimeout(() => el.classList.remove("motion-pulse"), 620);
  }

  function flash(el, color) {
    if (!el || reduce) return;
    el.classList.remove("motion-flash");
    if (color) el.style.setProperty("--flash-color", color);
    void el.getBoundingClientRect();
    el.classList.add("motion-flash");
    setTimeout(() => el.classList.remove("motion-flash"), 620);
  }

  function shake(el, intensity, duration) {
    if (!el || reduce || !el.animate) return;
    const n = intensity || 6;
    const frames = [];
    for (let i = 0; i <= 8; i++) {
      const decay = 1 - i / 8;
      const dx = (i % 2 === 0 ? 1 : -1) * n * decay;
      const dy = (i % 3 === 0 ? -1 : 1) * n * 0.55 * decay;
      frames.push({ transform: `translate(${dx.toFixed(2)}px, ${dy.toFixed(2)}px)` });
    }
    frames.push({ transform: "translate(0, 0)" });
    el.animate(frames, { duration: duration || 420, easing: "ease-out" });
  }

  function countTo(el, to, opts) {
    if (!el) return;
    const o = Object.assign({ duration: 620, suffix: "", prefix: "", from: null }, opts || {});
    const start = o.from !== null ? o.from : (parseFloat(String(el.textContent).replace(/[^0-9.-]/g, "")) || 0);
    if (reduce) {
      el.textContent = o.prefix + to + o.suffix;
      return;
    }
    const t0 = performance.now();
    function frame(now) {
      const t = Math.min(1, (now - t0) / o.duration);
      const e = 1 - Math.pow(1 - t, 3);
      const v = start + (to - start) * e;
      el.textContent = o.prefix + (Math.abs(v - Math.round(v)) < 0.01 ? Math.round(v) : v.toFixed(1)) + o.suffix;
      if (t < 1) requestAnimationFrame(frame);
    }
    requestAnimationFrame(frame);
  }

  function stagger(selector, root, delay) {
    if (reduce) return;
    const els = Array.from((root || document).querySelectorAll(selector));
    els.forEach((el, i) => {
      el.style.animationDelay = ((delay || 35) * i) + "ms";
      el.classList.add("motion-rise");
    });
  }

  window.VizMotion = { reduce, burst, shockwave, beam, pulse, flash, shake, countTo, stagger, animate };
})();
