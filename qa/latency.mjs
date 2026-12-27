// Synthetic measurement only. No clock synchronization or actual speaker output implied.
import { randomUUID } from "node:crypto";
import assert from "node:assert/strict";
const base = process.argv[2] || "http://127.0.0.1:19323";
assert.match(
  base,
  /^https?:\/\/(?:127\.0\.0\.1|localhost|192\.168\.10\.44):[0-9]+$/,
);
async function call(path, token, body) {
  const res = await fetch(base + "/api/" + path, {
    redirect: "error",
    method: body ? "POST" : "GET",
    headers: {
      "Content-Type": "application/json",
      ...(token ? { Authorization: "Bearer " + token } : {}),
    },
    body: body ? JSON.stringify(body) : undefined,
    signal: AbortSignal.timeout(5000),
  });
  assert.equal(res.status, 200);
  return res.json();
}
const tv = await call("tv", null, { demo: true });
const p = await call("join", null, { code: tv.code });
let state = await call("queue", p.token, {
  id: "aurora",
  requestId: randomUUID(),
});
const pauses = [],
  resumes = [];
for (let i = 0; i < 104; i++) {
  const poll = call("state?since=" + state.version + "&wait=3", tv.token);
  await new Promise((r) => setTimeout(r, 20));
  const action = i % 2 ? "resume" : "pause";
  const start = performance.now();
  const control = call("control", p.token, {
    entryId: state.current.entryId,
    action,
    requestId: randomUUID(),
  });
  const received = await poll;
  const elapsed = performance.now() - start;
  state = await control;
  assert.equal(received.paused, !Boolean(i % 2));
  assert.equal(received.version, state.version);
  if (i >= 4) (i % 2 ? resumes : pauses).push(elapsed);
}
await call("control", p.token, {
  entryId: state.current.entryId,
  action: "next",
  requestId: randomUUID(),
});
function stats(a) {
  a.sort((x, y) => x - y);
  const percentile = (p) => Number(a[Math.ceil(a.length * p) - 1].toFixed(2));
  return {
    n: a.length,
    medianMs: percentile(0.5),
    p95Ms: percentile(0.95),
    maxMs: percentile(1),
  };
}
console.log(
  JSON.stringify({
    metric: "controller POST sent to simulated TV long poll received",
    pause: stats(pauses),
    resume: stats(resumes),
  }),
);
