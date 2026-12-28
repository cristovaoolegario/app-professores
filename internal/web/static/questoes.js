// As questões de uma prova e como ficam no papel. A ordem da versão B e as
// respostas são as mesmas de internal/exam, que escreve os arquivos do Word.
import { h } from "./dom.js";
import { plain } from "./notas.js";

// lines e solid são os traços do desenho de cada tipo.
export const kinds = {
  choice: { name: "Múltipla escolha", about: "O aluno marca uma letra", most: 5, add: "Adicionar alternativa",
    lines: "M26 12h28M26 22h22M26 32h26M14 9a3 3 0 1 0 .1 0M14 29a3 3 0 1 0 .1 0", solid: "M14 19a3 3 0 1 0 .1 0" },
  open: { name: "Aberta", about: "O aluno escreve nas linhas", lines: "M10 12h44M10 22h44M10 32h26" },
  tf: { name: "Verdadeiro ou falso", about: "V ou F em cada frase", most: 8, add: "Adicionar frase",
    lines: "M9 10l4 9 4-9M10 27v9M10 27h6M10 31h5M26 15h28M26 32h22" },
  fill: { name: "Completar", about: "Uma palavra ou número que falta", lines: "M10 22h8M46 22h8M24 28h16" },
  match: { name: "Associar", about: "Ligar duas colunas", most: 8, add: "Adicionar par", lines: "M14 12L50 32M14 22L50 12M14 32L50 22",
    solid: [12, 22, 32].map((y) => `M12 ${y}a2 2 0 1 0 4 0a2 2 0 1 0-4 0M48 ${y}a2 2 0 1 0 4 0a2 2 0 1 0-4 0`).join("") },
};

const blank = (n, more = () => ({})) => Array.from({ length: n }, (_, i) => ({ text: "", ...more(i) }));

// fresh é uma questão nova, por escrever.
export const fresh = (kind, points) => ({ kind, points, text: "", answer: "", lines: 0, solution: "", options: [], ...{
  choice: { options: blank(4, (i) => ({ right: i === 0 })) },
  open: { lines: 4 },
  tf: { text: "Marque V nas frases verdadeiras e F nas falsas.", options: blank(3, () => ({ right: true })) },
  match: { text: "Ligue as duas colunas.", options: blank(3, () => ({ pair: "" })) },
}[kind] });

const half = (o) => !o.text?.trim() || !o.pair?.trim();

// tidy é a questão como se guarda: as linhas que ficaram vazias não contam.
export const tidy = (q) => ({ ...q, text: q.text.trim(), answer: q.answer.trim(), solution: q.solution.trim(),
  options: q.options.map((o) => Object.fromEntries(Object.entries(o).map(([k, v]) => [k, typeof v === "string" ? v.trim() : v])))
    .filter((o) => o.text || o.pair || (q.kind === "choice" && o.right)) });

// unfinished diz se ainda falta escrever alguma coisa para o aluno poder responder.
export function unfinished(question) {
  const { kind, text, answer, options } = tidy(question);
  if (!text) return true;
  if (kind === "choice") return options.length < 2 || options.some((o) => !o.text);
  if (kind === "tf") return !options.length;
  if (kind === "match") return options.length < 2 || options.some(half);
  return kind === "fill" && (!/_{2,}/.test(text) || !answer);
}

export const sumOf = (questions) => questions.reduce((sum, q) => sum + q.points, 0);

// "1,5 ponto", "2 pontos"
export const pointsText = (value) => `${plain(value)} ${value < 200 ? "ponto" : "pontos"}`;

// balance compara os pontos das questões com o que a prova vale.
export function balance(worth, total) {
  if (total === worth) return { text: "Fecha a prova", kind: "even" };
  const left = Math.abs(worth - total);
  if (total > worth) return { text: `Passa ${pointsText(left)}`, kind: "over" };
  return { text: `${left < 200 ? "Falta" : "Faltam"} ${pointsText(left)}`, kind: "short" };
}

const letter = (i) => "ABCDEFGH"[i];
const turn = (list, by) => list.map((_, i) => list[(i + by) % list.length]);
// Alternativas que falam das outras, como "todas as anteriores": a ordem fica.
const positional = /anterior|acima|abaixo|alternativa|\b[a-e] e [a-e]\b/i;

// versionB são as mesmas questões por outra ordem. from é a questão na versão A.
export const versionB = (questions) => turn(questions.map((q, from) => ({ q, from })), Math.floor(questions.length / 2)).map(({ q, from }) => ({
  from, q: ["choice", "tf"].includes(q.kind) && !q.options.some((o) => positional.test(o.text)) ? { ...q, options: turn(q.options, 1) } : q }));

function answerOf(q) {
  if (q.kind === "choice") return letter(q.options.findIndex((o) => o.right)) ?? "";
  if (q.kind === "tf") return q.options.map((o) => (o.right ? "V" : "F")).join(", ");
  if (q.kind === "match") return q.options.map((o) => `${o.text} com ${o.pair}`).join("; ");
  return q.answer;
}

export const views = [["prova", "Prova"], ["versao-b", "Versão B"], ["gabarito", "Gabarito"]];

// paper desenha uma das folhas. current é a questão que se está a escrever.
export function paper({ school, about, topic, questions, view, current }) {
  const key = view === "gabarito";
  const b = versionB(questions);
  const list = view === "versao-b" ? b : questions.map((q, from) => ({ q, from }));
  const line = (label, text) => h("p", {}, h("strong", {}, label), text);
  const forStudent = (q) => {
    const right = turn(q.options, view === "versao-b" && q.options.length > 2 ? 2 : 1);
    return [q.options.map((o, i) => (q.kind === "match" ? h("div", { class: "link-row" }, h("p", {}, `${o.text} •`), h("p", {}, `• ${right[i].pair}`))
      : h("p", {}, `${q.kind === "choice" ? `(${letter(i)})` : "(\u00a0\u00a0\u00a0)"} ${o.text}`))),
    Array.from({ length: q.lines }, () => h("div", { class: "blank" }))];
  };
  const forTeacher = (q, i) => {
    const at = b.findIndex((x) => x.from === i);
    return [line("Resposta: ", answerOf(q)),
      line("", `Na versão B é a questão ${at + 1}${["choice", "tf"].includes(q.kind) ? `, resposta ${answerOf(b[at].q)}` : ""}`),
      q.solution && line("Resolução: ", q.solution),
      q.kind === "choice" && q.options.map((o, j) => !o.right && o.mistake && line(`Marcou ${letter(j)}: `, o.mistake))];
  };
  const mark = h("span", {}, key ? "Só para o professor" : view === "versao-b" ? "Versão B" : "Versão A");
  return h("article", { class: "paper", "aria-label": "Como fica no papel" },
    h("p", { class: "ends" }, school ? h("strong", {}, school) : h("span", {}, about), " ", mark), school && h("p", {}, about),
    h("p", { class: "title" }, `${key ? "Gabarito" : "Prova"}: ${topic}`),
    !key && h("p", { class: "name" }, h("span", {}, "Nome "), h("span", {}, "Nº "), h("span", {}, "Nota ")),
    list.map(({ q, from }, i) => h("div", { class: from === current ? "question current" : "question" },
      h("p", {}, h("strong", {}, `${i + 1}.`), ` ${q.kind === "fill" ? q.text.replace(/_{2,}/g, "____________") : q.text} (${pointsText(q.points).replace(" ", "\u00a0")})`),
      key ? forTeacher(q, from) : forStudent(q))));
}

export function drawing({ lines, solid = "" }) {
  const ns = "http://www.w3.org/2000/svg";
  const svg = document.createElementNS(ns, "svg");
  svg.setAttribute("viewBox", "0 0 64 44");
  svg.setAttribute("aria-hidden", "true");
  for (const [d, kind] of [[lines, "lines"], [solid, "solid"]]) {
    const path = document.createElementNS(ns, "path");
    path.setAttribute("d", d);
    path.setAttribute("class", kind);
    svg.append(path);
  }
  return svg;
}
