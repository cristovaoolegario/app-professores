// Lê os cartões, os quadros e as páginas de uma fotografia em tons de cinzento, sem mandar nada para fora.
//
// 1. Procura as quatro marcas dos cantos: um quadrado preto dentro de outro.
// 2. Com elas, sabe onde cai cada milímetro do cartão na foto, mesmo torta.
// 3. O código diz que folha é e que lado é para cima.
// 4. Acerta cada linha pelos círculos impressos, porque o papel faz curva. Numa página
//    inteira, acerta cada círculo por uma curva suave que passa por todos.
// 5. Mede a tinta em cada círculo. O que fica a meio é dúvida, nunca palpite.
import { decode, forms, marker, radius } from "./cartao.js";
import { leaf, paper } from "./folha.js";
import { frame } from "./quadro.js";

export const limits = { low: 0.05, high: 0.12, lowShare: 0.15, highShare: 0.4, alike: 0.65 };

const clamp = (v, a, b) => Math.min(b, Math.max(a, v));
const at = (list, share) => [...list].sort((a, b) => a - b)[Math.floor((list.length - 1) * share)];

// lighten divide cada ponto pelo branco do papel à volta dele, para as sombras não contarem.
function lighten({ data, width, height }) {
  const block = Math.max(8, Math.round(Math.max(width, height) / 40));
  const [bw, bh] = [Math.ceil(width / block), Math.ceil(height / block)];
  const white = new Float32Array(bw * bh);
  for (let by = 0; by < bh; by++) {
    for (let bx = 0; bx < bw; bx++) {
      const count = new Uint32Array(256);
      let n = 0;
      for (let y = by * block; y < Math.min(height, (by + 1) * block); y += 2) {
        for (let x = bx * block; x < Math.min(width, (bx + 1) * block); x += 2, n++) count[data[y * width + x]]++;
      }
      let v = 255;
      for (let left = n * 0.15; v > 0 && (left -= count[v]) > 0;) v--;
      white[by * bw + bx] = v;
    }
  }
  const near = white.map((own, i) => { // um bloco todo preto usa o branco do vizinho; um à sombra, não
    let best = 1;
    for (let y = -1; y <= 1; y++) for (let x = -1; x <= 1; x++) best = Math.max(best, white[clamp(Math.floor(i / bw) + y, 0, bh - 1) * bw + clamp((i % bw) + x, 0, bw - 1)]);
    return own < best * 0.3 ? best : Math.max(1, own);
  });
  const out = new Float32Array(width * height);
  const light = new Float32Array(width * height);
  for (let y = 0; y < height; y++) {
    const fy = clamp(y / block - 0.5, 0, bh - 1);
    const y0 = Math.floor(fy);
    const y1 = Math.min(bh - 1, y0 + 1);
    for (let x = 0; x < width; x++) {
      const fx = clamp(x / block - 0.5, 0, bw - 1);
      const x0 = Math.floor(fx);
      const x1 = Math.min(bw - 1, x0 + 1);
      const top = near[y0 * bw + x0] * (1 - fx + x0) + near[y0 * bw + x1] * (fx - x0);
      const low = near[y1 * bw + x0] * (1 - fx + x0) + near[y1 * bw + x1] * (fx - x0);
      const i = y * width + x;
      light[i] = top * (1 - fy + y0) + low * (fy - y0);
      out[i] = Math.min(1, data[i] / light[i]);
    }
  }
  return { data: out, light, width, height };
}

// blobs junta os pontos pretos que se tocam.
function blobs({ data, width, height }) {
  const label = new Int32Array(width * height);
  const parent = [0];
  const root = (i) => {
    while (parent[i] !== i) i = parent[i] = parent[parent[i]];
    return i;
  };
  for (let i = 0; i < data.length; i++) {
    if (data[i] >= 0.6) continue;
    const x = i % width;
    let l = 0;
    for (const j of [x && i - 1, i >= width && i - width, x && i >= width && i - width - 1, x < width - 1 && i >= width && i - width + 1]) {
      if (j === false || !label[j]) continue;
      const r = root(label[j]);
      if (!l) l = r;
      else if (r !== l) parent[Math.max(r, l)] = l = Math.min(r, l);
    }
    if (!l) parent.push(l = parent.length);
    label[i] = l;
  }
  const found = new Map();
  for (let i = 0; i < label.length; i++) {
    if (!label[i]) continue;
    const l = label[i] = root(label[i]);
    let b = found.get(l);
    if (!b) found.set(l, b = { area: 0, sx: 0, sy: 0, left: width, right: 0, top: height, bottom: 0 });
    const x = i % width;
    const y = (i - x) / width;
    b.area++;
    b.sx += x;
    b.sy += y;
    b.left = Math.min(b.left, x);
    b.right = Math.max(b.right, x);
    b.top = Math.min(b.top, y);
    b.bottom = Math.max(b.bottom, y);
  }
  return { label, found };
}

function findMarkers(image) {
  const { label, found } = blobs(image);
  const out = [];
  for (const [l, b] of found) {
    const [w, h] = [b.right - b.left + 1, b.bottom - b.top + 1];
    if (w < 12 || h < 12 || w > 2.2 * h || h > 2.2 * w) continue;
    if (b.area < w * h * 0.22) continue; // a moldura é grossa; a de um círculo com a letra dentro, não
    const [cx, cy] = [(b.left + b.right) / 2, (b.top + b.bottom) / 2];
    const inner = label[Math.round(cy) * image.width + Math.round(cx)];
    if (!inner || inner === l) continue;
    const c = found.get(inner);
    const [x, y] = [c.sx / c.area, c.sy / c.area];
    const [rw, rh] = [(c.right - c.left + 1) / w, (c.bottom - c.top + 1) / h];
    if (Math.abs(x - cx) > w * 0.12 || Math.abs(y - cy) > h * 0.12) continue;
    if (rw < 0.25 || rw > 0.65 || rh < 0.25 || rh > 0.65 || c.area < b.area * 0.18 || c.area > b.area * 0.75) continue;
    out.push({ x, y, size: Math.sqrt(w * h) });
  }
  return out.sort((a, b) => b.size - a.size).slice(0, 16);
}

// solve resolve um sistema de equações lineares; cada linha acaba no resultado.
function solve(m) {
  const n = m.length;
  for (let i = 0; i < n; i++) {
    const best = m.slice(i).reduce((b, row, j) => (Math.abs(row[i]) > Math.abs(m[b][i]) ? i + j : b), i);
    [m[i], m[best]] = [m[best], m[i]];
    for (let j = 0; j < n; j++) {
      if (j === i) continue;
      const f = m[j][i] / m[i][i];
      for (let k = i; k <= n; k++) m[j][k] -= f * m[i][k];
    }
  }
  return m.map((row, i) => row[n] / row[i]);
}

// project faz a conta que leva um ponto do cartão ao ponto da foto.
function project(from, to) {
  const m = from.flatMap(([x, y], i) => [[x, y, 1, 0, 0, 0, -x * to[i].x, -y * to[i].x, to[i].x], [0, 0, 0, x, y, 1, -x * to[i].y, -y * to[i].y, to[i].y]]);
  const [a, b, c, d, e, f, g, h] = solve(m);
  return (x, y) => {
    const w = g * x + h * y + 1;
    return [(a * x + b * y + c) / w, (d * x + e * y + f) / w];
  };
}

// inkAt devolve quanto escuro há num ponto do cartão: 0 é papel, 1 é preto.
const inkAt = ({ data, width, height }, map) => (x, y) => {
  const [px, py] = map(x, y);
  const [x0, y0] = [Math.floor(px), Math.floor(py)];
  if (x0 < 0 || y0 < 0 || x0 >= width - 1 || y0 >= height - 1) return 0;
  const [fx, fy, i] = [px - x0, py - y0, y0 * width + x0];
  return 1 - ((data[i] * (1 - fx) + data[i + 1] * fx) * (1 - fy) + (data[i + width] * (1 - fx) + data[i + width + 1] * fx) * fy);
};

// O papel em curva desvia o código para cima ou para baixo, e no cartão em pé também para os lados.
const slips = [0, 0.7, -0.7, 1.4, -1.4, 2.1, -2.1];
const codeSlips = [...slips.map((dy) => [0, dy]), ...slips.slice(1, 5).flatMap((dx) => slips.slice(0, 5).map((dy) => [dx, dy]))];

function readCode(ink, codeCells) {
  for (const [dx, dy] of codeSlips) {
    const dark = codeCells.map((c) => {
      let sum = 0;
      for (const u of [0.3, 0.5, 0.7]) for (const v of [0.3, 0.5, 0.7]) sum += ink(c.x + dx + u * c.width, c.y + dy + v * c.height);
      const x = c.x + dx + c.width / 2; // o papel por cima e por baixo: pode haver uma sombra a meio do código
      const paper = Math.min(0.8, (ink(x, c.y + dy - 1.3) + ink(x, c.y + dy + c.height + 1.3)) / 2);
      return (sum / 9 - paper) / (1 - paper);
    });
    const [low, high] = [Math.min(...dark), Math.max(...dark)];
    if (high - low < 0.35) continue;
    const middle = (low + high) / 2;
    if (dark.some((d) => Math.abs(d - middle) < (high - low) * 0.08)) continue;
    const number = decode(dark.map((d) => Number(d > middle)));
    if (number !== null) return { number, black: at(dark.filter((d) => d > middle), 0.5) };
  }
  return null;
}

const turns = Array.from({ length: 16 }, (_, i) => [Math.cos(i * Math.PI / 8), Math.sin(i * Math.PI / 8)]);
// paperAt é o papel à volta de um círculo. Tira os pontos mais escuros: são riscos ou o círculo do lado.
function paperAt(ink, { x, y }) {
  const around = turns.map(([c, s]) => ink(x + c * (radius + 1), y + s * (radius + 1))).sort((a, b) => a - b).slice(0, 12);
  return Math.min(0.8, around.reduce((a, b) => a + b, 0) / around.length);
}

// unevenOf diz quanto varia o branco do papel num círculo e à volta dele. Varia muito na
// borda de uma sombra, e aí o papel pode parecer tinta.
const unevenOf = ({ light, width, height }, map) => ({ x, y }) => {
  const around = turns.map(([c, s]) => map(x + c * (radius + 1), y + s * (radius + 1))).map(([px, py]) => light[clamp(Math.round(py), 0, height - 1) * width + clamp(Math.round(px), 0, width - 1)]);
  return 1 - Math.min(...around) / Math.max(...around);
};

const dots = [];
for (let y = -2.1; y <= 2.11; y += 0.35) for (let x = -2.1; x <= 2.11; x += 0.35) if (x * x + y * y <= 4.5) dots.push([x, y]);

// settle procura o desvio com que os círculos impressos de uma linha batem certo.
function settle(ink, options, [px, py], reach) {
  let best = { score: -1 };
  for (let dy = -reach; dy <= reach + 0.01; dy += 0.2) {
    for (let dx = -reach; dx <= reach + 0.01; dx += 0.2) {
      let score = 0;
      for (const o of options) for (const [c, s] of turns) score += ink(o.x + px + dx + c * radius, o.y + py + dy + s * radius) - ink(o.x + px + dx + c * (radius + 0.9), o.y + py + dy + s * (radius + 0.9));
      score = score / options.length / 16 - 0.012 * (dx * dx + dy * dy);
      if (score > best.score) best = { score, shift: [px + dx, py + dy] };
    }
  }
  return best;
}

// byRow acerta cada linha de círculos pela de cima e pelas vizinhas.
function byRow(ink, questions) {
  let last = [0, 0];
  for (const q of questions) {
    if (!q.row) last = [0, 0];
    Object.assign(q, settle(ink, q.options, last, q.row ? 1 : 2));
    last = q.shift ?? last;
  }
  const middle = (q, i) => at(questions.filter((o) => o.column === q.column && Math.abs(o.row - q.row) <= 1 && o.shift).map((o) => o.shift[i]), 0.5);
  for (const q of questions) {
    const [dx, dy] = q.shift ? [middle(q, 0), middle(q, 1)] : [0, 0];
    for (const o of q.options) Object.assign(o, { x: o.x + dx, y: o.y + dy });
  }
}

const ringScore = (ink, x, y) => turns.reduce((s, [c, d]) => s + ink(x + c * radius, y + d * radius) - ink(x + c * (radius + 0.9), y + d * (radius + 0.9)), 0) / 16;

// byPage acerta uma página inteira. As alternativas vão de um lado ao outro da folha, e a
// curva do papel desvia cada uma de sua maneira: junta os desvios de todas numa só curva.
function byPage(ink, questions) {
  const { width, height } = paper;
  const terms = (o) => {
    const [x, y] = [(o.x / width) * 2 - 1, (o.y / height) * 2 - 1];
    return [1, x, y, x * x, x * y, y * y];
  };
  const seen = questions.flatMap((q) => q.options).map((o) => ({ ...settle(ink, [o], [0, 0], 2.8), terms: terms(o), weight: 1 })).filter((s) => s.score > 0.1);
  let bend = [0, 1].map(() => [0, 0, 0, 0, 0, 0]);
  const shiftAt = (t, i) => t.reduce((sum, v, j) => sum + v * bend[i][j], 0);
  if (seen.length >= 12) {
    for (let round = 0; round < 6; round++) { // os que ficam longe da curva contam cada vez menos
      bend = [0, 1].map((i) => solve(Array.from({ length: 6 }, (_, a) => [...Array.from({ length: 6 }, (__, b) => seen.reduce((s, o) => s + o.weight * o.terms[a] * o.terms[b], a === b ? 0.05 : 0)), seen.reduce((s, o) => s + o.weight * o.terms[a] * o.shift[i], 0)])));
      for (const o of seen) o.weight = 1 / (1 + (Math.hypot(shiftAt(o.terms, 0) - o.shift[0], shiftAt(o.terms, 1) - o.shift[1]) / 0.3) ** 2);
    }
  }
  for (const q of questions) {
    for (const o of q.options) {
      const t = terms(o);
      Object.assign(o, { x: o.x + shiftAt(t, 0), y: o.y + shiftAt(t, 1) });
    }
    q.score = q.options.reduce((s, o) => s + ringScore(ink, o.x, o.y), 0) / q.options.length;
  }
}

function readAnswers(ink, unevenAt, black, questions, whole) {
  (whole ? byPage : byRow)(ink, questions);
  for (const q of questions) {
    for (const o of q.options) {
      const paper = paperAt(ink, o);
      o.dark = (dots.reduce((sum, [x, y]) => sum + ink(o.x + x, o.y + y), 0) / dots.length - paper) / (1 - paper);
      o.uneven = unevenAt(o) / (1 - paper);
    }
  }
  // A letra impressa também escurece: desconta-se o que mostram os círculos mais limpos.
  // As linhas do professor comparam-se à parte: têm outro fundo.
  const teachers = (q) => q.kind === "points";
  for (const teacher of [false, true]) {
    const all = questions.filter((q) => teachers(q) === teacher).flatMap((q) => q.options);
    const usualClean = at(all.map((x) => x.dark), 0.2);
    for (const o of all) {
      const same = all.filter((x) => x.letter === o.letter);
      // Se quase todos marcaram a mesma letra, ela não pode passar por limpa.
      const clean = Math.min(at(same.map((x) => x.dark), 0.2), usualClean + 0.05);
      o.ink = Math.max(0, (o.dark - clean) / Math.max(0.2, black - clean));
      o.sure = o.ink - o.uneven / Math.max(0.2, black - clean); // o que fica mesmo que a sombra explique o resto
    }
  }
  // Cada pessoa carrega à sua maneira: os limites seguem a força das marcas do aluno, e à parte as do professor.
  const bounds = (teacher) => {
    const strong = questions.filter((q) => teachers(q) === teacher).map((q) => Math.max(...q.options.map((o) => o.ink))).filter((v) => v > limits.high);
    const usual = strong.length > 2 ? at(strong, 0.5) : 0;
    return [Math.max(limits.low, usual * limits.lowShare), Math.max(limits.high, usual * limits.highShare)];
  };
  const [student, teacher] = [bounds(false), bounds(true)];
  return questions.map((q) => {
    const [low, high] = teachers(q) ? teacher : student;
    const most = Math.max(...q.options.map((o) => o.ink));
    const chosen = q.options.filter((o) => o.ink >= high).map((o) => o.letter);
    // Duas marcas de força muito diferente: uma pode ser sombra ou meio apagada.
    const unsure = q.options.some((o) => o.ink >= low && (o.ink < Math.max(high, most * limits.alike) || o.sure < low)) || q.score < 0.06;
    return { state: unsure ? "doubt" : chosen.length > 1 ? "many" : chosen.length ? "one" : "blank", chosen, marks: chosen.join(""), options: q.options.map(({ letter, x, y, ink: i }) => ({ letter, x, y, ink: i })) };
  });
}

function* fours(list) {
  for (let a = 0; a < list.length; a++) for (let b = a + 1; b < list.length; b++) for (let c = b + 1; c < list.length; c++) for (let d = c + 1; d < list.length; d++) yield [list[a], list[b], list[c], list[d]];
}

const ways = [...Object.values(forms), frame, leaf].flatMap((form) => [0, 1, 2, 3].map((turn) => [turn, form]));

// read lê todas as folhas da foto. find recebe o número que vem no código e o formato, e
// diz onde estão os cantos e os grupos de círculos dessa folha, ou null se não a conhecer.
export function read(gray, find) {
  const image = lighten(gray);
  const markers = findMarkers(image);
  const cards = [];
  const used = new Set();
  for (const four of fours(markers)) {
    if (four.some((m) => used.has(m))) continue;
    const sizes = four.map((m) => m.size);
    if (Math.max(...sizes) > 3 * Math.min(...sizes)) continue;
    const [cx, cy] = [four.reduce((s, m) => s + m.x, 0) / 4, four.reduce((s, m) => s + m.y, 0) / 4];
    const round = [...four].sort((a, b) => Math.atan2(a.y - cy, a.x - cx) - Math.atan2(b.y - cy, b.x - cx));
    const bends = round.map((p, i) => {
      const [q, r] = [round[(i + 1) % 4], round[(i + 2) % 4]];
      return (q.x - p.x) * (r.y - q.y) - (q.y - p.y) * (r.x - q.x);
    });
    if (bends.some((v) => v <= 0)) continue;
    // Os lados têm de 4 marcas de comprido, no quadro mais baixo, a 31, numa folha A4. A folga é para as fotos tortas.
    const usual = sizes.reduce((s, v) => s + v, 0) / 4;
    const sides = round.map((p, i) => Math.hypot(round[(i + 1) % 4].x - p.x, round[(i + 1) % 4].y - p.y) / usual);
    if (Math.min(...sides) < 3 || Math.max(...sides) > 45) continue;
    for (const [turn, form] of ways) {
      const order = round.map((_, i) => round[(i + turn) % 4]);
      const code = readCode(inkAt(image, project(form.corners, order)), form.codeCells);
      const sheet = code && find(code.number, form);
      if (!sheet) continue;
      const map = project(sheet.corners, order); // a altura do quadro só se sabe depois do código
      const answers = readAnswers(inkAt(image, map), unevenOf(image, map), code.black, sheet.groups.map((g) => ({ ...g, options: g.options.map((o) => ({ ...o })) })), form.whole);
      cards.push({ number: code.number, form, groups: sheet.groups, corners: order.map(({ x, y }) => [x, y]), scale: Math.min(...sizes) / marker,
        answers: answers.map((a) => ({ ...a, options: a.options.map((o) => ({ ...o, at: map(o.x, o.y) })) })) });
      four.forEach((m) => used.add(m));
      break;
    }
  }
  return { cards, markers: markers.length };
}

export const longest = 2000; // pontos do lado maior: chega para ler, e é rápido

// toGray passa uma fotografia a tons de cinzento, no tamanho em que se lê.
export async function toGray(blob) {
  const picture = await createImageBitmap(blob, { imageOrientation: "from-image" });
  const scale = Math.min(1, longest / Math.max(picture.width, picture.height));
  const [width, height] = [Math.round(picture.width * scale), Math.round(picture.height * scale)];
  const canvas = Object.assign(document.createElement("canvas"), { width, height });
  const context = canvas.getContext("2d", { willReadFrequently: true });
  context.imageSmoothingQuality = "high";
  context.drawImage(picture, 0, 0, width, height);
  picture.close();
  const { data } = context.getImageData(0, 0, width, height);
  const gray = new Uint8Array(width * height);
  for (let i = 0; i < gray.length; i++) gray[i] = (data[i * 4] * 77 + data[i * 4 + 1] * 150 + data[i * 4 + 2] * 29) >> 8;
  return { data: gray, width, height, canvas };
}
