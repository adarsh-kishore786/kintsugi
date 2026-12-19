// Shared Three.js enhancement layer for the Kintsugi visualization pages.
// Renders a transparent, additive WebGL scene above the existing SVG stage so
// every view gets real 3D depth, lighting, particles, and reactive motion
// without changing its click targets, tours, or evidence drawers.
(function () {
  const T = window.THREE;
  if (!T) return;
  const A = window.THREE_ADDONS || {};
  const G = window.gsap;

  const reduce = window.matchMedia && window.matchMedia("(prefers-reduced-motion: reduce)").matches;

  // Subtle holographic post-process: chromatic aberration + scanline + grain.
  const VIZ_FX_SHADER = {
    uniforms: {
      tDiffuse: { value: null },
      uTime: { value: 0 },
      uEnergy: { value: 0 },
      uAmount: { value: 0.0011 }
    },
    vertexShader: `
      varying vec2 vUv;
      void main() {
        vUv = uv;
        gl_Position = projectionMatrix * modelViewMatrix * vec4(position, 1.0);
      }
    `,
    fragmentShader: `
      uniform sampler2D tDiffuse;
      uniform float uTime;
      uniform float uEnergy;
      uniform float uAmount;
      varying vec2 vUv;
      float hash(vec2 p) {
        return fract(sin(dot(p, vec2(127.1, 311.7))) * 43758.5453);
      }
      void main() {
        vec2 uv = vUv;
        vec2 dir = uv - 0.5;
        float dist = length(dir);
        float shift = uAmount * (0.35 + dist * 1.5) * (1.0 + uEnergy * 1.2);
        float r = texture2D(tDiffuse, uv + dir * shift).r;
        float g = texture2D(tDiffuse, uv).g;
        float b = texture2D(tDiffuse, uv - dir * shift).b;
        float a = texture2D(tDiffuse, uv).a;
        vec3 col = vec3(r, g, b);
        float scan = 0.955 + 0.045 * sin((uv.y + uTime * 0.035) * 900.0);
        float grain = (hash(uv * vec2(960.0, 620.0) + uTime) - 0.5) * 0.022;
        col = col * scan + grain;
        float vig = smoothstep(0.98, 0.28, dist * 1.15);
        col *= mix(0.82, 1.0, vig);
        gl_FragColor = vec4(max(col, 0.0), a);
      }
    `
  };
  const THEMES = {
    village: {
      palette: ["#ff9f5a", "#ff6b6b", "#f2c14e", "#b58cff"],
      particles: { count: 170, rise: true, size: 0.06, seed: 11 },
      build: buildVillage
    },
    fortress: {
      palette: ["#5cc8ff", "#7fe1ff", "#b58cff", "#5fe3a1"],
      particles: { count: 150, rise: false, size: 0.05, seed: 23 },
      build: buildFortress
    },
    kintsugi: {
      palette: ["#f2c14e", "#ffdf8a", "#d7c2aa", "#b58cff"],
      particles: { count: 160, rise: true, size: 0.055, seed: 37 },
      build: buildKintsugi
    },
    "trace-replay": {
      palette: ["#5cc8ff", "#5fe3a1", "#b58cff", "#ffdf8a"],
      particles: { count: 150, rise: false, size: 0.045, seed: 41 },
      build: buildTraceReplay
    },
    "evolution-tree": {
      palette: ["#5fe3a1", "#f2c14e", "#b58cff", "#5cc8ff"],
      particles: { count: 160, rise: true, size: 0.05, seed: 53 },
      build: buildEvolutionTree
    },
    "war-room": {
      palette: ["#ff9f5a", "#ff6b6b", "#f2c14e", "#b58cff"],
      particles: { count: 170, rise: true, size: 0.055, seed: 61 },
      build: buildWarRoom
    },
    network: {
      palette: ["#5cc8ff", "#5fe3a1", "#b58cff", "#7fe1ff"],
      particles: { count: 150, rise: false, size: 0.05, seed: 71 },
      build: buildNetwork
    },
    forge: {
      palette: ["#ff9f5a", "#ff6b6b", "#f2c14e", "#ffdf8a"],
      particles: { count: 180, rise: true, size: 0.06, seed: 83 },
      build: buildForge
    }
  };

  function detectTheme() {
    const segments = location.pathname.toLowerCase().split("/").filter(Boolean);
    for (let i = segments.length - 1; i >= 0; i--) {
      if (THEMES[segments[i]]) return segments[i];
    }
    return null;
  }

  function prng(seed) {
    let s = (seed || 1) >>> 0;
    return function () {
      s = (s + 0x6D2B79F5) >>> 0;
      let t = s;
      t = Math.imul(t ^ (t >>> 15), t | 1);
      t ^= t + Math.imul(t ^ (t >>> 7), t | 61);
      return ((t ^ (t >>> 14)) >>> 0) / 4294967296;
    };
  }

  function glowMat(color, opacity) {
    return new T.MeshBasicMaterial({
      color: color,
      transparent: true,
      opacity: opacity,
      blending: T.AdditiveBlending,
      depthWrite: false,
      side: T.DoubleSide
    });
  }

  function wireMat(color, opacity) {
    return new T.MeshBasicMaterial({
      color: color,
      wireframe: true,
      transparent: true,
      opacity: opacity,
      blending: T.AdditiveBlending,
      depthWrite: false
    });
  }

  function lineMat(color, opacity) {
    return new T.LineBasicMaterial({
      color: color,
      transparent: true,
      opacity: opacity,
      blending: T.AdditiveBlending,
      depthWrite: false
    });
  }

  function solidMat(color, emissive, opacity, opts) {
    opts = opts || {};
    return new T.MeshPhysicalMaterial({
      color: color,
      emissive: emissive,
      emissiveIntensity: opts.emissiveIntensity != null ? opts.emissiveIntensity : 0.9,
      metalness: opts.metalness != null ? opts.metalness : 0.5,
      roughness: opts.roughness != null ? opts.roughness : 0.3,
      clearcoat: opts.clearcoat != null ? opts.clearcoat : 0.55,
      clearcoatRoughness: 0.24,
      envMapIntensity: opts.envMapIntensity != null ? opts.envMapIntensity : 1.15,
      transparent: true,
      opacity: opacity,
      depthWrite: false
    });
  }

  function roundedBox(w, h, d, radius, segments) {
    if (A.RoundedBoxGeometry) {
      const r = Math.min(radius != null ? radius : Math.min(w, h, d) * 0.12, Math.min(w, h, d) * 0.48);
      return new A.RoundedBoxGeometry(w, h, d, segments || 2, r);
    }
    return new T.BoxGeometry(w, h, d);
  }

  function addGrid(group, colorA, colorB, y, opacity, size, divisions) {
    const grid = new T.GridHelper(size || 12, divisions || 18, colorA, colorB);
    grid.position.y = y;
    grid.material.transparent = true;
    grid.material.opacity = opacity;
    grid.material.blending = T.AdditiveBlending;
    grid.material.depthWrite = false;
    group.add(grid);
    return grid;
  }

  function createParticles(theme) {
    const opts = theme.particles || {};
    const palette = theme.palette;
    const count = opts.count || 150;
    const rng = prng(opts.seed || 7);
    const positions = new Float32Array(count * 3);
    const colors = new Float32Array(count * 3);
    const seeds = [];
    for (let i = 0; i < count; i++) {
      const x = (rng() * 2 - 1) * 6.4;
      const y = (rng() * 2 - 1) * 3.9;
      const z = (rng() * 2 - 1) * 3.4;
      positions[i * 3] = x;
      positions[i * 3 + 1] = y;
      positions[i * 3 + 2] = z;
      const c = new T.Color(palette[i % palette.length]);
      colors[i * 3] = c.r;
      colors[i * 3 + 1] = c.g;
      colors[i * 3 + 2] = c.b;
      seeds.push({
        x: x, y: y, z: z,
        speed: 0.16 + rng() * 0.42,
        phase: rng() * Math.PI * 2,
        amp: 0.12 + rng() * 0.32,
        drift: (rng() * 2 - 1) * 0.24
      });
    }
    const geo = new T.BufferGeometry();
    geo.setAttribute("position", new T.BufferAttribute(positions, 3));
    geo.setAttribute("color", new T.BufferAttribute(colors, 3));
    const baseOpacity = 0.72;
    const mat = new T.PointsMaterial({
      size: opts.size || 0.055,
      vertexColors: true,
      transparent: true,
      opacity: baseOpacity,
      blending: T.AdditiveBlending,
      depthWrite: false,
      sizeAttenuation: true
    });
    const points = new T.Points(geo, mat);
    points.userData.update = function (t, energy) {
      const arr = geo.attributes.position.array;
      for (let i = 0; i < seeds.length; i++) {
        const s = seeds[i];
        let y = s.y + (opts.rise ? t * s.speed : Math.sin(t * 0.3 + s.phase) * 0.18);
        if (opts.rise) y = ((y + 4) % 8) - 4;
        arr[i * 3] = s.x + Math.sin(t * 0.35 + s.phase) * s.drift;
        arr[i * 3 + 1] = y + Math.sin(t * 0.7 + s.phase) * s.amp;
        arr[i * 3 + 2] = s.z + Math.cos(t * 0.28 + s.phase) * s.drift * 0.55;
      }
      geo.attributes.position.needsUpdate = true;
      mat.opacity = baseOpacity * (0.72 + 0.22 * Math.sin(t * 1.3)) + energy * 0.18;
    };
    return points;
  }

  function buildVillage() {
    const group = new T.Group();
    addGrid(group, 0xff9f5a, 0x4a2c5a, -2.65, 0.16, 12, 18);
    const clouds = [];
    const cloudMat = solidMat(0x9fb6d8, 0x7fa6d8, 0.11, { metalness: 0, roughness: 0.9, clearcoat: 0, envMapIntensity: 0.4 });
    for (let i = 0; i < 4; i++) {
      const c = new T.Group();
      for (let j = 0; j < 3; j++) {
        const puff = new T.Mesh(new T.SphereGeometry(0.38 + j * 0.11, 12, 8), cloudMat);
        puff.position.set((j - 1) * 0.42, (j % 2) * 0.12, 0);
        puff.scale.y = 0.55;
        c.add(puff);
      }
      c.position.set(-4.5 + i * 3.0, 2.45 - (i % 2) * 0.75, -2.4 - i * 0.25);
      c.userData = { baseX: c.position.x, baseY: c.position.y, phase: i * 1.9 };
      group.add(c);
      clouds.push(c);
    }
    const balloons = [];
    const colors = [0xff6b6b, 0xff9f5a, 0xc92f3d];
    for (let i = 0; i < 3; i++) {
      const g = new T.Group();
      const env = new T.Mesh(new T.SphereGeometry(0.28, 18, 14), solidMat(0xc23d47, colors[i], 0.58, {
        metalness: 0.08, roughness: 0.32, clearcoat: 0.8, emissiveIntensity: 1.15, envMapIntensity: 0.85
      }));
      env.scale.set(1, 1.18, 1);
      g.add(env);
      const skull = new T.Mesh(new T.SphereGeometry(0.11, 12, 10), glowMat(0xffe7c4, 0.42));
      skull.position.set(0, -0.02, 0.31);
      g.add(skull);
      const basket = new T.Mesh(roundedBox(0.24, 0.17, 0.24, 0.04), solidMat(0x4a2a24, 0xff9f5a, 0.48, { roughness: 0.55 }));
      basket.position.y = -0.62;
      g.add(basket);
      const ropeGeo = new T.BufferGeometry().setFromPoints([
        new T.Vector3(-0.14, -0.34, 0), new T.Vector3(-0.1, -0.55, 0),
        new T.Vector3(0.14, -0.34, 0), new T.Vector3(0.1, -0.55, 0)
      ]);
      g.add(new T.LineSegments(ropeGeo, lineMat(0xd9c7a5, 0.25)));
      g.userData = {
        baseX: -4.4 + i * 3.7,
        baseY: 1.75 + (i % 2) * 0.55,
        baseZ: -1.1 - i * 0.55,
        phase: i * 2.1,
        speed: 0.17 + i * 0.04
      };
      group.add(g);
      balloons.push(g);
    }
    const gems = new T.Group();
    for (let i = 0; i < 14; i++) {
      const geo = i % 2 === 0
        ? new T.OctahedronGeometry(0.075, 0)
        : new T.TorusGeometry(0.07, 0.02, 6, 14);
      const gem = new T.Mesh(geo, glowMat(0xf2c14e, 0.55));
      const a = (i / 14) * Math.PI * 2;
      gem.position.set(Math.cos(a) * 2.9, Math.sin(a * 0.7) * 0.55 - 0.7, Math.sin(a) * 1.4);
      gem.rotation.set(i * 0.5, i * 0.7, 0);
      gems.add(gem);
    }
    group.add(gems);
    return {
      group: group,
      update: function (t) {
        clouds.forEach(function (c) {
          const u = c.userData;
          c.position.x = (((u.baseX + t * 0.055 + 6) % 12) + 12) % 12 - 6;
          c.position.y = u.baseY + Math.sin(t * 0.45 + u.phase) * 0.12;
        });
        balloons.forEach(function (g) {
          const u = g.userData;
          g.position.x = (((u.baseX + t * u.speed + 6) % 12) + 12) % 12 - 6;
          g.position.y = u.baseY + Math.sin(t * 0.8 + u.phase) * 0.22;
          g.position.z = u.baseZ;
          g.rotation.z = Math.sin(t * 0.6 + u.phase) * 0.12;
          g.rotation.y = t * 0.25 + u.phase;
        });
        gems.rotation.y = t * 0.22;
        gems.rotation.z = Math.sin(t * 0.3) * 0.12;
        gems.position.y = Math.sin(t * 0.7) * 0.15;
      }
    };
  }

  function buildFortress() {
    const group = new T.Group();
    addGrid(group, 0x5cc8ff, 0x1d3d52, -2.55, 0.18, 12, 20);
    const towers = [];
    [[-2.7, 0], [0, 0], [2.7, 0]].forEach(function (p, i) {
      const g = new T.Group();
      g.position.set(p[0], -0.35, p[1]);
      const h = i === 1 ? 2.3 : 1.6;
      const boxGeo = new T.BoxGeometry(0.9, h, 0.9);
      const box = new T.Mesh(roundedBox(0.9, h, 0.9, 0.08, 3), solidMat(0x18324a, 0x5cc8ff, 0.2, { metalness: 0.65, roughness: 0.24 }));
      box.position.y = h / 2;
      g.add(box);
      const edges = new T.LineSegments(new T.EdgesGeometry(boxGeo), lineMat(0x7fe1ff, 0.44));
      edges.position.copy(box.position);
      g.add(edges);
      const coneGeo = new T.ConeGeometry(0.72, 0.6, 4);
      const top = new T.Mesh(coneGeo, solidMat(0x1b3b57, 0x8d6ed8, 0.2, { metalness: 0.5, roughness: 0.28 }));
      top.position.y = h + 0.3;
      top.rotation.y = Math.PI / 4;
      g.add(top);
      const topEdges = new T.LineSegments(new T.EdgesGeometry(coneGeo), lineMat(0xb58cff, 0.46));
      topEdges.position.copy(top.position);
      topEdges.rotation.y = Math.PI / 4;
      g.add(topEdges);
      const orb = new T.Mesh(new T.OctahedronGeometry(0.12, 0), glowMat(0x5cc8ff, 0.8));
      orb.position.y = h + 0.78;
      g.add(orb);
      group.add(g);
      towers.push({ g: g, orb: orb, baseY: -0.35, orbBaseY: h + 0.78, phase: i * 1.7 });
    });
    const shields = [];
    for (let i = 0; i < 6; i++) {
      const m = new T.Mesh(new T.OctahedronGeometry(0.12, 0), glowMat(0xf2c14e, 0.62));
      group.add(m);
      shields.push({ m: m, phase: (i / 6) * Math.PI * 2 });
    }
    const scanRing = new T.Mesh(new T.TorusGeometry(3.25, 0.012, 6, 90), glowMat(0x5cc8ff, 0.34));
    scanRing.rotation.x = Math.PI / 2;
    group.add(scanRing);
    const orbitRing = new T.Mesh(new T.TorusGeometry(1.35, 0.016, 8, 90), glowMat(0x7fe1ff, 0.36));
    orbitRing.rotation.x = Math.PI / 2.7;
    group.add(orbitRing);
    const orbitRing2 = new T.Mesh(new T.TorusGeometry(1.7, 0.012, 8, 90), glowMat(0xb58cff, 0.28));
    orbitRing2.rotation.x = Math.PI / 2.2;
    orbitRing2.rotation.y = 0.55;
    group.add(orbitRing2);
    return {
      group: group,
      update: function (t) {
        towers.forEach(function (o) {
          o.orb.position.y = o.orbBaseY + Math.sin(t * 1.4 + o.phase) * 0.08;
          o.orb.rotation.y = t * 1.2;
          o.g.position.y = o.baseY + Math.sin(t * 0.8 + o.phase) * 0.05;
        });
        shields.forEach(function (o) {
          const a = o.phase + t * 0.42;
          o.m.position.set(Math.cos(a) * 2.7, Math.sin(t * 0.7 + o.phase) * 0.9 + 0.2, Math.sin(a) * 1.5);
          o.m.rotation.y = t * 1.4;
        });
        scanRing.position.y = Math.sin(t * 0.65) * 1.3 + 0.1;
        scanRing.rotation.z = t * 0.18;
        orbitRing.rotation.z = t * 0.4;
        orbitRing2.rotation.z = -t * 0.32;
      }
    };
  }

  function buildKintsugi() {
    const group = new T.Group();
    const profile = [
      [0, -2.25], [0.55, -2.2], [0.95, -1.85], [1.2, -1.1], [1.28, -0.3],
      [1.18, 0.5], [0.95, 1.2], [0.72, 1.65], [0.66, 1.9], [0.82, 2.05], [0.66, 2.12]
    ].map(function (p) { return new T.Vector2(p[0], p[1]); });
    const latheGeo = new T.LatheGeometry(profile, 96);
    const vessel = new T.Mesh(latheGeo, solidMat(0xd8cfc0, 0xf2c14e, 0.14, {
      metalness: 0.05, roughness: 0.36, clearcoat: 0.82, emissiveIntensity: 0.16, envMapIntensity: 0.95
    }));
    vessel.scale.setScalar(0.82);
    vessel.position.y = 0.05;
    group.add(vessel);
    const wire = new T.Mesh(latheGeo, wireMat(0xffdf8a, 0.015));
    wire.scale.copy(vessel.scale);
    wire.position.copy(vessel.position);
    group.add(wire);
    const rings = [];
    for (let i = 0; i < 3; i++) {
      const ring = new T.Mesh(
        new T.TorusGeometry(1.78 + i * 0.16, 0.01, 12, 128),
        glowMat(i === 1 ? 0xffdf8a : 0xf2c14e, 0.22)
      );
      ring.rotation.x = Math.PI / 2 + (i - 1) * 0.35;
      ring.rotation.y = (i - 1) * 0.3;
      group.add(ring);
      rings.push(ring);
    }
    const shards = [];
    for (let i = 0; i < 12; i++) {
      const m = new T.Mesh(
        new T.TetrahedronGeometry(0.075 + (i % 3) * 0.025, 0),
        i % 4 === 0
          ? glowMat(0xf2c14e, 0.28)
          : solidMat(0xd7c2aa, 0xb58cff, 0.22, { metalness: 0.12, roughness: 0.34, clearcoat: 0.7 })
      );
      group.add(m);
      shards.push({
        m: m,
        a: (i / 12) * Math.PI * 2,
        r: 1.72 + (i % 3) * 0.3,
        y: (i % 5 - 2) * 0.5,
        sp: 0.22 + (i % 4) * 0.07,
        ph: i * 1.3
      });
    }
    return {
      group: group,
      update: function (t, energy) {
        vessel.rotation.y = t * 0.1;
        wire.rotation.y = t * 0.1;
        rings.forEach(function (ring, i) {
          ring.rotation.z = t * (0.14 + i * 0.045) * (i % 2 ? -1 : 1);
          ring.material.opacity = 0.18 + 0.06 * Math.sin(t * 1.1 + i) + energy * 0.3;
        });
        shards.forEach(function (o) {
          const a = o.a + t * o.sp;
          o.m.position.set(Math.cos(a) * o.r, o.y + Math.sin(t * 0.8 + o.ph) * 0.2, Math.sin(a) * o.r * 0.65);
          o.m.rotation.set(t * 0.6 + o.ph, t * 0.8, t * 0.45);
          o.m.scale.setScalar(1 + energy * 0.35);
        });
      }
    };
  }

  function buildTraceReplay() {
    const group = new T.Group();
    addGrid(group, 0x5cc8ff, 0x24435a, -2.6, 0.12, 12, 18);
    const trackColors = [0x5cc8ff, 0x5fe3a1];
    [-0.75, 0.75].forEach(function (y, idx) {
      const pts = [];
      for (let i = 0; i <= 20; i++) pts.push(new T.Vector3(-5.2 + (i * 10.4) / 20, y, 0));
      group.add(new T.Line(new T.BufferGeometry().setFromPoints(pts), lineMat(trackColors[idx], 0.42)));
    });
    const packets = [];
    for (let i = 0; i < 15; i++) {
      const idx = i % 2;
      const color = trackColors[idx];
      const g = new T.Group();
      const main = new T.Mesh(roundedBox(0.16, 0.16, 0.16, 0.045), solidMat(color, color, 0.6, {
        metalness: 0.2, roughness: 0.22, clearcoat: 0.85
      }));
      g.add(main);
      const trail1 = new T.Mesh(roundedBox(0.11, 0.11, 0.11, 0.03), glowMat(color, 0.24));
      trail1.position.x = -0.23;
      g.add(trail1);
      const trail2 = new T.Mesh(roundedBox(0.075, 0.075, 0.075, 0.02), glowMat(color, 0.11));
      trail2.position.x = -0.42;
      g.add(trail2);
      group.add(g);
      packets.push({
        g: g,
        main: main,
        y: idx === 0 ? -0.75 : 0.75,
        phase: (i / 7.5) % 1,
        speed: 0.18 + (i % 3) * 0.05,
        z: (i % 3 - 1) * 0.16
      });
    }
    const scan = new T.Mesh(roundedBox(0.035, 4.4, 0.035, 0.012), glowMat(0xb58cff, 0.42));
    group.add(scan);
    return {
      group: group,
      update: function (t, energy) {
        packets.forEach(function (o) {
          const u = ((o.phase + t * o.speed * (1 + energy * 0.5)) % 1 + 1) % 1;
          o.g.position.set(u * 10.4 - 5.2, o.y + Math.sin(t * 2 + o.phase * 9) * 0.05, o.z);
          o.main.rotation.set(t * 1.2, t * 0.8, 0);
        });
        scan.position.x = Math.sin(t * 0.55) * 4.5;
        scan.material.opacity = 0.3 + 0.2 * Math.sin(t * 2.1) + energy * 0.3;
      }
    };
  }

  function buildEvolutionTree() {
    const group = new T.Group();
    addGrid(group, 0x5fe3a1, 0x245a44, -2.5, 0.12, 12, 18);
    const nodeDefs = [
      { p: [-3.6, -0.7, 0], c: 0x5fe3a1, r: 0.32 },
      { p: [-0.6, 0.35, 0.2], c: 0xf2c14e, r: 0.36 },
      { p: [2.7, 1.1, -0.2], c: 0xb58cff, r: 0.4 }
    ];
    const nodes = nodeDefs.map(function (d, i) {
      const g = new T.Group();
      g.position.set(d.p[0], d.p[1], d.p[2]);
      const core = new T.Mesh(new T.IcosahedronGeometry(d.r, 1), solidMat(d.c, d.c, 0.5, {
        metalness: 0.45, roughness: 0.22, clearcoat: 0.7
      }));
      const wire = new T.Mesh(new T.IcosahedronGeometry(d.r * 1.38, 0), wireMat(d.c, 0.38));
      const ring = new T.Mesh(new T.TorusGeometry(d.r * 1.68, 0.018, 8, 64), glowMat(0xf2c14e, 0.3));
      ring.rotation.x = Math.PI / 2.6;
      g.add(core);
      g.add(wire);
      g.add(ring);
      group.add(g);
      return { g: g, core: core, wire: wire, ring: ring, baseY: d.p[1], phase: i * 1.2 };
    });
    const curves = [];
    for (let i = 0; i < nodeDefs.length - 1; i++) {
      const a = new T.Vector3(nodeDefs[i].p[0], nodeDefs[i].p[1], nodeDefs[i].p[2]);
      const b = new T.Vector3(nodeDefs[i + 1].p[0], nodeDefs[i + 1].p[1], nodeDefs[i + 1].p[2]);
      const mid = a.clone().add(b).multiplyScalar(0.5);
      mid.y += 0.7;
      mid.z += 0.3;
      const curve = new T.QuadraticBezierCurve3(a, mid, b);
      curves.push(curve);
      group.add(new T.Line(new T.BufferGeometry().setFromPoints(curve.getPoints(30)), lineMat(0xf2c14e, 0.42)));
    }
    const dots = [];
    curves.forEach(function (curve, ci) {
      for (let j = 0; j < 3; j++) {
        const m = new T.Mesh(new T.SphereGeometry(0.06, 8, 6), glowMat(0xffdf8a, 0.75));
        group.add(m);
        dots.push({ m: m, curve: curve, phase: j / 3 + ci * 0.2, speed: 0.12 + ci * 0.03 });
      }
    });
    [[-3.5, 0.5, 0x5fe3a1], [-1.2, 0.9, 0xf2c14e], [1.1, 1.4, 0xb58cff]].forEach(function (b) {
      const x = b[0], h = b[1], c = b[2];
      const boxGeo = new T.BoxGeometry(0.35, h, 0.35);
      const m = new T.Mesh(roundedBox(0.35, h, 0.35, 0.07), solidMat(c, c, 0.28, {
        metalness: 0.35, roughness: 0.25, clearcoat: 0.6
      }));
      m.position.set(x, -2.5 + h / 2, 0);
      group.add(m);
      const e = new T.LineSegments(new T.EdgesGeometry(boxGeo), lineMat(c, 0.45));
      e.position.copy(m.position);
      group.add(e);
    });
    return {
      group: group,
      update: function (t, energy) {
        nodes.forEach(function (o) {
          o.g.position.y = o.baseY + Math.sin(t * 0.9 + o.phase) * 0.08;
          o.core.rotation.y = t * 0.5;
          o.core.rotation.x = t * 0.25;
          o.wire.rotation.y = -t * 0.35;
          o.ring.rotation.z = t * (0.55 + o.phase * 0.1);
          o.ring.material.opacity = 0.25 + 0.1 * Math.sin(t * 1.7 + o.phase) + energy * 0.3;
          const s = 1 + Math.sin(t * 1.4 + o.phase) * 0.06 + energy * 0.18;
          o.g.scale.setScalar(s);
        });
        dots.forEach(function (o) {
          const u = ((o.phase + t * o.speed) % 1 + 1) % 1;
          const p = o.curve.getPoint(u);
          o.m.position.copy(p);
        });
      }
    };
  }

  function buildWarRoom() {
    const group = new T.Group();
    addGrid(group, 0xff9f5a, 0x4a2c5a, -2.55, 0.16, 13, 20);
    const slabGeo = new T.BoxGeometry(9.4, 0.16, 4.2);
    const slab = new T.Mesh(roundedBox(9.4, 0.16, 4.2, 0.06), solidMat(0x2a1a3a, 0xb58cff, 0.15, {
      metalness: 0.35, roughness: 0.38, clearcoat: 0.5
    }));
    slab.position.set(0, -2.32, 0);
    group.add(slab);
    const slabEdges = new T.LineSegments(new T.EdgesGeometry(slabGeo), lineMat(0xff9f5a, 0.28));
    slabEdges.position.copy(slab.position);
    group.add(slabEdges);
    const pathPts = [];
    const markers = [];
    for (let i = 0; i < 9; i++) {
      const x = -4.2 + i * 1.05;
      const z = Math.sin(i * 1.1) * 1.2;
      const y = -0.4 + Math.sin(i * 0.7) * 0.25;
      pathPts.push(new T.Vector3(x, y, z));
      const c = i % 2 ? 0xf2c14e : 0xff6b6b;
      const m = new T.Mesh(new T.OctahedronGeometry(0.14 + (i % 3) * 0.03, 0), solidMat(c, c, 0.56, {
        metalness: 0.4, roughness: 0.22, clearcoat: 0.75
      }));
      m.position.set(x, y, z);
      m.userData.baseY = y;
      group.add(m);
      markers.push(m);
    }
    group.add(new T.Line(new T.BufferGeometry().setFromPoints(pathPts), lineMat(0xffb15c, 0.4)));
    const pathCurve = new T.CatmullRomCurve3(pathPts);
    const scout = new T.Mesh(new T.SphereGeometry(0.09, 10, 8), glowMat(0xffffff, 0.8));
    group.add(scout);
    const ring = new T.Mesh(new T.TorusGeometry(2.9, 0.015, 6, 90), glowMat(0xb58cff, 0.28));
    ring.rotation.x = Math.PI / 2;
    ring.position.y = -1.9;
    group.add(ring);
    const ring2 = new T.Mesh(new T.TorusGeometry(3.3, 0.01, 6, 90), glowMat(0xf2c14e, 0.22));
    ring2.rotation.x = Math.PI / 2;
    ring2.position.y = -1.9;
    group.add(ring2);
    const modes = [];
    [0xff6b6b, 0xff9f5a, 0xb58cff].forEach(function (c, i) {
      const m = new T.Mesh(new T.TetrahedronGeometry(0.13, 0), glowMat(c, 0.55));
      group.add(m);
      modes.push({ m: m, ph: i * 2.1 });
    });
    return {
      group: group,
      update: function (t, energy) {
        markers.forEach(function (m, i) {
          m.position.y = m.userData.baseY + Math.sin(t * 1.1 + i * 0.5) * 0.08;
          m.rotation.y = t * 0.9 + i;
          const s = 1 + Math.sin(t * 1.6 + i * 0.55) * 0.1 + energy * 0.22;
          m.scale.setScalar(s);
        });
        scout.position.copy(pathCurve.getPoint(((t * 0.085) % 1 + 1) % 1));
        ring.rotation.z = t * 0.16;
        ring2.rotation.z = -t * 0.11;
        modes.forEach(function (o) {
          const a = o.ph + t * 0.5;
          o.m.position.set(Math.cos(a) * 3.1, Math.sin(a * 0.8) * 0.7 + 0.6, Math.sin(a) * 1.7);
          o.m.rotation.set(t * 0.8, t * 1.1, 0);
        });
      }
    };
  }

  function buildNetwork() {
    const group = new T.Group();
    const rings = [];
    for (let i = 0; i < 3; i++) {
      const m = new T.Mesh(new T.TorusGeometry(1.4 + i * 1.0, 0.012, 6, 90), glowMat(0x5cc8ff, 0.16 + i * 0.04));
      m.rotation.x = Math.PI / 2;
      m.position.y = -2.1;
      group.add(m);
      rings.push(m);
    }
    const dome = new T.Mesh(
      new T.SphereGeometry(2.35, 20, 10, 0, Math.PI * 2, 0, Math.PI / 2),
      wireMat(0x5cc8ff, 0.1)
    );
    dome.position.y = -2.1;
    group.add(dome);
    const nodeDefs = [
      { p: [-2.5, -0.5, 0.2], c: 0x5cc8ff },
      { p: [2.5, -0.5, 0.2], c: 0x5fe3a1 },
      { p: [0, 1.9, -0.2], c: 0xb58cff }
    ];
    const nodes = nodeDefs.map(function (d, i) {
      const g = new T.Group();
      g.position.set(d.p[0], d.p[1], d.p[2]);
      const core = new T.Mesh(new T.OctahedronGeometry(0.28, 1), solidMat(d.c, d.c, 0.5, {
        metalness: 0.45, roughness: 0.22, clearcoat: 0.75
      }));
      const wire = new T.Mesh(new T.OctahedronGeometry(0.42, 0), wireMat(d.c, 0.34));
      const halo = new T.Mesh(new T.TorusGeometry(0.55, 0.016, 8, 64), glowMat(d.c, 0.28));
      halo.rotation.x = Math.PI / 2.4;
      g.add(core);
      g.add(wire);
      g.add(halo);
      group.add(g);
      return { g: g, core: core, wire: wire, halo: halo, baseY: d.p[1], phase: i * 2 };
    });
    const links = [];
    for (let i = 0; i < 3; i++) {
      const a = new T.Vector3(nodeDefs[i].p[0], nodeDefs[i].p[1], nodeDefs[i].p[2]);
      const b0 = nodeDefs[(i + 1) % 3].p;
      const b = new T.Vector3(b0[0], b0[1], b0[2]);
      const mid = a.clone().add(b).multiplyScalar(0.5);
      mid.y += 0.55;
      mid.z += 0.4;
      const curve = new T.QuadraticBezierCurve3(a, mid, b);
      links.push(curve);
      group.add(new T.Line(new T.BufferGeometry().setFromPoints(curve.getPoints(24)), lineMat(0x7fe1ff, 0.34)));
    }
    const packets = [];
    for (let i = 0; i < 12; i++) {
      const m = new T.Mesh(new T.SphereGeometry(0.07, 8, 6), glowMat(i % 2 ? 0x5fe3a1 : 0x5cc8ff, 0.75));
      group.add(m);
      packets.push({
        m: m,
        curve: links[i % 3],
        phase: (i / 12 + (i % 3) * 0.17) % 1,
        speed: 0.12 + (i % 4) * 0.035
      });
    }
    const sweep = new T.Line(
      new T.BufferGeometry().setFromPoints([new T.Vector3(0, 0, 0), new T.Vector3(3.3, 0, 0)]),
      lineMat(0x5cc8ff, 0.45)
    );
    sweep.position.y = -2.05;
    group.add(sweep);
    return {
      group: group,
      update: function (t, energy) {
        nodes.forEach(function (o) {
          o.g.position.y = o.baseY + Math.sin(t * 1.2 + o.phase) * 0.08;
          o.core.rotation.y = t * 0.7;
          o.core.rotation.x = t * 0.3;
          o.wire.rotation.y = -t * 0.45;
          o.halo.rotation.z = t * 0.6;
          o.halo.material.opacity = 0.24 + 0.09 * Math.sin(t * 1.6 + o.phase) + energy * 0.3;
          o.g.scale.setScalar(1 + Math.sin(t * 1.8 + o.phase) * 0.06 + energy * 0.16);
        });
        packets.forEach(function (o) {
          const u = ((o.phase + t * o.speed * (1 + energy * 0.4)) % 1 + 1) % 1;
          o.m.position.copy(o.curve.getPoint(u));
        });
        sweep.rotation.y = t * 0.85;
        dome.rotation.y = -t * 0.12;
        rings.forEach(function (m, i) {
          m.material.opacity = 0.15 + i * 0.035 + 0.06 * Math.sin(t * 1.5 + i) + energy * 0.18;
        });
      }
    };
  }

  function buildForge() {
    const group = new T.Group();
    addGrid(group, 0xff6b3d, 0x4a2c2a, -2.65, 0.16, 12, 18);
    const bladeGroup = new T.Group();
    bladeGroup.position.set(0, -0.15, 0);
    const shape = new T.Shape();
    shape.moveTo(0, 1.9);
    shape.lineTo(0.52, 0.5);
    shape.lineTo(0.46, -1.75);
    shape.lineTo(-0.46, -1.75);
    shape.lineTo(-0.52, 0.5);
    shape.closePath();
    const bladeGeo = new T.ExtrudeGeometry(shape, {
      depth: 0.12, bevelEnabled: true, bevelSize: 0.03, bevelThickness: 0.03, bevelSegments: 2
    });
    bladeGeo.translate(0, 0, -0.06);
    const blade = new T.Mesh(bladeGeo, solidMat(0x8b96ad, 0xff6b3d, 0.64, {
      metalness: 0.88, roughness: 0.18, clearcoat: 0.35, emissiveIntensity: 0.7, envMapIntensity: 1.6
    }));
    bladeGroup.add(blade);
    const edge = new T.Line(
      new T.BufferGeometry().setFromPoints([
        new T.Vector3(0, 1.82, 0.08), new T.Vector3(0.48, 0.5, 0.08), new T.Vector3(0.42, -1.65, 0.08)
      ]),
      lineMat(0xffdf8a, 0.65)
    );
    bladeGroup.add(edge);
    const fuller = new T.Mesh(roundedBox(0.07, 2.15, 0.05, 0.02), glowMat(0xffdf8a, 0.22));
    fuller.position.set(0, 0.05, 0.085);
    bladeGroup.add(fuller);
    bladeGroup.rotation.set(0, 0.25, -0.18);
    group.add(bladeGroup);
    const hammer = new T.Group();
    hammer.position.set(2.6, 0.8, 0.4);
    const handle = new T.Mesh(new T.CylinderGeometry(0.06, 0.06, 2.0, 10), solidMat(0x8a5a3b, 0xff9f5a, 0.52, {
      metalness: 0.1, roughness: 0.55, clearcoat: 0.2
    }));
    handle.rotation.z = -0.8;
    handle.position.set(-0.6, -0.4, 0);
    hammer.add(handle);
    const head = new T.Mesh(roundedBox(0.78, 0.34, 0.4, 0.08), solidMat(0x8b96ad, 0xff9f5a, 0.58, {
      metalness: 0.85, roughness: 0.2, clearcoat: 0.3, envMapIntensity: 1.5
    }));
    head.position.set(0.25, 0.35, 0);
    hammer.add(head);
    group.add(hammer);
    const rings = [];
    for (let i = 0; i < 2; i++) {
      const m = new T.Mesh(new T.TorusGeometry(1.8 + i * 0.4, 0.012, 6, 90), glowMat(0xff9f5a, 0.24));
      m.rotation.x = Math.PI / 2;
      m.position.y = -2.2;
      group.add(m);
      rings.push(m);
    }
    const anvilGeo = new T.BoxGeometry(2.4, 0.5, 1.2);
    const anvilBody = new T.Mesh(roundedBox(2.4, 0.5, 1.2, 0.08), solidMat(0x2a2026, 0xff6b3d, 0.24, {
      metalness: 0.8, roughness: 0.3, clearcoat: 0.25
    }));
    anvilBody.position.set(0, -2.1, 0);
    group.add(anvilBody);
    const anvil = new T.LineSegments(new T.EdgesGeometry(anvilGeo), lineMat(0xff9f5a, 0.28));
    anvil.position.copy(anvilBody.position);
    group.add(anvil);
    return {
      group: group,
      update: function (t, energy) {
        bladeGroup.rotation.y = 0.25 + t * 0.22;
        bladeGroup.rotation.z = -0.18 + Math.sin(t * 0.6) * 0.025;
        bladeGroup.position.y = -0.15 + Math.sin(t * 0.8) * 0.06;
        hammer.rotation.z = Math.sin(t * 1.8) * (0.22 + energy * 0.15);
        hammer.position.y = 0.8 + Math.sin(t * 1.8) * 0.18;
        rings.forEach(function (m, i) {
          m.rotation.z = t * (0.14 + i * 0.05);
          m.material.opacity = 0.2 + 0.07 * Math.sin(t * 1.6 + i) + energy * 0.25;
        });
      }
    };
  }

  function init() {
    const themeKey = detectTheme();
    if (!themeKey) return;
    const stage = document.querySelector(".stage");
    if (!stage) return;

    // Bail gracefully if WebGL is unavailable.
    try {
      const test = document.createElement("canvas");
      const gl = test.getContext("webgl2") || test.getContext("webgl");
      if (!gl) return;
    } catch (e) {
      return;
    }

    let renderer;
    const canvas = document.createElement("canvas");
    canvas.className = "viz-three-canvas";
    canvas.setAttribute("aria-hidden", "true");
    try {
      renderer = new T.WebGLRenderer({ canvas: canvas, alpha: true, antialias: true, powerPreference: "high-performance" });
    } catch (e) {
      return;
    }
    renderer.setPixelRatio(Math.min(2, window.devicePixelRatio || 1));
    renderer.setClearColor(0x000000, 0);
    renderer.outputColorSpace = T.SRGBColorSpace;
    renderer.toneMapping = T.ACESFilmicToneMapping;
    renderer.toneMappingExposure = 1.12;
    stage.appendChild(canvas);

    const theme = THEMES[themeKey];
    const palette = theme.palette.map(function (h) { return new T.Color(h); });
    const scene = new T.Scene();
    const camera = new T.PerspectiveCamera(42, 1, 0.1, 100);
    const camBase = { x: 0, y: 0.25, z: 11.2 };
    camera.position.set(camBase.x, camBase.y, camBase.z);
    camera.lookAt(0, 0, 0);

    scene.add(new T.AmbientLight(0xffffff, 1.15));
    const light1 = new T.PointLight(palette[0], 34, 26);
    light1.position.set(-4.5, 3.5, 6);
    scene.add(light1);
    const light2 = new T.PointLight(palette[1] || palette[0], 24, 26);
    light2.position.set(4.5, -2.5, 5);
    scene.add(light2);

    if (A.RoomEnvironment) {
      try {
        const pmrem = new T.PMREMGenerator(renderer);
        const envScene = new A.RoomEnvironment();
        const envRT = pmrem.fromScene(envScene, 0.04);
        scene.environment = envRT.texture;
        if ("environmentIntensity" in scene) scene.environmentIntensity = 0.75;
        if (envScene.dispose) envScene.dispose();
        pmrem.dispose();
      } catch (e) {}
    }

    const particles = createParticles(theme);
    scene.add(particles);

    const built = theme.build();
    scene.add(built.group);

    const state = { energy: 0, kick: 0, pulseColor: palette[0].clone(), intro: (G && !reduce) ? 0 : null };
    if (G && !reduce) G.to(state, { intro: 1, duration: 1.6, ease: "power3.out" });
    const pulses = [];
    const stageRect = { w: 1, h: 1 };
    let composer = null;
    let bloomPass = null;
    let fxPass = null;
    if (A.EffectComposer && A.RenderPass && A.UnrealBloomPass && A.OutputPass) {
      try {
        composer = new A.EffectComposer(renderer);
        composer.addPass(new A.RenderPass(scene, camera));
        bloomPass = new A.UnrealBloomPass(new T.Vector2(1, 1), 0.42, 0.48, 0.18);
        composer.addPass(bloomPass);
        if (A.ShaderPass) {
          fxPass = new A.ShaderPass(VIZ_FX_SHADER);
          composer.addPass(fxPass);
        }
        composer.addPass(new A.OutputPass());
      } catch (e) {
        composer = null;
        bloomPass = null;
        fxPass = null;
      }
    }

    if (G && !reduce) {
      G.to(light1, { intensity: 40, duration: 2.6, yoyo: true, repeat: -1, ease: "sine.inOut" });
      G.to(light2, { intensity: 30, duration: 3.3, yoyo: true, repeat: -1, ease: "sine.inOut" });
    }

    function resize() {
      const rect = stage.getBoundingClientRect();
      const w = Math.max(1, Math.round(rect.width));
      const h = Math.max(1, Math.round(rect.height));
      stageRect.w = w;
      stageRect.h = h;
      renderer.setSize(w, h, false);
      if (composer) composer.setSize(w, h);
      camera.aspect = w / h;
      camera.updateProjectionMatrix();
    }
    resize();
    if (window.ResizeObserver) {
      new ResizeObserver(resize).observe(stage);
    } else {
      window.addEventListener("resize", resize, { passive: true });
    }

    // Pointer parallax.
    const pointer = { x: 0, y: 0, tx: 0, ty: 0 };
    stage.addEventListener("pointermove", function (e) {
      const rect = stage.getBoundingClientRect();
      pointer.tx = ((e.clientX - rect.left) / Math.max(1, rect.width) - 0.5) * 2;
      pointer.ty = ((e.clientY - rect.top) / Math.max(1, rect.height) - 0.5) * 2;
    }, { passive: true });
    stage.addEventListener("pointerleave", function () {
      pointer.tx = 0;
      pointer.ty = 0;
    }, { passive: true });

    function pulse(kind) {
      let hex = theme.palette[0];
      if (kind === "attack") hex = "#ff6b6b";
      else if (kind === "heal") hex = "#f2c14e";
      else if (kind === "success") hex = "#5fe3a1";
      else if (kind === "neutral") hex = theme.palette[2] || theme.palette[0];
      const color = new T.Color(hex);
      state.energy = Math.min(1.0, state.energy + (kind === "neutral" ? 0.18 : 0.36));
      state.kick = Math.min(0.8, state.kick + 0.35);
      state.pulseColor.copy(color);
      const mat = new T.MeshBasicMaterial({
        color: color, transparent: true, opacity: 0.42,
        blending: T.AdditiveBlending, depthWrite: false, side: T.DoubleSide
      });
      const ring = new T.Mesh(new T.TorusGeometry(0.56, 0.014, 6, 64), mat);
      ring.position.set((Math.random() - 0.5) * 0.8, (Math.random() - 0.5) * 0.5, 0.6);
      ring.rotation.set(Math.random() * Math.PI, Math.random() * Math.PI, 0);
      scene.add(ring);
      if (G && !reduce) {
        const tl = G.timeline({
          onComplete: function () {
            scene.remove(ring);
            ring.geometry.dispose();
            mat.dispose();
          }
        });
        tl.to(ring.scale, { x: 2.5, y: 2.5, z: 2.5, duration: 0.95, ease: "power3.out" }, 0);
        tl.to(mat, { opacity: 0, duration: 0.95, ease: "power2.in" }, 0);
      } else {
        pulses.push({ mesh: ring, age: 0, duration: 0.95 });
      }
    }

    // React to phase/banner text changes already driven by the pages.
    let lastClassified = "";
    let lastPulseAt = 0;
    function classify(text) {
      const t = String(text || "").toLowerCase();
      if (/(heal|repair|gold|seam|cascade|patch|commit|accepted|tempered|upgraded|repaired|success|complete|6\/6|9\/9)/.test(t)) return "heal";
      if (/(attack|raid|seismic|impact|strike|blow|crack|broken|under stress|under raid|incoming|hammer|drop|crash|violation|fail|fault)/.test(t)) return "attack";
      return "";
    }
    function checkText(el) {
      if (!el) return;
      const kind = classify(el.textContent);
      if (!kind) return;
      const key = kind + ":" + el.textContent.trim();
      if (key === lastClassified) return;
      lastClassified = key;
      const now = performance.now();
      if (now - lastPulseAt < 220) return;
      lastPulseAt = now;
      pulse(kind);
    }
    const watched = document.querySelectorAll(
      "#phaseLabel, #callout, #lineLabel, #villageBanner, #vesselBanner, #forgeBanner, #banner"
    );
    watched.forEach(function (el) {
      new MutationObserver(function () { checkText(el); }).observe(el, {
        childList: true, subtree: true, characterData: true
      });
    });
    document.querySelectorAll(".btn, .viz-pill-btn").forEach(function (btn) {
      btn.addEventListener("click", function () { pulse("neutral"); }, { passive: true });
    });

    const clockStart = performance.now();
    let raf = 0;
    let lastNow = clockStart;
    let elapsed = 0;
    let firstFrame = true;

    function renderFrame(now) {
      raf = 0;
      if (document.hidden) return;
      const realDt = Math.min(0.05, Math.max(0.001, (now - lastNow) / 1000));
      lastNow = now;
      const speed = window.VizShell && window.VizShell.getSpeed ? window.VizShell.getSpeed() : 1;
      const dt = reduce ? 0 : realDt * Math.max(0.25, Math.min(2.5, speed));
      elapsed += dt;
      const t = elapsed;

      state.energy = Math.max(0, state.energy - dt * 1.45);
      state.kick = Math.max(0, state.kick - dt * 2.4);

      const intro = reduce ? 1 : (state.intro != null ? state.intro : Math.min(1, elapsed / 1.5));
      const easeIntro = 1 - Math.pow(1 - intro, 3);
      built.group.scale.setScalar(0.92 + 0.08 * easeIntro);
      built.group.rotation.y = (1 - easeIntro) * 0.1;

      // Smooth pointer parallax + subtle idle drift + pulse kick.
      pointer.x += (pointer.tx - pointer.x) * Math.min(1, dt * 3.5 || 0.05);
      pointer.y += (pointer.ty - pointer.y) * Math.min(1, dt * 3.5 || 0.05);
      const idleX = reduce ? 0 : Math.sin(t * 0.22) * 0.18;
      const idleY = reduce ? 0 : Math.cos(t * 0.18) * 0.1;
      camera.position.x = camBase.x + pointer.x * 0.85 + idleX;
      camera.position.y = camBase.y - pointer.y * 0.55 + idleY;
      camera.position.z = camBase.z - state.kick * 0.25 + (1 - easeIntro) * 2.4;
      camera.lookAt(0, 0, 0);

      built.update(t, state.energy);
      particles.userData.update(t, state.energy);
      if (bloomPass) {
        bloomPass.strength = 0.34 + state.energy * 0.26 + (reduce ? 0 : 0.025 * Math.sin(t * 1.2));
        bloomPass.radius = 0.44 + state.energy * 0.08;
      }
      if (fxPass) {
        fxPass.uniforms.uTime.value = t;
        fxPass.uniforms.uEnergy.value = state.energy;
      }

      // Update expanding pulse rings.
      for (let i = pulses.length - 1; i >= 0; i--) {
        const p = pulses[i];
        p.age += dt || (reduce ? 0.016 : 0);
        const u = Math.min(1, p.age / p.duration);
        const scale = 1 + u * 1.9;
        p.mesh.scale.setScalar(scale);
        p.mesh.material.opacity = 0.42 * (1 - u) * (1 - u);
        if (u >= 1) {
          scene.remove(p.mesh);
          p.mesh.geometry.dispose();
          p.mesh.material.dispose();
          pulses.splice(i, 1);
        }
      }

      if (composer) composer.render(dt || 0.016);
      else renderer.render(scene, camera);
      firstFrame = false;
      if (!reduce) raf = requestAnimationFrame(renderFrame);
    }

    function start() {
      lastNow = performance.now();
      if (raf) cancelAnimationFrame(raf);
      raf = requestAnimationFrame(renderFrame);
    }
    document.addEventListener("visibilitychange", function () {
      if (!document.hidden && !reduce && !raf) {
        lastNow = performance.now();
        raf = requestAnimationFrame(renderFrame);
      }
    });
    start();

    window.VizThree = {
      theme: themeKey,
      pulse: pulse,
      scene: scene,
      camera: camera,
      renderer: renderer,
      canvas: canvas,
      resize: resize
    };
  }

  function scheduleInit() {
    // Let the page's own data/render pass paint first; the WebGL layer fades in on top.
    setTimeout(init, 80);
  }
  if (document.readyState === "loading") {
    document.addEventListener("DOMContentLoaded", scheduleInit);
  } else {
    scheduleInit();
  }
})();
