// Põe uma prova em folhas A4, em SVG, e diz onde ficou cada círculo.
//
// As linhas quebram-se com as larguras da Arial escritas aqui, e não com as do aparelho:
// quem imprime no PC e quem lê no celular têm de chegar aos mesmos milímetros.
import { font, text } from "./cartao.js";
import { box } from "./quadro.js";

export const paper = { width: 210, height: 297 };
const edge = { left: 18, right: 192, top: 20, bottom: 284 };
const body = 25; // onde começa o texto de uma questão
const size = 4;
const line = 5;

// Larguras em milésimos do tamanho da letra. As letras com acento valem o mesmo que sem ele.
const widths = {};
for (const [width, letters] of [[191, "'"], [222, "ijl"], [278, " !,./:;I[]\\ft"], [333, "()-`r²³¹"], [355, '"'], [389, "*"], [400, "°"], [469, "^"], [500, "Jcksvxyz"], [556, "0123456789#$?_Labdeghnopqu"], [584, "+<=>−×÷"], [611, "FTZ"], [667, "&ABEKPSVXY"], [722, "CDHNRUw"], [778, "GOQ"], [833, "Mm"], [889, "%"], [944, "W"], [1015, "@"]]) for (const l of letters) widths[l] = width;
export const widthOf = (words, letter = size) => [...words.normalize("NFD").replace(/\p{M}/gu, "")].reduce((sum, c) => sum + (widths[c] ?? 600), 0) * letter / 1000;

// wrap quebra um texto em linhas que cabem em width.
export function wrap(words, width, letter = size) {
  const out = [""];
  for (const word of words.split(/\s+/)) {
    const longer = out.at(-1) ? `${out.at(-1)} ${word}` : word;
    if (widthOf(longer, letter) <= width || !out.at(-1)) out[out.length - 1] = longer;
    else out.push(word);
  }
  return out;
}

const write = (lines, x, y) => lines.map((l, i) => text(x, y + i * line, size, l)).join("");
const worth = (points) => `${String(points / 100).replace(".", ",")} ${points < 200 ? "ponto" : "pontos"}`;

// options põe as alternativas lado a lado quando cabem, e senão em duas colunas ou uma.
function options(q, y) {
  const texts = q.options.map((o, i) => `${"ABCDE"[i]}) ${o.text}`);
  const most = Math.max(...texts.map((t) => widthOf(t))) + 5;
  const room = edge.right - body;
  const columns = [texts.length, 2, 1].find((n) => n * most <= room) ?? 1;
  let svg = "";
  for (let i = 0; i < texts.length; i += columns) {
    const row = texts.slice(i, i + columns).map((t) => wrap(t, room / columns));
    svg += row.map((lines, j) => write(lines, body + j * room / columns, y)).join("");
    y += Math.max(...row.map((l) => l.length)) * line + 1;
  }
  return { svg, y };
}

// question devolve o desenho de uma questão a começar em y, e onde acaba.
function question(q, n, y) {
  const head = wrap(q.text, edge.right - body - 20);
  let svg = text(edge.left, y, size, `${n}.`, 'font-weight="700"') + write(head, body, y) + text(edge.right, y, 3.2, worth(q.points), 'text-anchor="end" fill="#444"');
  y += head.length * line + 1.4;
  if (q.kind === "choice") {
    const list = options(q, y);
    svg += list.svg;
    y = list.y;
  } else if (q.kind === "tf") {
    q.options.forEach((o, i) => {
      const lines = wrap(`${"abcdefgh"[i]}) ${o.text}`, edge.right - body);
      svg += write(lines, body, y);
      y += lines.length * line + 1;
    });
  } else {
    for (let i = 0; i < q.lines; i++, y += 7.5) svg += `<path d="M${body} ${y + 3.5}H${edge.right}" stroke="#000" stroke-width=".2"/>`;
  }
  return { svg, y: y + 4 };
}

function head({ school, about, title }) {
  const y = edge.top;
  return text(edge.left, y, 4.2, school, 'font-weight="700"') + text(edge.right, y, 3.8, about, 'text-anchor="end"')
    + text(edge.left, y + 10, 5.6, title, 'font-weight="700"')
    + text(edge.left, y + 20, 3.8, "Nome") + `<path d="M31 ${y + 20.6}H${edge.right}" stroke="#000" stroke-width=".25"/>`;
}

// layOut devolve as páginas: o desenho de cada uma e, nas que se fotografam, o número do
// código, os cantos e os grupos de círculos. Devolve null se o quadro não levar as respostas.
export function layOut(exam, number) {
  const answers = box(exam, number, 15, edge.top + 26);
  if (!answers) return null;
  const pages = [{ parts: [head(exam), answers.svg], number, corners: answers.corners, groups: answers.groups, box: answers }];
  let y = edge.top + 26 + answers.height + 9;
  exam.questions.forEach((q, i) => {
    let block = question(q, i + 1, y);
    if (block.y - 4 > edge.bottom && y > edge.top) { // uma questão não se parte ao meio
      pages.push({ parts: [] });
      block = question(q, i + 1, edge.top);
    }
    pages.at(-1).parts.push(block.svg);
    y = block.y;
  });
  return pages.map(({ parts, ...page }, i) => ({ ...page, size: paper, svg: `<svg xmlns="http://www.w3.org/2000/svg" width="${paper.width}mm" height="${paper.height}mm" viewBox="0 0 ${paper.width} ${paper.height}" ${font}>
<rect width="${paper.width}" height="${paper.height}" fill="#fff"/>
${parts.join("\n")}
${pages.length > 1 ? text(paper.width / 2, 291, 3, `${i + 1} de ${pages.length}`, 'text-anchor="middle"') : ""}
</svg>` }));
}
