#!/usr/bin/env node
// Static / lightweight regression checks for the demo visualizations.
// Checks linked local assets, shared script inclusion, inline JS syntax,
// duplicate IDs, and that every gallery card resolves to a real page.
const fs = require("fs");
const path = require("path");
const vm = require("vm");

const demoDir = __dirname;
const errors = [];
const warnings = [];
const pages = [];

function walk(dir) {
  for (const ent of fs.readdirSync(dir, { withFileTypes: true })) {
    const p = path.join(dir, ent.name);
    if (ent.isDirectory()) walk(p);
    else if (ent.name.endsWith(".html")) pages.push(p);
  }
}
walk(demoDir);

function rel(p) { return path.relative(process.cwd(), p); }
function fail(msg) { errors.push(msg); }
function warn(msg) { warnings.push(msg); }

const sharedJS = ["demo-data.js", "viz-motion.js", "viz-shell.js", "viz-three.js"];
for (const name of sharedJS) {
  const p = path.join(demoDir, "shared", name);
  if (!fs.existsSync(p)) { fail(`missing shared asset ${rel(p)}`); continue; }
  try {
    new vm.Script(fs.readFileSync(p, "utf8"), { filename: p });
  } catch (e) {
    fail(`${rel(p)}: JS syntax error: ${e.message}`);
  }
}
const threeVendor = path.join(demoDir, "shared", "vendor", "three.min.js");
if (!fs.existsSync(threeVendor)) fail(`missing vendored Three.js ${rel(threeVendor)}`);
const gsapVendor = path.join(demoDir, "shared", "vendor", "gsap.min.js");
if (!fs.existsSync(gsapVendor)) fail(`missing vendored GSAP ${rel(gsapVendor)}`);

for (const page of pages) {
  const text = fs.readFileSync(page, "utf8");
  const isViz = /\/(village|fortress|fortress|kintsugi|trace-replay|evolution-tree|war-room|network|forge)\/index\.html$/.test(page);
  const isTestbed = page.includes(`${path.sep}testbed${path.sep}`);

  // Resolve local stylesheet/script links.
  for (const m of text.matchAll(/\b(?:href|src)="([^"]+)"/g)) {
    const ref = m[1];
    if (/^(?:https?:|data:|#|mailto:|\/api\/)/.test(ref) || ref.includes("${")) continue;
    let target;
    if (ref.startsWith("/")) target = path.join(demoDir, ref.slice(1));
    else target = path.resolve(path.dirname(page), ref);
    if (!fs.existsSync(target)) {
      // Gallery routes like "/village/" are directories; accept index.html.
      const idx = path.join(target, "index.html");
      if (!fs.existsSync(idx)) fail(`${rel(page)}: broken local reference ${ref}`);
    }
  }

  if (isViz) {
    for (const shared of ["viz.css", "demo-data.js", "viz-motion.js", "viz-shell.js", "viz-three.js", "vendor/three.min.js", "vendor/gsap.min.js"]) {
      if (!text.includes(shared)) fail(`${rel(page)}: missing shared asset reference ${shared}`);
    }
  }

  // Check inline JS syntax.
  let block = 0;
  for (const m of text.matchAll(/<script(?![^>]*\bsrc=)[^>]*>([\s\S]*?)<\/script>/gi)) {
    block++;
    try {
      new vm.Script(m[1], { filename: `${rel(page)}#script${block}` });
    } catch (e) {
      fail(`${rel(page)} inline script ${block}: ${e.message}`);
    }
  }

  // Duplicate IDs (ignoring template strings that contain ${...}).
  const ids = new Map();
  for (const m of text.matchAll(/\bid="([^"${}]+)"/g)) {
    const id = m[1];
    ids.set(id, (ids.get(id) || 0) + 1);
  }
  for (const [id, count] of ids) {
    if (count > 1) warn(`${rel(page)}: duplicate id="${id}" (${count}x)`);
  }

  if (!isTestbed && !text.includes("<svg") && !page.endsWith("trace-replay/index.html") && !page.endsWith("viz-index.html") && !page.endsWith("plan.html") && !page.endsWith("presentation.html")) {
    warn(`${rel(page)}: no SVG stage found`);
  }
}

// Verify gallery links resolve to actual pages.
const gallery = path.join(demoDir, "viz-index.html");
if (fs.existsSync(gallery)) {
  const gtext = fs.readFileSync(gallery, "utf8");
  const hrefs = [...gtext.matchAll(/\bhref:\s*"(\/[^"]*\/)"/g)].map(m => m[1]);
  if (hrefs.length === 0) fail("viz-index.html: no gallery card links found");
  for (const href of hrefs) {
    const target = path.join(demoDir, href.slice(1), "index.html");
    if (!fs.existsSync(target)) fail(`viz-index.html: card ${href} has no ${rel(target)}`);
  }
} else {
  fail("missing demo/viz-index.html");
}

if (warnings.length) {
  console.log("Warnings:");
  for (const w of warnings) console.log("  - " + w);
}
if (errors.length) {
  console.error(`Visualization check failed with ${errors.length} error(s):`);
  for (const e of errors) console.error("  - " + e);
  process.exit(1);
}
console.log(`Visualization check passed: ${pages.length} HTML pages, shared assets and gallery links OK.`);
