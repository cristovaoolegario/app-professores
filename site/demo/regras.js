// As regras de internal/rules, para a demonstração fazer as contas sem servidor.
// O E2E compara as duas com milhares de casos: se mudar uma, mude a outra.
const roundTenth = (n, d) => Number((n + 5n * d) / (10n * d)) * 10; // meio para cima

export function termAverage(items, recovery, rule) {
  let n = 0n;
  let d = 1n;
  let weights = 0n;
  let pending = 0;
  for (const { weight, max, value } of items) {
    if (value === null) {
      pending++;
      continue;
    }
    n = n * BigInt(max) + BigInt(value) * 1000n * BigInt(weight) * d;
    d *= BigInt(max);
    weights += BigInt(weight);
  }
  if (!weights) return { average: null, pending };
  d *= weights;
  if (recovery !== null) {
    const [rn, rd] = rule === "mean_with_term" ? [BigInt(recovery) * d + n, 2n * d] : [BigInt(recovery), 1n];
    if (rn * d > n * rd) [n, d] = [rn, rd];
  }
  return { average: roundTenth(n, d), pending };
}

export function yearAverage(closed) {
  if (!closed.length) return null;
  return roundTenth(BigInt(closed.reduce((a, b) => a + b, 0)), BigInt(closed.length));
}

export function project(closed, total, pass) {
  const remaining = Math.max(total - closed.length, 0);
  if (!remaining) {
    const average = yearAverage(closed);
    const passed = average !== null && average >= pass;
    return { remaining, needed: 0, reachable: passed, passed };
  }
  const missing = pass * total - closed.reduce((a, b) => a + b, 0);
  if (missing <= 0) return { remaining, needed: 0, reachable: true, passed: false };
  const step = remaining * 10;
  const needed = Math.floor((missing + step - 1) / step) * 10; // para cima
  return { remaining, needed, reachable: needed <= 1000, passed: false };
}

export function countAbsences(unjustified, justified, planned, settings) {
  const counted = unjustified + (settings.justified_counts ? justified : 0);
  if (planned <= 0) return { counted, limit: 0, level: "unknown" };
  const limit = Math.floor((planned * settings.absence_limit_percent) / 100);
  if (counted > limit) return { counted, limit, level: "over" };
  const near = counted > 0 && counted * 100 >= limit * settings.absence_warn_percent;
  return { counted, limit, level: near ? "near" : "ok" };
}
