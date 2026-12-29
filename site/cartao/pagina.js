import { draw, forms } from "./cartao.js";
import { compare, formOf, questions, truth, ways } from "./ensaio.js";
import { read, toGray } from "./leitor.js";

const $ = (id) => document.getElementById(id);
const h = (tag, props, ...children) => {
  const el = Object.assign(document.createElement(tag), props);
  el.append(...children.flat());
  return el;
};

const asked = ({ marks, erased }) => (!marks ? "em branco" : [...marks].join(" e ")) + (erased ? ` (marcar ${erased} e apagar)` : "");

$("imprimir").addEventListener("click", () => {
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
      const { documentElement } = new DOMParser().parseFromString(draw({ form: forms[shape], number, questions, title: "Ensaio de leitura" }), "image/svg+xml");
      leaf.append(document.importNode(documentElement, true));
    }
    paper.append(leaf);
  }
  print();
});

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
        if (a.state !== "doubt" && !a.marks.includes(o.letter)) continue;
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
    ...ways.map((way) => count(way, all.filter(({ card }) => truth(card.number).way === way))),
    ...Object.values(forms).map((form) => count(`Cartão ${form.name.toLowerCase()}`, all.filter(({ card }) => card.form === form))),
  ].filter((g) => g.cards);
  groups.push(count("Total", all));
  const none = seen.filter((s) => !s.cards.length).length;
  const row = (g) => {
    const n = g.right + g.doubt + g.fixed + g.wrong;
    return h("tr", {}, h("th", { scope: "row" }, g.way), h("td", {}, String(g.cards)), h("td", {}, percent(g.right, n)), h("td", {}, percent(g.doubt, n)), h("td", {}, String(g.fixed)), h("td", { className: g.wrong ? "wrong" : "" }, String(g.wrong)));
  };
  const copy = h("button", { type: "button", onclick: async () => {
    await navigator.clipboard.writeText(JSON.stringify({ photos: seen.length, unread: none, groups, wrong: seen.flatMap((s) => s.cards.flatMap(({ card, result }) => result.wrong.map((w) => ({ photo: s.name, card: card.number, form: card.form.name, ...w })))) }, null, 1));
    copy.textContent = "Copiado";
  } }, "Copiar o resultado");
  $("resumo").hidden = false;
  $("resumo").replaceChildren(h("h3", {}, `${plural(seen.length, "foto", "fotos")}, ${none} por ler`),
    h("table", {}, h("thead", {}, h("tr", {}, ["Como se marcou, e formato", "Cartões", "Certas", "Dúvidas", "Apagadas", "Erros"].map((t) => h("th", { scope: "col" }, t)))), h("tbody", {}, groups.map(row))),
    h("p", { className: "grey" }, "Dúvida: o leitor não tem a certeza e pergunta. Erro: teve a certeza e enganou-se. Apagada: havia uma marca apagada ou riscada, e perguntou."), copy);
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
      const { cards, markers } = read(gray, formOf);
      overlay(gray.canvas, cards);
      const results = cards.map((card) => ({ card, result: compare(card) }));
      seen.push({ name: file.name, cards: results });
      box.append(...results.map(({ card, result: r }) => h("p", {}, `Cartão ${card.number}, ${card.form.name.toLowerCase()}: ${plural(r.right, "certa", "certas")}, ${plural(r.doubt + r.fixed, "dúvida", "dúvidas")}, ${plural(r.wrong.length, "erro", "erros")}.`,
        r.wrong.map((w) => h("span", { className: "wrong" }, ` Questão ${w.question}: era ${said[w.asked] ?? w.asked}, leu ${said[w.read] ?? w.read}.`)))));
      if (!cards.length) box.append(h("p", { className: "wrong" }, markers < 4 ? `Não li nenhum cartão: só encontrei ${markers} dos 4 quadrados dos cantos.` : "Não li nenhum cartão: encontrei os cantos, mas não o código. Tente mais perto ou com mais luz."));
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
