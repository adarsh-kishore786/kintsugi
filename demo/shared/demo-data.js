// Shared demo data for the visualization pages. Real values from
// agents/results/report.json, cycles.jsonl and attempts.jsonl, plus the
// worked examples from sim/contract.md.
window.KINTSUGI = {
  _live: false,
  generatedAt: "2026-12-18T16:34:56Z",
  invariants: [
    { slug: "no-lost-acknowledged-write", key: "no-lost-acknowledged-write", short: "No lost acked write", icon: "🔒",
      desc: "Once a write is acked, every later get for that key returns that value or a newer acked one." },
    { slug: "monotonic-reads", key: "monotonic-reads", short: "Monotonic reads", icon: "📈",
      desc: "Per client session: a client that saw a value never later reads an older one." },
    { slug: "coordination-uniqueness", key: "coordination-uniqueness", short: "One coordinator", icon: "👑",
      desc: "At most one node claims coordination for any epoch. Leaderless stores pass vacuously." },
    { slug: "history-prefix-agreement", key: "history-prefix-agreement", short: "History prefix", icon: "📚",
      desc: "Two nodes sharing a (sequence, epoch) entry must have identical history up to it." },
    { slug: "durable-write-survive-restart", key: "durable-write-survive-restart", short: "Durable restart", icon: "🪨",
      desc: "A durable write held before a crash must still be present after the node restarts." },
    { slug: "liveness-floor", key: "liveness-floor", short: "Liveness floor", icon: "⚡",
      desc: "In fault-free windows every put must ack and every get must return the last acked value." }
  ],
  cycles: [
    {
      cycle: 1, branch: "kintsugi/gen-001", base: "main",
      ts: "2026-12-18T16:25:26Z", passedBefore: 0, total: 6, failures: 6,
      attackAdmitted: 3, healAccepted: true, passedAfter: 6,
      patchAttempts: 4, toolCalls: 16, diffHash: "4dd1f38bbecd1330", commit: "e05c2ed",
      model: "deepseek-v4p1-flash-1214-ultrafast", healAttemptId: "heal-g1-m12"
    },
    {
      cycle: 2, branch: "kintsugi/gen-002", base: "kintsugi/gen-001",
      ts: "2026-12-18T16:34:56Z", passedBefore: 6, total: 9, failures: 3,
      attackAdmitted: 3, healAccepted: true, passedAfter: 9,
      patchAttempts: 1, toolCalls: 11, diffHash: "dc9a8e06f9e0f64d", commit: "078b7ce",
      model: "deepseek-v4p1-flash-1214-ultrafast", healAttemptId: "heal-g2-m8"
    }
  ],
  routing: [
    { model: "deepseek-v4p1-flash-1214-ultrafast", calls: 18, healCalls: 15, attackCalls: 3,
      healAccepted: 2, attackViolations: 3, avgLatencyMs: 7228, costUsd: 0.189245025 },
    { model: "glm-5p3", calls: 8, healCalls: 5, attackCalls: 3,
      healAccepted: 0, attackViolations: 3, avgLatencyMs: 73963, costUsd: 0.32108602 }
  ],
  totalCalls: 26,
  totalCostUsd: 0.510331045,
  attacks: [
    { name: "attack-001.json", cycle: 1, mode: "hypothesis", invariant: "liveness-floor", faults: ["put", "delete", "get"], seed: 7 },
    { name: "attack-002.json", cycle: 1, mode: "mutation", invariant: "liveness-floor", faults: ["put", "get"], seed: 19 },
    { name: "attack-003.json", cycle: 1, mode: "swarm", invariant: "liveness-floor", faults: ["put", "delete"], seed: 31 },
    { name: "attack-004.json", cycle: 2, mode: "hypothesis", invariant: "no-lost-acknowledged-write", faults: ["put", "crash", "get"], seed: 43 },
    { name: "attack-005.json", cycle: 2, mode: "mutation", invariant: "liveness-floor", faults: ["put", "partition", "get"], seed: 57 },
    { name: "attack-006.json", cycle: 2, mode: "swarm", invariant: "no-lost-acknowledged-write", faults: ["put", "delay", "drop", "get"], seed: 71 }
  ],
  seeds: [
    { name: "seed-001.json", seed: 101, mode: "seed" },
    { name: "seed-002.json", seed: 102, mode: "seed" },
    { name: "seed-003.json", seed: 103, mode: "seed" }
  ],
  traces: {
    failing: {
      label: "Failing — seed 108 (contract example)",
      schedule: {
        seed: 108, nodes: 3,
        events: [
          { at: 0, op: { id: 1, client: 1, kind: "put", key: "beta", value: "1", to: 0 } },
          { at: 4, op: { id: 2, client: 2, kind: "get", key: "beta", to: 1 } },
          { at: 5, op: { id: 3, client: 1, kind: "put", key: "alpha", value: "2", to: 0 } },
          { at: 6, fault: { kind: "crash", node: 0 } },
          { at: 8, op: { id: 4, client: 2, kind: "get", key: "alpha", to: 1 } }
        ]
      },
      events: [
        { at: 0, kind: "accept", node: 0, op: 1 },
        { at: 0, kind: "send", from: 0, to: 1, msg: { type: "replicate", op: 1, key: "beta", value: "1" } },
        { at: 0, kind: "send", from: 0, to: 2, msg: { type: "replicate", op: 1, key: "beta", value: "1" } },
        { at: 0, kind: "ack", node: 0, op: 1 },
        { at: 2, kind: "deliver", from: 0, to: 1 },
        { at: 2, kind: "confirm", from: 1, to: 0, op: 1 },
        { at: 3, kind: "deliver", from: 0, to: 2 },
        { at: 3, kind: "confirm", from: 2, to: 0, op: 1 },
        { at: 4, kind: "read", node: 1, op: 2, value: "1", found: true },
        { at: 5, kind: "accept", node: 0, op: 3 },
        { at: 5, kind: "send", from: 0, to: 1, msg: { type: "replicate", op: 3, key: "alpha", value: "2" } },
        { at: 5, kind: "send", from: 0, to: 2, msg: { type: "replicate", op: 3, key: "alpha", value: "2" } },
        { at: 5, kind: "ack", node: 0, op: 3 },
        { at: 6, kind: "crash", node: 0 },
        { at: 7, kind: "drop", from: 0, to: 2 },
        { at: 8, kind: "read", node: 1, op: 4, value: "", found: false },
        { at: 8, kind: "drop", from: 0, to: 1 }
      ],
      verdict: {
        pass: false, invariant: "no-lost-acknowledged-write", op: 3, trace_line: 16,
        detail: "put alpha=2 acked at line 13; read at line 16 returned miss"
      }
    },
    passing: {
      label: "Passing — seed 42 (contract example)",
      schedule: {
        seed: 42, nodes: 3,
        events: [
          { at: 0, op: { id: 1, client: 1, kind: "put", key: "alpha", value: "2", to: 0 } },
          { at: 11, fault: { kind: "crash", node: 0 } },
          { at: 15, op: { id: 4, client: 2, kind: "get", key: "alpha", to: 1 } },
          { at: 20, fault: { kind: "partition", a: 0, b: 1 } }
        ]
      },
      events: [
        { at: 0, kind: "accept", node: 0, op: 1 },
        { at: 0, kind: "send", from: 0, to: 1, msg: { type: "replicate", op: 1, key: "alpha", value: "2" } },
        { at: 0, kind: "send", from: 0, to: 2, msg: { type: "replicate", op: 1, key: "alpha", value: "2" } },
        { at: 0, kind: "ack", node: 0, op: 1 },
        { at: 3, kind: "deliver", from: 0, to: 1 },
        { at: 3, kind: "confirm", from: 1, to: 0, op: 1 },
        { at: 3, kind: "deliver", from: 0, to: 2 },
        { at: 3, kind: "confirm", from: 2, to: 0, op: 1 },
        { at: 11, kind: "crash", node: 0 },
        { at: 15, kind: "read", node: 1, op: 4, value: "2", found: true },
        { at: 20, kind: "partition", a: 0, b: 1 }
      ],
      verdict: { pass: true }
    }
  },
  heals: [
    { cycle: 1, attempts: 4, toolCalls: 16, accepted: "heal-g1-m12", rejected: ["regression", "no_improvement", "regression"], diffHash: "4dd1f38bbecd1330" },
    { cycle: 2, attempts: 1, toolCalls: 11, accepted: "heal-g2-m8", rejected: [], diffHash: "dc9a8e06f9e0f64d" }
  ]
};

window.loadLive = async function () {
  try {
    const res = await fetch("/api/live", { cache: "no-store" });
    if (!res.ok) return window.KINTSUGI;
    const live = await res.json();
    if (live && live.report && Array.isArray(live.report.cycles) && live.report.cycles.length) {
      const merged = Object.assign({}, window.KINTSUGI, live.report);
      merged._live = true;
      if (Array.isArray(live.suite) && live.suite.length) merged.liveSuite = live.suite;
      return merged;
    }
  } catch (_) {}
  return window.KINTSUGI;
};

window.faultKinds = ["crash", "restart", "partition", "heal", "delay", "drop", "duplicate", "reorder"];
