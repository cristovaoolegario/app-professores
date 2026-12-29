// O parecer de um aluno. O que o professor já registou põe-se no texto com um toque.
// O texto nunca fica no aparelho: sem internet não se escreve.
import { kinds, noteDay } from "./anotar.js";
import { api } from "./api.js";
import { fill, h, icon } from "./dom.js";
import { message } from "./materia.js";
import { place } from "./lugar.js";
import { isDraft, isReady, load, show } from "./pareceres.js";

const longest = "5000";
const button = (props, ...children) => h("button", { type: "button", ...props }, ...children);

// put acrescenta uma frase ao fim do texto; take tira-a, com o espaço que a separava.
export const put = (text, sentence) => (text.trim() ? `${text.trimEnd()} ${sentence}` : sentence);
export function take(text, sentence) {
  const at = text.indexOf(sentence);
  const [before, after] = [text.slice(0, at), text.slice(at + sentence.length)];
  return (/(^|\s)$/.test(before) ? before + after.replace(/^[ \t]/, "") : before + after).trimEnd();
}

// knownOf junta o que há para pôr no texto. sentence acaba sempre em ponto.
function knownOf(c, row, notes) {
  const closed = c.term.ends_on < c.today;
  const when = `${c.name(c.term)}${closed ? "" : ", até agora"}`;
  const { average, missed, given } = row;
  return [
    average !== null && { tag: "Média", tint: kinds.other[1], when, text: `${closed ? "Ficou" : "Está"} com média ${show(average)} no ${c.name(c.term)}.` },
    given > 1 && { tag: "Faltas", tint: kinds.other[1], when, text: missed ? `Faltou a ${missed} das ${given} aulas do ${c.word}.` : `Não faltou a nenhuma das ${given} aulas do ${c.word}.` },
    ...notes.map((n) => ({ tag: kinds[n.kind][0], tint: kinds[n.kind][1], when: noteDay(n.held_on), text: n.body })),
  ].filter(Boolean).map((k) => ({ ...k, sentence: /[.!?…]$/.test(k.text) ? k.text : `${k.text}.` }));
}

export async function open(main, me) {
  const c = await load(main, me);
  if (!c) return;
  const student = place.path.split("/").at(-1);
  let rows = c.term ? await c.rowsOf(c.term) : [];
  const find = () => rows.find((r) => r.student_id === student);
  let row = find();
  if (!row || (!c.mine && !isReady(row))) {
    message(main, "Parecer", row ? "Este parecer ainda não está pronto." : "Este aluno não está nesta turma.");
    return;
  }
  const before = c.terms.filter((t) => t.number < c.term.number).at(-1);
  const [notes, older] = await Promise.all([c.mine ? api("GET", `${c.space}/students/${student}/notes`) : [], before && c.mine ? c.rowsOf(before) : []]);
  const known = c.mine ? knownOf(c, row, notes.filter((n) => n.held_on >= c.term.starts_on && n.held_on <= c.term.ends_on)) : [];
  const old = older.find((r) => r.student_id === student)?.report?.body;

  let writing = !isReady(row);
  let saved = row.report?.body ?? "";
  let just = false; // acabou de salvar
  let busy = false;
  const status = h("strong", { role: "status", tabindex: "-1" });
  const who = h("span", { class: "muted" });
  const error = h("p", { class: "alert", role: "alert" });
  const area = h("textarea", { id: "texto-do-parecer", maxlength: longest });
  area.value = saved;
  const text = h("p", { class: "report-text" });
  const dirty = () => writing && area.value.trim() !== saved;

  async function send(ready, body) {
    const { rev } = await api("PUT", `${c.space}/courses/${c.course.id}/reports/${c.term.id}/${student}`, { body, ready, base: row.report?.rev ?? null });
    row.report = { body, ready, rev };
    saved = body;
    writing = !ready;
    just = true;
  }
  const refresh = async () => {
    rows = await c.rowsOf(c.term).catch(() => rows);
    row = find() ?? row;
  };
  // run trata de um toque de cada vez. changed diz o que fazer se mudou noutro aparelho.
  async function run(work, changed) {
    if (busy) return;
    busy = true;
    error.textContent = "";
    update();
    try {
      await work();
    } catch (e) {
      error.textContent = e.status === 0 ? "Sem conexão. Não foi salvo: por segurança, este texto não fica guardado no aparelho. Deixe esta tela aberta e tente de novo." : e.message;
      if (e.status === 412) {
        await refresh();
        error.textContent = changed();
      }
    }
    busy = false;
    update();
  }
  const kept = () => "Este parecer mudou em outro aparelho. Salve de novo para ficar com o que está aqui, ou volte à lista para ver o outro.";
  const save = (ready) => () => run(async () => {
    await send(ready, area.value.trim());
    if (ready) requestAnimationFrame(() => status.focus());
  }, kept);
  const change = () => run(async () => {
    await send(false, row.report.body);
    just = false;
    area.value = saved;
    requestAnimationFrame(() => area.focus());
  }, () => {
    saved = area.value = row.report?.body ?? "";
    writing = !isReady(row);
    return "Este parecer mudou em outro aparelho. Já está aqui o mais recente.";
  });

  // Os botões ficam no rodapé do celular e no topo do PC.
  const tools = ["phone-only", "pc-only"].map((where) => {
    const draft = button({ class: "button", onclick: save(false) }, "Salvar rascunho");
    const done = button({ class: "button primary", onclick: save(true) }, "Está pronto");
    const left = h("span");
    const next = h("a", { class: "button primary" });
    return { draft, done, left, next, element: h("div", { class: `report-actions ${where}` }, left, draft, done, next) };
  });
  const copy = button({ class: "button", onclick: async () => {
    try {
      await navigator.clipboard.writeText(row.report.body);
      copy.textContent = "Copiado";
    } catch {
      error.textContent = "Não foi possível copiar. Selecione o texto e copie-o.";
    }
  } }, "Copiar o texto");
  const reopen = c.mine && button({ class: "button", onclick: change }, "Mudar");

  const items = known.map((k) => {
    const sign = h("span", { class: "sign" });
    const mark = h("span", {}, k.text);
    const element = button({ onclick: () => {
      area.value = area.value.includes(k.sentence) ? take(area.value, k.sentence) : put(area.value, k.sentence);
      just = false;
      update();
    } }, h("span", { class: "about" }, h("span", { class: "kind", tint: k.tint }, k.tag), h("span", { class: "when" }, k.when), sign), h("span", { class: "said" }, mark));
    return { ...k, sign, element };
  });
  const material = c.mine && h("section", { class: "card known", "aria-labelledby": "known-title" },
    h("h2", { id: "known-title" }, "O que você já registrou"),
    h("p", { class: "muted" }, items.length ? "Toque para pôr no texto, e depois mude como quiser." : `Ainda não há notas, chamadas nem anotações deste ${c.word}.`),
    h("ul", {}, items.map((k) => h("li", {}, k.element))),
    old && h("details", {}, h("summary", {}, h("strong", {}, `Parecer do ${c.name(before)}`)), h("p", { class: "report-text" }, old)));
  const form = h("div", { class: "report-form" }, h("label", { for: area.id }, `Parecer do ${c.name(c.term)}`), area,
    h("p", { class: "muted" }, "A família e a escola podem ler tudo o que estiver aqui. Não escreva sobre saúde."));
  const reading = h("div", { class: "report-form" }, text, h("div", { class: "report-buttons" }, reopen, copy));

  function update() {
    const empty = !area.value.trim();
    status.textContent = !writing ? "Pronto" : just && !dirty() ? "Rascunho salvo" : "Rascunho";
    who.textContent = !c.mine ? "" : !writing && c.workspace.kind === "school" ? "A coordenação também vê" : "Só você vê";
    form.hidden = !writing;
    reading.hidden = writing;
    if (material) material.hidden = !writing;
    body.classList.toggle("alone", !writing);
    text.textContent = row.report?.body ?? "";
    copy.textContent = "Copiar o texto";
    for (const k of items) {
      const on = area.value.includes(k.sentence);
      k.element.setAttribute("aria-pressed", String(on));
      k.sign.textContent = on ? "No texto" : "Pôr no texto";
    }
    const todo = rows.filter((r) => !isReady(r));
    const at = rows.indexOf(row);
    const following = [...rows.slice(at + 1), ...rows.slice(0, at)].find((r) => !isReady(r));
    for (const t of tools) {
      t.element.hidden = !c.mine;
      t.draft.hidden = t.done.hidden = !writing;
      t.left.hidden = t.next.hidden = writing;
      t.draft.disabled = busy || (empty && !row.report);
      t.done.disabled = busy || empty;
      t.left.textContent = !todo.length ? "Todos os pareceres estão prontos." : todo.length === 1 ? "Falta 1 parecer." : `Faltam ${todo.length} pareceres.`;
      t.next.textContent = following ? `${isDraft(following) ? "Continuar" : "Escrever"} o de ${following.name}` : "Voltar à lista";
      t.next.setAttribute("href", following ? c.link(following) : `${c.base}/pareceres?periodo=${c.term.number}`);
    }
  }
  area.addEventListener("input", () => {
    just = false;
    update();
  });

  const body = h("div", { class: "exam-body report-body" }, h("section", { class: "card", "aria-label": "Parecer" },
    h("div", { class: "report-status" }, status, who), form, reading), material);
  update();
  const number = `Número ${row.roll_number}`;
  document.body.classList.toggle("task", c.mine); // no celular, o rodapé toma o lugar do menu
  fill(main, h("div", { class: "exam report" }, h("div", { class: "pc-only" }, c.head()),
    h("header", { class: "exam-bar" }, h("a", { class: "arrow", href: `${c.base}/pareceres?periodo=${c.term.number}`, "aria-label": "Voltar para os pareceres" }, icon("previous")),
      h("div", {}, h("h1", {}, row.name), h("p", { class: "phone-only" }, `${number}, ${c.group.name}, ${c.course.subject}`), h("p", { class: "pc-only" }, `${number}, ${c.name(c.term)}`)),
      tools[1].element),
    body, h("footer", { class: "plan-actions" }, error, tools[0].element)));
  addEventListener("beforeunload", (event) => { if (dirty()) event.preventDefault(); });
}
