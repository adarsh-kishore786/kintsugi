// Shared demo data for the visualization pages. Hardcoded snapshot from
// showcase/gen-004 (the deterministic gen-001..gen-004 run logs and
// report), plus the worked examples from sim/contract.md.
window.KINTSUGI = {
  _live: false,
  generatedAt: "2026-12-20T10:54:14Z",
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
      ts: "2026-12-19T11:24:43Z", passedBefore: 0, total: 67, failures: 67,
      attackAdmitted: 4, healAccepted: true, passedAfter: 27,
      heldoutPassed: 10, heldoutTotal: 30,
      patchAttempts: 7, toolCalls: 16, modelCalls: 45, promptTokens: 454312, completionTokens: 39896, costUsd: 0.253001,
      diffHash: "6c200b30c3a042ff", commit: "1a94b21",
      msgsPerWrite: 3.939814814814815, readAmp: 5.909722222222222,
      throughputAtSla: 0.128, ticksToCommitP95: 8,
      model: "glm-5p3", healAttemptId: "heal-g1-m17",
      run: "run-1", runCycle: 1, globalCycle: 1, inFinalChain: true
    },
    {
      cycle: 2, branch: "kintsugi/gen-002", base: "kintsugi/gen-001",
      ts: "2026-12-19T11:33:03Z", passedBefore: 27, total: 72, failures: 45,
      attackAdmitted: 5, healAccepted: true, passedAfter: 46,
      heldoutPassed: 18, heldoutTotal: 30,
      patchAttempts: 2, toolCalls: 16, modelCalls: 33, promptTokens: 751313, completionTokens: 289854, costUsd: 0.816834,
      diffHash: "4f483e24d5f7e22c", commit: "00bdcbd",
      msgsPerWrite: 2.0308370044052864, readAmp: 3.0328947368421053,
      throughputAtSla: 0.12853907134767836, ticksToCommitP95: 4,
      model: "glm-5p3", healAttemptId: "heal-g2-m12",
      run: "run-1", runCycle: 2, globalCycle: 2, inFinalChain: true
    },
    {
      cycle: 3, branch: "kintsugi/gen-003", base: "kintsugi/gen-002",
      ts: "2026-12-20T10:21:27Z", passedBefore: 72, total: 74, failures: 2,
      attackAdmitted: 2, healAccepted: true, passedAfter: 73,
      heldoutPassed: 30, heldoutTotal: 30,
      patchAttempts: 1, toolCalls: 18, modelCalls: 48, promptTokens: 333521, completionTokens: 114438, costUsd: 0.216632,
      diffHash: "42d5c96308030737", commit: "c23d0a9",
      msgsPerWrite: 2, readAmp: 3.0415335463258786,
      throughputAtSla: 0.12357217030114226, ticksToCommitP95: null,
      model: "deepseek-v4p1-flash-1214-ultrafast", healAttemptId: "heal-g2-m6",
      run: "run-2", runCycle: 2, globalCycle: 6, inFinalChain: true
    },
    {
      cycle: 4, branch: "kintsugi/gen-004", base: "kintsugi/gen-003",
      ts: "2026-12-20T10:51:59Z", passedBefore: 73, total: 75, failures: 2,
      attackAdmitted: 1, healAccepted: true, passedAfter: 75,
      heldoutPassed: 30, heldoutTotal: 30,
      patchAttempts: 1, toolCalls: 12, modelCalls: 55, promptTokens: 416875, completionTokens: 211946, costUsd: 0.401579,
      diffHash: "0a1e72c1f119e032", commit: "759da4d",
      msgsPerWrite: null, readAmp: null,
      throughputAtSla: 0.1283891547049442, ticksToCommitP95: null,
      model: "deepseek-v4p1-flash-1214-ultrafast", healAttemptId: "heal-g1-m10",
      run: "run-3", runCycle: 1, globalCycle: 9, inFinalChain: true
    }
  ],
  routing: [
    { model: "(call failed)", calls: 7, healCalls: 0, attackCalls: 7,
      healAccepted: 0, attackViolations: 0, avgLatencyMs: 0, promptTokens: 0, completionTokens: 0, costUsd: 0 },
    { model: "deepseek-v4p1-flash-1214-ultrafast", calls: 536, healCalls: 89, attackCalls: 447,
      healAccepted: 4, attackViolations: 11, avgLatencyMs: 4175, promptTokens: 5194002, completionTokens: 1972911, costUsd: 3.525282705 },
    { model: "glm-5p3", calls: 64, healCalls: 34, attackCalls: 30,
      healAccepted: 2, attackViolations: 1, avgLatencyMs: 12164, promptTokens: 1095413, completionTokens: 175244, costUsd: 1.21431393 }
  ],
  totalCalls: 607,
  totalPromptTokens: 6289415,
  totalCompletionTokens: 2148155,
  totalCostUsd: 4.739596635,
  attacks: [
    { name: "b59ccdedf195.json", cycle: 1, mode: "hypothesis", invariant: "liveness-floor", faults: ["crash", "duplicate", "heal", "partition", "restart"], seed: 3001 },
    { name: "c9a97e0cb79f.json", cycle: 1, mode: "swarm", invariant: "liveness-floor", faults: ["delay", "drop", "heal", "partition"], seed: 3301 },
    { name: "392d4433f5b7.json", cycle: 1, mode: "hypothesis", invariant: "liveness-floor", faults: ["crash", "delay", "drop", "duplicate", "heal", "partition", "reorder", "restart"], seed: 7301 },
    { name: "adcebae9d0bf.json", cycle: 1, mode: "mutation", invariant: "liveness-floor", faults: ["delay", "drop", "heal", "partition"], seed: 3001 },
    { name: "f4de655af496.json", cycle: 2, mode: "hypothesis", invariant: "no-lost-acknowledged-write", faults: ["heal", "partition"], seed: 3301 },
    { name: "d12aff34669d.json", cycle: 2, mode: "mutation", invariant: "no-lost-acknowledged-write", faults: [], seed: 4096 },
    { name: "ddaf797a4323.json", cycle: 2, mode: "swarm", invariant: "liveness-floor", faults: ["heal", "partition"], seed: 9101 },
    { name: "f3f068542639.json", cycle: 2, mode: "hypothesis", invariant: "liveness-floor", faults: ["delay", "drop"], seed: 7717 },
    { name: "48381b548002.json", cycle: 2, mode: "swarm", invariant: "no-lost-acknowledged-write", faults: [], seed: 9101 },
    { name: "cf62b120b4f4.json", cycle: 3, mode: "swarm", invariant: "liveness-floor", faults: ["drop", "duplicate", "reorder"], seed: 424242 },
    { name: "3d061115b5c6.json", cycle: 3, mode: "swarm", invariant: "liveness-floor", faults: ["heal", "partition", "reorder"], seed: 7717 },
    { name: "1251aff968c3.json", cycle: 4, mode: "swarm", invariant: "liveness-floor", faults: ["drop", "duplicate", "reorder"], seed: 41773 }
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
    { cycle: 1, attempts: 7, toolCalls: 16, accepted: "heal-g1-m17", rejected: ["compile_error", "quality_gate", "compile_error", "patch_parse", "patch_apply", "no_improvement"], diffHash: "6c200b30c3a042ff" },
    { cycle: 2, attempts: 2, toolCalls: 16, accepted: "heal-g2-m12", rejected: ["regression"], diffHash: "4f483e24d5f7e22c" },
    { cycle: 3, attempts: 1, toolCalls: 18, accepted: "heal-g2-m6", rejected: [], diffHash: "42d5c96308030737" },
    { cycle: 4, attempts: 1, toolCalls: 12, accepted: "heal-g1-m10", rejected: [], diffHash: "0a1e72c1f119e032" }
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
