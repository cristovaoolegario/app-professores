// O quadro de respostas que vai na primeira página da prova, depois do cabeçalho. A altura
// segue o que a prova tem. Serve fotocopiado: quem o preencheu sabe-se pelo número da chamada.
import { cell, corner, ring, strip, text } from "./cartao.js";

const width = 180;
const pitch = { question: 7.4, digit: 6.6, row: 8 };
const columns = [18, 67]; // o primeiro círculo de cada coluna de questões
const right = 109; // o primeiro círculo do número da chamada e dos pontos
const first = 20;
export const mostRows = 10; // de questões: com duas colunas, 20 respostas

const cornersAt = (height) => [[7, 7], [width - 7, 7], [width - 7, height - 7], [7, height - 7]];

// O código fica na linha entre os dois cantos de cima. Por isso o leitor encontra-o sem
// saber a altura: aqui serve uma qualquer.
export const frame = {
  name: "Quadro",
  corners: cornersAt(68),
  codeCells: Array.from({ length: 52 }, (_, i) => ({ x: (width - 52 * cell.width) / 2 + i * cell.width, y: 7 - cell.height / 2, ...cell })),
};

const comma = (n) => String(n).replace(".", ",");

// pointSteps são os pontos que o professor pode marcar: de zero ao valor da questão, até
// sete círculos. Devolve null se não houver um passo redondo; esses pontos dão-se no app.
export function pointSteps(points) {
  for (const step of [0.5, 1, 2, 5, 10]) if (Number.isInteger(points / step) && points / step <= 6) return Array.from({ length: points / step + 1 }, (_, i) => comma(i * step));
  return null;
}

// answersOf diz que grupos de círculos uma prova pede: um por questão de marcar, um por
// frase de verdadeiro ou falso e, com paperPoints, um por questão aberta.
export function answersOf(questions, paperPoints) {
  return questions.flatMap((q, i) => {
    const group = { kind: "answer", question: i, label: String(i + 1) };
    if (q.kind === "choice") return [{ ...group, letters: [..."ABCDE"].slice(0, q.options.length) }];
    if (q.kind === "tf") return q.options.map((_, j) => ({ ...group, item: j, label: `${i + 1}${"abcdefgh"[j]}`, letters: ["V", "F"] }));
    const letters = paperPoints && pointSteps(q.points / 100);
    return letters ? [{ ...group, kind: "points", letters }] : [];
  });
}

const spread = (letters, x, y, step) => letters.map((letter, i) => ({ letter, x: x + i * step, y }));
export const digits = [..."0123456789"];

// call são as duas filas do número da chamada, com o primeiro círculo em x, y.
export function call(x, y) {
  return ["dezena", "unidade"].map((label, row) => ({ kind: "call", label, row, options: spread(digits, x, y + row * 7.4, pitch.digit) }));
}
export const drawCall = (x, y, groups) => text(x - 3, y - 5, 3.4, "Número da chamada (ex.: 07)", 'font-weight="700"') + groups.flatMap((g) => g.options.map(ring)).join("");

// points é a linha cinzenta em que o professor dá os pontos de uma questão aberta.
export const pointsHeight = 15;
export const points = (group, x, y) => ({ ...group, options: spread(group.letters, x, y, pitch.question) });
export function drawPoints(group) {
  const [{ x, y }] = group.options;
  return `<rect x="${x - 4.5}" y="${y - 10}" width="${Math.max(56, group.options.length * pitch.question + 2)}" height="${pointsHeight - 1}" rx="1.5" fill="#e9e9e9"/>`
    + text(x - 2, y - 5.2, 3.2, `Só para o professor: questão ${group.label}`, 'font-weight="700"') + group.options.map(ring).join("");
}

// box faz o quadro de uma prova, com o canto de cima à esquerda em left, top. Devolve null
// quando as respostas não cabem: aí é melhor o cartão à parte.
export function box({ questions, paperPoints }, number, left, top) {
  const wanted = answersOf(questions, paperPoints);
  const answers = wanted.filter((g) => g.kind === "answer");
  const open = wanted.filter((g) => g.kind === "points");
  const rows = Math.max(3, Math.ceil(answers.length / 2), Math.ceil((16 + open.length * pointsHeight) / pitch.row) + 1);
  if (rows > mostRows) return null;
  const height = first + (rows - 1) * pitch.row + 16;
  const perColumn = Math.max(Math.ceil(answers.length / 2), Math.min(rows, answers.length, 5)); // poucas questões ficam numa só coluna
  const groups = [
    ...answers.map((g, i) => {
      const [column, row] = [Math.floor(i / perColumn), i % perColumn];
      return { ...g, column, row, options: spread(g.letters, left + columns[column], top + first + row * pitch.row, pitch.question) };
    }),
    ...call(left + right, top + first + 4).map((g) => ({ ...g, column: 2 })),
    ...open.map((g, i) => ({ ...points(g, left + right, top + first + 26 + i * pointsHeight), column: 2, row: 2 + i })),
  ];
  const corners = cornersAt(height).map(([x, y]) => [left + x, top + y]);
  const svg = [
    `<rect x="${left + 0.2}" y="${top + 0.2}" width="${width - 0.4}" height="${height - 0.4}" fill="none" stroke="#999" stroke-width=".25"/>`,
    ...corners.map((c) => corner(c)),
    strip(number, frame.codeCells.map((c) => ({ x: left + c.x, y: top + c.y }))),
    ...groups.filter((g) => g.kind === "answer").map((g) => text(g.options[0].x - 4.6, g.options[0].y + 1.3, 3.6, g.label, 'text-anchor="end" font-weight="700"') + g.options.map(ring).join("")),
    drawCall(left + right, top + first + 4, groups.filter((g) => g.kind === "call")),
    ...groups.filter((g) => g.kind === "points").map(drawPoints),
    text(left + width / 2, top + height - 5, 3.1, "Passe as respostas para aqui. Encha bem o círculo.", 'text-anchor="middle"'),
  ].join("\n");
  return { number, width, height, corners, groups, svg };
}
