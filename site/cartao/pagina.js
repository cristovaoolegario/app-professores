import { draw, forms } from "./cartao.js";
import { check, compare, find as findCard, questions, truth, ways } from "./ensaio.js";
import { read, toGray } from "./leitor.js";
import * as provas from "./provas.js";

const $ = (id) => document.getElementById(id);
const h = (tag, props, ...children) => {
  const el = Object.assign(document.createElement(tag), props);
  el.append(...children.flat());
  return el;
};

const asked = ({ marks, erased }) => (!marks.length ? "em branco" : [...marks].join(" e ")) + (erased ? ` (marcar ${erased} e apagar)` : "");

const drawing = (svg) => document.importNode(new DOMParser().parseFromString(svg, "image/svg+xml").documentElement, true);

function printCards() {
  const numbers = Array.from({ length: Number($("quantos").value) }, (_, i) => i + 1);
  const paper = $("papel");
  paper.replaceChildren(h("h2", {}, "O que marcar em cada cartão"), h("p", {}, "Nos cartões a caneta, onde diz “apagar”, risque a marca errada em vez de a apagar."),
    ...numbers.map((n) => {
      const { way, list } = truth(n);
      return h("div", { className: "task" }, h("h3", {}, `Cartão ${n}: ${way}`), h("ol", {}, list.map((q, i) => h("li", {}, h("b", {}, `${i + 1} `), asked(q)))));
    }));
  const half = numbers.length / 2;
  const chosen = $("formato").value;
  const parts = chosen === "both" ? [["tall", numbers.slice(0, half)], ["wide", numbers.slice(half)]] : [[chosen, numbers]];
  for (const [shape, list] of parts) for (let i = 0; i < list.length; i += 2) {
    const leaf = h("div", { className: `leaf ${shape}` });
    for (const number of list.slice(i, i + 2)) {
      leaf.append(drawing(draw({ form: forms[shape], number, questions, title: "Ensaio de leitura" })));
    }
    paper.append(leaf);
  }
}

const labels = { dezena: "Número da chamada, 1ª linha", unidade: "Número da chamada, 2ª linha" };

// printExam imprime uma lista do que marcar, se houver círculos, e uma cópia da prova por
// aluno. As cópias são todas iguais, como numa fotocópia.
function printExam() {
  const exam = Number($("prova").value);
  const pages = provas.sheets(exam, $("modo").value);
  const students = Array.from({ length: Number($("quantos").value) }, (_, i) => i + 1);
  const marked = pages.filter((p) => p.groups);
  const list = !marked.length ? [] : [h("h2", {}, `O que marcar: ${provas.exams[exam].name}`), h("p", {}, "Um aluno por cópia. Nas provas a caneta, onde diz “apagar”, risque a marca errada em vez de a apagar. Os pontos da linha cinzenta marca-os o professor."),
    ...students.map((n) => h("div", { className: "task" }, h("h3", {}, `Aluno ${String(n).padStart(2, "0")}: ${provas.truth(marked[0].number, n).way}`),
      h("p", {}, marked.flatMap((p, page) => provas.truth(p.number, n).list.flatMap((q, i) => {
        if (page && p.groups[i].kind === "call") return []; // é o mesmo em todas as páginas
        const points = p.groups[i].kind === "points";
        return [h("b", {}, `${labels[q.label] ?? (points ? `Pontos da ${q.label}` : q.label)}: `), `${asked({ marks: q.chosen, erased: q.erased })}. `];
      })))))];
  $("papel").replaceChildren(...list, ...students.flatMap(() => pages.map((p) => h("div", { className: "sheet" }, drawing(p.svg)))));
}

$("imprimir").addEventListener("click", () => {
  if ($("modo").value === "card") printCards();
  else printExam();
  print();
});

const choose = () => {
  const mode = $("modo").value;
  document.querySelectorAll("[data-modo]").forEach((el) => { el.hidden = !el.dataset.modo.split(" ").includes(mode); });
};
$("modo").addEventListener("change", choose);
provas.exams.forEach((e, i) => $("prova").append(h("option", { value: String(i) }, e.name)));
choose();

const find = (number, form) => findCard(number, form) ?? provas.find(number);

// judge diz que folha é, e compara-a com o que se pediu.
function judge(card) {
  if (card.form.place) return { card, name: `Cartão ${card.number}, ${card.form.name.toLowerCase()}`, kind: `Cartão ${card.form.name.toLowerCase()}`, way: truth(card.number).way, result: compare(card) };
  const student = provas.studentOf(card);
  const { exam: which, mode, page } = provas.about(card.number);
  const exam = provas.exams[which].name + (mode === "marks" ? `, página ${page + 1}` : "");
  const kind = { box: "Quadro na prova", marks: "Marcas em cada questão" }[mode];
  if (!student || student > provas.students) return { card, name: `${exam}, número da chamada por confirmar`, kind, way: "Sem número da chamada", result: { right: 0, doubt: 1, fixed: 0, wrong: [] } };
  const { way, list } = provas.truth(card.number, student);
  return { card, name: `${exam}, aluno ${String(student).padStart(2, "0")}`, kind, way, result: check(list, card.answers) };
}

// overlay desenha na foto o que o leitor viu.
function overlay(canvas, cards) {
  const c = canvas.getContext("2d");
  for (const card of cards) {
    c.lineWidth = 3;
    c.strokeStyle = "#1b3fb5";
    c.beginPath();
    card.corners.forEach(([x, y]) => c.lineTo(x, y));
    c.closePath();
    c.stroke();
    for (const a of card.answers) {
      for (const o of a.options) {
        if (a.state !== "doubt" && !a.chosen.includes(o.letter)) continue;
        c.strokeStyle = a.state === "doubt" ? "#e69500" : "#0a8f3c";
        c.beginPath();
        c.arc(...o.at, card.scale * 3.4, 0, 7);
        c.stroke();
      }
    }
  }
}

const seen = [];
const plural = (n, one, many) => `${n} ${n === 1 ? one : many}`;
const percent = (n, all) => (all ? `${((100 * n) / all).toLocaleString("pt-BR", { maximumFractionDigits: 1 })}%` : "");

function summary() {
  const all = seen.flatMap((s) => s.cards);
  const count = (way, list) => list.reduce((t, { result: r }) => ({ ...t, right: t.right + r.right, doubt: t.doubt + r.doubt, fixed: t.fixed + r.fixed, wrong: t.wrong + r.wrong.length }), { way, cards: list.length, right: 0, doubt: 0, fixed: 0, wrong: 0 });
  const groups = [
    ...[...ways, "Sem número da chamada"].map((way) => count(way, all.filter((r) => r.way === way))),
    ...new Set(all.map((r) => r.kind)).values().map((kind) => count(kind, all.filter((r) => r.kind === kind))),
  ].filter((g) => g.cards);
  groups.push(count("Total", all));
  const none = seen.filter((s) => !s.cards.length).length;
  const row = (g) => {
    const n = g.right + g.doubt + g.fixed + g.wrong;
    return h("tr", {}, h("th", { scope: "row" }, g.way), h("td", {}, String(g.cards)), h("td", {}, percent(g.right, n)), h("td", {}, percent(g.doubt, n)), h("td", {}, String(g.fixed)), h("td", { className: g.wrong ? "wrong" : "" }, String(g.wrong)));
  };
  const gone = provas.missing(all.map((r) => r.card)).map((m) => h("p", { className: "wrong" }, `${m.exam}, aluno ${String(m.student).padStart(2, "0")}: falta a página ${m.pages.join(" e a ")}.`));
  const copy = h("button", { type: "button", onclick: async () => {
    await navigator.clipboard.writeText(JSON.stringify({ photos: seen.length, unread: none, groups, wrong: seen.flatMap((s) => s.cards.flatMap(({ name, result }) => result.wrong.map((w) => ({ photo: s.name, sheet: name, ...w })))) }, null, 1));
    copy.textContent = "Copiado";
  } }, "Copiar o resultado");
  $("resumo").hidden = false;
  $("resumo").replaceChildren(h("h3", {}, `${plural(seen.length, "foto", "fotos")}, ${none} por ler`),
    h("table", {}, h("thead", {}, h("tr", {}, ["Como se marcou, e onde", "Folhas", "Certas", "Dúvidas", "Apagadas", "Erros"].map((t) => h("th", { scope: "col" }, t)))), h("tbody", {}, groups.map(row))),
    h("p", { className: "grey" }, "Dúvida: o leitor não tem a certeza e pergunta. Erro: teve a certeza e enganou-se. Apagada: havia uma marca apagada ou riscada, e perguntou."), ...gone, copy);
}

const said = { "": "em branco" };
$("fotos").addEventListener("change", async ({ target }) => {
  const files = [...target.files];
  target.disabled = true;
  for (const [i, file] of files.entries()) {
    $("andamento").textContent = `A ler a foto ${i + 1} de ${files.length}…`;
    await new Promise((resolve) => { setTimeout(resolve); }); // deixa a tela mudar
    const box = h("div", { className: "photo" }, h("h3", {}, file.name));
    try {
      const gray = await toGray(file);
      const { cards, markers } = read(gray, find);
      overlay(gray.canvas, cards);
      const results = cards.map(judge);
      seen.push({ name: file.name, cards: results });
      box.append(...results.map(({ name, result: r }) => h("p", {}, `${name}: ${plural(r.right, "certa", "certas")}, ${plural(r.doubt + r.fixed, "dúvida", "dúvidas")}, ${plural(r.wrong.length, "erro", "erros")}.`,
        r.wrong.map((w) => h("span", { className: "wrong" }, ` ${labels[w.question] ?? `Questão ${w.question}`}: era ${said[w.asked] ?? w.asked}, leu ${said[w.read] ?? w.read}.`)))));
      if (!cards.length) box.append(h("p", { className: "wrong" }, markers < 4 ? `Não li nenhuma folha: só encontrei ${markers} dos 4 quadrados dos cantos.` : "Não li nenhuma folha: encontrei os cantos, mas não o código. Tente mais perto ou com mais luz."));
      box.append(gray.canvas);
    } catch {
      seen.push({ name: file.name, cards: [] });
      box.append(h("p", { className: "wrong" }, "Este arquivo não abriu como imagem."));
    }
    $("lidas").prepend(box);
    summary();
  }
  $("andamento").textContent = "";
  target.disabled = false;
  target.value = "";
});
