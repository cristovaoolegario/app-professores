// Fotografias de faz de conta: uma folha preenchida, torta, com sombra, curva,
// desfoque e ruído. Servem para apanhar erros do leitor; não provam que ele lê fotos a sério.
import { draw, forms } from "./cartao.js";
import { dice, questions, truth, ways } from "./ensaio.js";

const dots = 9; // pontos por milímetro na folha desenhada
const teacher = "Caneta vermelha"; // com que o professor dá os pontos

// fill desenha a folha e marca nela o que list pede, um por grupo de círculos.
async function fill({ svg, size, groups }, { way: student, list }, random) {
  const url = URL.createObjectURL(new Blob([svg], { type: "image/svg+xml" }));
  const picture = new Image();
  picture.src = url;
  await picture.decode();
  URL.revokeObjectURL(url);
  const canvas = Object.assign(document.createElement("canvas"), { width: size.width * dots, height: size.height * dots });
  const c = canvas.getContext("2d", { willReadFrequently: true });
  c.drawImage(picture, 0, 0, canvas.width, canvas.height);
  c.scale(dots, dots);
  c.lineCap = "round";
  const [pen, black, pencil, cross] = ways;
  const line = (points, width, colour) => {
    c.beginPath();
    points.forEach(([x, y]) => c.lineTo(x, y));
    Object.assign(c, { lineWidth: width, strokeStyle: colour });
    c.stroke();
  };
  const near = (v) => (random() - 0.5) * 2 * v;
  const mark = (o, way) => {
    const [x, y] = [o.x + near(0.5), o.y + near(0.5)];
    const colour = { [pen]: "#2438a8", [black]: "#1a1a1e", [pencil]: "rgb(70 70 74 / 0.8)", [cross]: "#2438a8", [teacher]: "#b3261e" }[way] ?? "rgb(95 95 100 / 0.5)";
    if (way === cross) {
      const r = 1.9 + near(0.5);
      line([[x - r, y - r + near(0.4)], [x + r, y + r]], 0.55 + random() * 0.3, colour);
      line([[x + r, y - r], [x - r + near(0.4), y + r]], 0.55 + random() * 0.3, colour);
      return;
    }
    const zigzag = [];
    const r = 2.1 + near(0.45);
    for (let i = 0; i <= 13; i++) {
      const v = -r + (2 * r * i) / 13;
      const half = Math.sqrt(Math.max(0, r * r - v * v)) + near(0.35);
      zigzag.push([x + (i % 2 ? half : -half), y + v]);
    }
    line(zigzag, 0.5 + random() * 0.15, colour);
  };
  const erase = (o) => { // a borracha tira quase tudo
    c.fillStyle = `rgb(90 90 95 / ${0.03 + random() * 0.09})`;
    c.beginPath();
    c.arc(o.x + near(0.4), o.y + near(0.4), 2.5, 0, 7);
    c.fill();
  };
  groups.forEach((g, i) => g.options.forEach((o) => {
    const way = g.kind === "points" ? teacher : student;
    if ((list[i].chosen ?? [...list[i].marks]).includes(o.letter)) mark(o, way);
    if (list[i].erased === o.letter) (way.startsWith("Caneta") ? mark : erase)(o, way); // a caneta não se apaga
  }));
  return c.getImageData(0, 0, canvas.width, canvas.height);
}

// photo fotografa um cartão do ensaio. O cartão em pé fotografa-se com o celular em pé,
// com os mesmos pontos por milímetro.
export function photo(number, seed, hard, shape = "wide") {
  const form = forms[shape];
  const sheet = { svg: draw({ form, number, questions, title: "Ensaio de leitura" }), size: form.size, groups: form.place(questions) };
  const tall = shape === "tall";
  return shoot(sheet, truth(number), { seed: seed * 1000 + number, hard, tall, picture: tall ? [1200, 1600] : [1600, 1200] });
}

// shoot devolve um JPEG de qualquer folha. hard junta tudo o que corre mal numa sala de aula.
// view é o pedaço da folha no meio da foto; zooms, os pontos por milímetro das fotos boas e das más.
export async function shoot(sheet, marks, { seed, hard, tall, picture: [width, height], view, zooms = [[6.4, 0.9], [5, 1.6]] }) {
  const { size } = sheet;
  const { x: cx, y: cy } = view ?? { x: size.width / 2, y: size.height / 2 };
  const random = dice(seed);

  for (let i = 0; i < 5; i++) random();
  const near = (v) => (random() - 0.5) * 2 * v;
  const card = await fill(sheet, marks, random);
  const [least, more] = zooms[Number(hard)];
  let zoom = least + random() * more;
  const angle = near(hard ? 0.2 : 0.06) + (random() < 0.25 ? Math.PI : 0);
  const most = (hard ? 0.56 : 0.24) / Math.max(width, height); // a mesma inclinação, seja qual for o tamanho da foto
  const [tiltX, tiltY] = [near(most), near(most)];
  const curl = hard ? near(2.2) : near(0.5); // milímetros que o papel levanta a meio
  const along = tall && random() < 0.5; // o papel em pé tanto dobra ao comprido como ao largo
  const table = 60 + random() * 150;
  const light = 150 + random() * 90;
  const [lightX, lightY] = [near(0.35), near(0.35)];
  const shadow = hard && random() < 0.6 ? { at: near(500), slope: near(0.8), dark: 0.4 + random() * 0.25 } : null;
  const noise = hard ? 9 : 4;
  const [cos, sin] = [Math.cos(angle), Math.sin(angle)];
  // Quem fotografa recua até ver os quatro cantos.
  const outside = ([x, y]) => {
    const [a, b] = [(x - cx) * zoom, (y - cy) * zoom];
    const [u, v] = [cos * a - sin * b, sin * a + cos * b];
    const w = 1 / (1 - tiltX * u - tiltY * v);
    return Math.abs(u * w) > width / 2 || Math.abs(v * w) > height / 2;
  };
  while (sheet.corners?.some(([x, y]) => [-7, 7].some((d) => outside([x + d, y - 7]) || outside([x + d, y + 7])))) zoom *= 0.98;
  let out = new Float32Array(width * height);
  for (let y = 0; y < height; y++) {
    for (let x = 0; x < width; x++) {
      const [u, v] = [x - width / 2, y - height / 2];
      const w = 1 + (tiltX * u + tiltY * v);
      let px = (cos * u + sin * v) / zoom / w + cx;
      let py = (-sin * u + cos * v) / zoom / w + cy;
      if (along) px += curl * Math.sin((Math.PI * py) / size.height);
      else py += curl * Math.sin((Math.PI * px) / size.width);
      const [ix, iy] = [Math.round(px * dots), Math.round(py * dots)];
      let value = table + 14 * Math.sin(x / 9 + y / 70);
      if (ix >= 0 && iy >= 0 && ix < card.width && iy < card.height) {
        const i = (iy * card.width + ix) * 4;
        value = 12 + 0.93 * (card.data[i] * 0.3 + card.data[i + 1] * 0.59 + card.data[i + 2] * 0.11);
      }
      value *= (light / 255) * (1 + (lightX * u) / width + (lightY * v) / height);
      if (shadow) value *= 1 - shadow.dark * clamp01((v + shadow.slope * u - shadow.at) / 60 + 0.5);
      out[y * width + x] = value;
    }
  }
  for (let blur = Math.round(random() * (hard ? 3 : 1)); blur > 0; blur--) out = soften(out, width, height);
  const canvas = Object.assign(document.createElement("canvas"), { width, height });
  const c = canvas.getContext("2d");
  const image = c.createImageData(width, height);
  for (let i = 0; i < out.length; i++) {
    const v = out[i] + (random() + random() - 1) * noise * 1.6;
    image.data.set([v, v, v, 255], i * 4);
  }
  c.putImageData(image, 0, 0);
  return new Promise((resolve) => { canvas.toBlob(resolve, "image/jpeg", hard ? 0.6 : 0.85); });
}

const clamp01 = (v) => Math.min(1, Math.max(0, v));

function soften(from, width, height) {
  const out = new Float32Array(from.length);
  for (let y = 1; y < height - 1; y++) {
    for (let x = 1; x < width - 1; x++) {
      const i = y * width + x;
      out[i] = (from[i - width - 1] + from[i - width] + from[i - width + 1] + from[i - 1] + from[i] + from[i + 1] + from[i + width - 1] + from[i + width] + from[i + width + 1]) / 9;
    }
  }
  return out;
}
