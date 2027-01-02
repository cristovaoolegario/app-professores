// Põe uma prova em folhas A4, em SVG, e diz onde ficou cada círculo.
//
// As linhas quebram-se com as larguras da Arial escritas aqui, e não com as do aparelho:
// quem imprime no PC e quem lê no celular têm de chegar aos mesmos milímetros.
import { cell, corner, font, ring, strip, text } from "./cartao.js";
import { answersOf, box, call, drawCall, drawPoints, points } from "./quadro.js";

export const paper = { width: 210, height: 297 };
const edge = { left: 18, right: 192 };
const body = 25; // onde começa o texto de uma questão
const size = 4;
const line = 5;

// leaf é uma página com marcas em cada questão: os cantos são os da folha, e o código fica
// na linha entre os dois de cima, como no quadro.
export const leaf = {
  name: "Página",
  whole: true,
  corners: [[11, 11], [199, 11], [199, 286], [11, 286]],
  codeCells: Array.from({ length: 52 }, (_, i) => ({ x: (paper.width - 52 * cell.width) / 2 + i * cell.width, y: 11 - cell.height / 2, ...cell })),
};

// Larguras em milésimos do tamanho da letra. As letras com acento valem o mesmo que sem ele.
const widths = {};
for (const [width, letters] of [[191, "'"], [222, "ijl"], [278, " !,./:;I[]\\ft"], [333, "()-`r²³¹"], [355, '"'], [389, "*"], [400, "°"], [469, "^"], [500, "Jcksvxyz"], [556, "0123456789#$?_Labdeghnopqu"], [584, "+<=>−×÷"], [611, "FTZ"], [667, "&ABEKPSVXY"], [722, "CDHNRUw"], [778, "GOQ"], [833, "Mm"], [889, "%"], [944, "W"], [1015, "@"]]) for (const l of letters) widths[l] = width;
export const widthOf = (words, letter = size) => [...words.normalize("NFD").replace(/\p{M}/gu, "")].reduce((sum, c) => sum + (widths[c] ?? 600), 0) * letter / 1000;

// wrap quebra um texto em linhas que cabem em width.
export function wrap(words, width, letter = size) {
  const out = [""];
  for (const word of words.split(/[ \n\t]+/)) { // os espaços fixos não partem a linha
    const longer = out.at(-1) ? `${out.at(-1)} ${word}` : word;
    if (widthOf(longer, letter) <= width || !out.at(-1)) out[out.length - 1] = longer;
    else out.push(word);
  }
  return out;
}

const write = (lines, x, y) => lines.map((l, i) => text(x, y + i * line, size, l)).join("");
const worth = (points) => `${String(points / 100).replace(".", ",")} ${points < 200 ? "ponto" : "pontos"}`;

// options põe as alternativas lado a lado quando cabem, e senão em duas colunas ou uma.
// Com marcas, a letra vai dentro do círculo.
function options(q, y, group) {
  const texts = q.options.map((o, i) => (group ? o.text : `${"ABCDE"[i]}) ${o.text}`));
  const before = group ? 8 : 0;
  const most = Math.max(...texts.map((t) => widthOf(t))) + before + 5;
  const room = edge.right - body;
  const columns = [texts.length, 2, 1].find((n) => n * most <= room) ?? 1;
  const circles = [];
  let svg = "";
  for (let i = 0; i < texts.length; i += columns) {
    const row = texts.slice(i, i + columns).map((t) => wrap(t, room / columns - before));
    row.forEach((lines, j) => {
      const x = body + (j * room) / columns;
      if (group) circles.push({ letter: group.letters[i + j], x: x + 3, y: y - 1.3 });
      svg += write(lines, x + before, y);
    });
    y += Math.max(...row.map((l) => l.length)) * line + (group ? 3 : 1);
  }
  return { svg: svg + circles.map(ring).join(""), y, groups: group ? [{ ...group, options: circles }] : [] };
}

// question devolve o desenho de uma questão a começar em y, onde acaba e os círculos que
// tem. marks são os grupos de círculos a pôr nela; sem eles, sai uma questão simples. Com
// blanks, cada frase de verdadeiro ou falso leva um espaço para a letra.
function question(q, n, y, marks, blanks) {
  const head = wrap(q.text, edge.right - body - 20);
  const groups = [];
  let svg = text(edge.left, y, size, `${n}.`, 'font-weight="700"') + write(head, body, y) + text(edge.right, y, 3.2, worth(q.points), 'text-anchor="end" fill="#444"');
  y += head.length * line + (marks.length ? 2.4 : 1.4);
  if (q.kind === "choice") {
    const list = options(q, y, marks[0]);
    svg += list.svg;
    groups.push(...list.groups);
    y = list.y;
  } else if (q.kind === "tf") {
    q.options.forEach((o, i) => {
      const group = marks[i] && { ...marks[i], options: marks[i].letters.map((letter, j) => ({ letter, x: body + 3 + j * 7.4, y: y - 1.3 })) };
      if (group) groups.push(group);
      const x = body + (group ? 16 : 0);
      const lines = wrap(`${blanks ? "(\u00a0\u00a0\u00a0\u00a0) " : ""}${"abcdefgh"[i]}) ${o.text}`, edge.right - x);
      svg += (group ? group.options.map(ring).join("") : "") + write(lines, x, y);
      y += lines.length * line + (group ? 2.6 : 1);
    });
  } else {
    for (let i = 0; i < q.lines; i++, y += 7.5) svg += `<path d="M${body} ${y + 3.5}H${edge.right}" stroke="#000" stroke-width=".2"/>`;
    for (const mark of marks) {
      const group = points(mark, body + 4.5, y + 9);
      groups.push(group);
      svg += drawPoints(group);
      y += 14;
    }
  }
  return { svg, y: y + 4, groups };
}

const rule = (x1, x2, y) => `<path d="M${x1} ${y}H${x2}" stroke="#000" stroke-width=".25"/>`;

function head({ school, about, title }, y, right) {
  return text(edge.left, y, 4.2, school, 'font-weight="700"') + text(edge.right, y, 3.8, about, 'text-anchor="end"')
    + text(edge.left, y + 10, 5.6, title, 'font-weight="700"') + text(edge.left, y + 20, 3.8, "Nome") + rule(31, right, y + 20.6);
}

// Cada maneira de corrigir começa as páginas à sua maneira. start devolve a página e onde
// começam as questões; bottom é até onde elas podem ir.
const ways = {
  box: {
    bottom: 284,
    start(exam, number, page) {
      if (page) return { parts: [], y: 20 };
      const answers = box(exam, number, 15, 46);
      return answers && { parts: [head(exam, 20, edge.right), answers.svg], y: 46 + answers.height + 9, number, corners: answers.corners, groups: answers.groups };
    },
  },
  // Para corrigir à mão: sem círculos nem código.
  hand: {
    bottom: 284,
    start(exam, number, page) {
      if (page) return { parts: [], y: 20 };
      const more = text(132, 40, 3.8, "Nº") + rule(138, 152, 40.6) + text(158, 40, 3.8, "Nota") + rule(167, edge.right, 40.6);
      return { parts: [head(exam, 20, 126), more], y: 54 };
    },
  },
  // As folhas podem separar-se: cada uma leva o seu código e o número da chamada.
  marks: {
    bottom: 275,
    start(exam, number, page) {
      const [x, y] = [126, page ? 31 : 44];
      const groups = call(x, y);
      const top = page ? text(edge.left, 25, 4.2, `${exam.title}, página ${page + 1}`, 'font-weight="700"') + text(edge.left, 36, 3.8, "Nome") + rule(31, 112, 36.6) : head(exam, 24, 112);
      return { parts: [...leaf.corners.map((c) => corner(c)), strip(number + page, leaf.codeCells), top, drawCall(x, y, groups)], y: y + 18, number: number + page, corners: leaf.corners, groups };
    },
  },
};

// layOut devolve as páginas: o desenho de cada uma e, nas que se fotografam, o número do
// código, os cantos e os grupos de círculos. As páginas da mesma prova têm números seguidos.
// Devolve null se o quadro não levar as respostas.
export function layOut(exam, number, mode) {
  const { bottom, start } = ways[mode];
  const pages = [start(exam, number, 0)];
  if (!pages[0]) return null;
  const blanks = mode === "hand";
  const marks = mode === "marks" ? answersOf(exam.questions, exam.paperPoints) : [];
  let { y } = pages[0];
  let empty = true;
  exam.questions.forEach((q, i) => {
    const own = marks.filter((g) => g.question === i);
    let block = question(q, i + 1, y, own, blanks);
    if (block.y - 4 > bottom && !empty) { // uma questão não se parte ao meio
      pages.push(start(exam, number, pages.length));
      block = question(q, i + 1, pages.at(-1).y, own, blanks);
    }
    pages.at(-1).parts.push(block.svg);
    pages.at(-1).groups?.push(...block.groups);
    ({ y } = block);
    empty = false;
  });
  return pages.map(({ parts, ...page }, i) => ({ ...page, size: paper, svg: `<svg xmlns="http://www.w3.org/2000/svg" width="${paper.width}mm" height="${paper.height}mm" viewBox="0 0 ${paper.width} ${paper.height}" ${font}>
<rect width="${paper.width}" height="${paper.height}" fill="#fff"/>
${parts.join("\n")}
${pages.length > 1 ? text(paper.width / 2, 291, 3, `${i + 1} de ${pages.length}`, 'text-anchor="middle"') : ""}
</svg>` }));
}
