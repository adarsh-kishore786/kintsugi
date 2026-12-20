// Shared demo data for the visualization pages. Hardcoded snapshot from
// showcase/run-6x6 (6 attack agents x 6 cycles, gen-001..gen-004 run logs
// and report), plus the worked examples from sim/contract.md.
window.KINTSUGI = {
  _live: false,
  generatedAt: "2026-12-20T11:45:45Z",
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
      ts: "2026-12-20T11:35:00Z", passedBefore: 0, total: 63, failures: 63,
      attackAdmitted: 0, healAccepted: true, passedAfter: 8,
      heldoutPassed: 3, heldoutTotal: 30,
      patchAttempts: 3, toolCalls: 15, modelCalls: 36, promptTokens: 202812, completionTokens: 97072, costUsd: 0.171763,
      diffHash: "39c25025c758d799", commit: "e12d33f",
      msgsPerWrite: 6.075208913649025, readAmp: 8.138059701492537,
      throughputAtSla: 0.11444054829454893, ticksToCommitP95: 26, durableAmp: 1.5348189415041782,
      model: "deepseek-v4p1-flash-1214-ultrafast", healAttemptId: "heal-g1-m7",
      failingInvariants: ["liveness-floor"],
      run: "run-6x6", runCycle: 1, inFinalChain: true
    },
    {
      cycle: 2, branch: "kintsugi/gen-002", base: "kintsugi/gen-001",
      ts: "2026-12-20T11:36:05Z", passedBefore: 8, total: 66, failures: 58,
      attackAdmitted: 3, healAccepted: true, passedAfter: 52,
      heldoutPassed: 22, heldoutTotal: 30,
      patchAttempts: 1, toolCalls: 8, modelCalls: 34, promptTokens: 250158, completionTokens: 94730, costUsd: 0.224719,
      diffHash: "bd28712aaea7578b", commit: "6ab40ba",
      msgsPerWrite: 6.0942408376963355, readAmp: 8.496350364963504,
      throughputAtSla: 0.1168553074334659, ticksToCommitP95: 26, durableAmp: 1.175392670157068,
      model: "deepseek-v4p1-flash-1214-ultrafast", healAttemptId: "heal-g2-m5",
      failingInvariants: ["liveness-floor", "no-lost-acknowledged-write", "history-prefix-agreement", "durable-write-survive-restart"],
      run: "run-6x6", runCycle: 2, inFinalChain: true
    },
    {
      cycle: 3, branch: "kintsugi/gen-003", base: "kintsugi/gen-002",
      ts: "2026-12-20T11:39:04Z", passedBefore: 52, total: 66, failures: 14,
      attackAdmitted: 0, healAccepted: true, passedAfter: 66,
      heldoutPassed: 29, heldoutTotal: 30,
      patchAttempts: 3, toolCalls: 16, modelCalls: 59, promptTokens: 621822, completionTokens: 254900, costUsd: 0.449946,
      diffHash: "2ba6020bd218af79", commit: "c6e01e3",
      msgsPerWrite: 8.699738903394255, readAmp: 12.16058394160584,
      throughputAtSla: 0.11828289067325509, ticksToCommitP95: 27, durableAmp: 1,
      model: "deepseek-v4p1-flash-1214-ultrafast", healAttemptId: "heal-g3-m11",
      failingInvariants: ["liveness-floor", "no-lost-acknowledged-write"],
      run: "run-6x6", runCycle: 3, inFinalChain: true
    },
    {
      cycle: 4, branch: "kintsugi/gen-004", base: "kintsugi/gen-003",
      ts: "2026-12-20T11:43:42Z", passedBefore: 66, total: 66, failures: 0,
      attackAdmitted: 0, healAccepted: true, passedAfter: 66,
      heldoutPassed: 29, heldoutTotal: 30,
      patchAttempts: 1, toolCalls: 6, modelCalls: 53, promptTokens: 485048, completionTokens: 427517, costUsd: 0.689105,
      diffHash: "11744d784cb58346", commit: "2c4b6c4",
      msgsPerWrite: 8.699738903394255, readAmp: 12.16058394160584,
      throughputAtSla: 0.11828289067325509, ticksToCommitP95: 27, durableAmp: 1,
      model: "deepseek-v4p1-flash-1214-ultrafast", healAttemptId: "heal-g5-m4", refactor: true,
      failingInvariants: [],
      run: "run-6x6", runCycle: 5, inFinalChain: true
    }
  ],
  routing: [
    { model: "(call failed)", calls: 1, healCalls: 0, attackCalls: 1,
      healAccepted: 0, attackViolations: 0, avgLatencyMs: 0, promptTokens: 0, completionTokens: 0, costUsd: 0 },
    { model: "deepseek-v4p1-flash-1214-ultrafast", calls: 273, healCalls: 25, attackCalls: 248,
      healAccepted: 4, attackViolations: 2, avgLatencyMs: 4965, promptTokens: 2333455, completionTokens: 1297428, costUsd: 2.193637275 },
    { model: "glm-5p3", calls: 7, healCalls: 2, attackCalls: 5,
      healAccepted: 0, attackViolations: 1, avgLatencyMs: 6707, promptTokens: 40946, completionTokens: 8590, costUsd: 0.0764928 }
  ],
  totalCalls: 281,
  totalPromptTokens: 2374401,
  totalCompletionTokens: 1306018,
  totalCostUsd: 2.270130075,
  attacks: [
    { name: "attack-g1-1-r0", cycle: 1, mode: "hypothesis", invariant: "coordination-uniqueness", faults: ["crash", "restart"], seed: 7001, admitted: false, result: "liveness_rejected" },
    { name: "attack-g1-2-r0", cycle: 1, mode: "mutation", invariant: "no-lost-acknowledged-write", faults: ["heal", "partition"], seed: 4711, admitted: false, result: "liveness_rejected" },
    { name: "attack-g1-3-r0", cycle: 1, mode: "swarm", invariant: "no-lost-acknowledged-write", faults: ["drop", "duplicate", "reorder"], seed: 9041, admitted: false, result: "liveness_rejected" },
    { name: "attack-g2-1-r0", cycle: 2, mode: "hypothesis", invariant: "no-lost-acknowledged-write", faults: [], seed: 7001, admitted: true, result: "admitted", scheduleFile: "b3a9eb86cfd35bc1760d7336df32e8e32dfb15e3a8f05e8f270615dbd8105470.json" },
    { name: "attack-g2-2-r0", cycle: 2, mode: "mutation", invariant: "history-prefix-agreement", faults: ["delay"], seed: 4205, admitted: false, result: "no_violation" },
    { name: "attack-g2-3-r0", cycle: 2, mode: "swarm", invariant: "history-prefix-agreement", faults: ["crash", "restart"], seed: 202, admitted: true, result: "admitted", scheduleFile: "dd683d7352045553e17230e93595011811105754245a90167c949743cad56def.json" },
    { name: "attack-g2-4-r0", cycle: 2, mode: "hypothesis", invariant: "durable-write-survive-restart", faults: ["crash", "restart"], seed: 4242, admitted: true, result: "admitted", scheduleFile: "73fd66cac1b5193f77afa5cc6d4e6fa440ded722188f80c666546c7b4ed694a0.json" },
    { name: "attack-g3-1-r0", cycle: 3, mode: "hypothesis", invariant: "monotonic-reads", faults: [], seed: 7717, admitted: false, result: "undiscriminating" },
    { name: "attack-g3-5-r0", cycle: 3, mode: "mutation", invariant: "durable-write-survive-restart", faults: ["heal", "partition"], seed: 5150, admitted: false, result: "liveness_rejected" },
    { name: "attack-g3-3-r0", cycle: 3, mode: "swarm", invariant: "coordination-uniqueness", faults: ["delay"], seed: 900331, admitted: false, result: "no_violation" },
    { name: "attack-g5-1-r0", cycle: 4, mode: "hypothesis", invariant: "monotonic-reads", faults: ["delay"], seed: 5150, admitted: false, result: "no_violation" },
    { name: "attack-g5-2-r0", cycle: 4, mode: "mutation", invariant: "no-lost-acknowledged-write", faults: ["heal", "partition"], seed: 4417, admitted: false, result: "no_violation" },
    { name: "attack-g5-3-r0", cycle: 4, mode: "swarm", invariant: "no-lost-acknowledged-write", faults: ["drop", "duplicate", "reorder"], seed: 5150, admitted: false, result: "no_violation" }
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
    { cycle: 1, attempts: 3, toolCalls: 15, accepted: "heal-g1-m7", rejected: ["patch_parse", "quality_gate"], diffHash: "39c25025c758d799" },
    { cycle: 2, attempts: 1, toolCalls: 8, accepted: "heal-g2-m5", rejected: [], diffHash: "bd28712aaea7578b" },
    { cycle: 3, attempts: 3, toolCalls: 16, accepted: "heal-g3-m11", rejected: ["regression", "patch_apply"], diffHash: "2ba6020bd218af79" },
    { cycle: 4, attempts: 1, toolCalls: 6, accepted: "heal-g5-m4", rejected: [], diffHash: "11744d784cb58346" }
  ]
};

window.loadLive = async function () {
  // The demo pages render the hardcoded showcase snapshot by default so
  // per-cycle failing invariants, attacks, and heals stay aligned. Pass
  // ?live=1 to overlay the current agents/results report instead.
  const params = new URLSearchParams(window.location.search || "");
  if (params.get("live") !== "1") return window.KINTSUGI;
  try {
    const res = await fetch("/api/live", { cache: "no-store" });
    if (!res.ok) return window.KINTSUGI;
    const live = await res.json();
    if (live && live.report && Array.isArray(live.report.cycles) && live.report.cycles.length) {
      const merged = Object.assign({}, window.KINTSUGI, live.report);
      // Drop idle green cleanup cycles (no admitted attack, no accepted
      // heal, no failures) so the demo only shows real work generations.
      merged.cycles = merged.cycles
        .filter(c => c && (c.healAccepted || (c.attackAdmitted || 0) > 0 || (c.failures || 0) > 0))
        .map((c, i) => Object.assign({}, c, { cycle: i + 1 }));
      merged._live = true;
      if (Array.isArray(live.suite) && live.suite.length) merged.liveSuite = live.suite;
      return merged;
    }
  } catch (_) {}
  return window.KINTSUGI;
};

window.faultKinds = ["crash", "restart", "partition", "heal", "delay", "drop", "duplicate", "reorder"];
