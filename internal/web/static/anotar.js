// Anotações sobre um aluno. Só quem as escreve as vê, e por isso o texto nunca fica
// no aparelho: nem em guardado.js, nem na fila. Sem internet não se anota.
import { api } from "./api.js";
import { isoDate } from "./dates.js";
import { dialog, field, input } from "./dialog.js";
import { fill, h } from "./dom.js";
import { dayText } from "./planos.js";

export const kinds = {
  well: ["Foi bem", "#b9e6da"], difficulty: ["Dificuldade", "#ffd9a3"], talk: ["Conversa", "#c9d7ff"], other: ["Outro", "#e1e6f2"],
};

export const noteCount = (n) => (n === 1 ? "1 anotação" : `${n} anotações`);

// "Hoje, 09/06", e com o ano se for outro
export const noteDay = (day) => dayText(day) + (day.slice(0, 4) === isoDate(new Date()).slice(0, 4) ? "" : `/${day.slice(0, 4)}`);

const lost = "Sem conexão. A anotação não foi salva: por segurança, este texto não fica guardado no aparelho.";

export async function putNote(space, student, { id, held_on, kind, body }, base) {
  const { rev } = await api("PUT", `${space}/students/${student}/notes/${id}`, { held_on, kind, body, base });
  return { id, held_on, kind, body, rev };
}

// noteForm é o formulário de uma anotação: nova, a partir de draft, ou a que vem em
// note. onChanged é chamada se ela mudou noutro aparelho.
export function noteForm({ space, student, note, draft = {}, onSaved, onRemoved, onChanged }) {
  const today = isoDate(new Date());
  const id = note?.id ?? crypto.randomUUID(); // repetir o envio não faz outra anotação
  let { kind, body = "", held_on = today } = note ?? draft;
  let busy = false;
  const path = `${space}/students/${student.id}/notes`;

  const choices = Object.entries(kinds).map(([key, [name, tint]]) => h("button", { type: "button", tint, onclick: () => {
    kind = key;
    update();
  } }, name));
  const area = h("textarea", { rows: "4", maxlength: "2000" });
  const day = h("div", { class: "note-day" });
  const error = h("p", { class: "alert", role: "alert" });
  const action = h("button", { class: "button primary" });
  const remove = note && h("button", { class: "button danger", type: "button", onclick: () => run(async () => {
    try {
      await api("DELETE", `${path}/${id}`);
    } catch (e) {
      if (e.status !== 404) throw e; // já não estava lá
    }
    onRemoved(note);
  }) }, "Apagar");

  function update() {
    Object.keys(kinds).forEach((key, i) => choices[i].setAttribute("aria-pressed", String(key === kind)));
    action.textContent = !kind ? "Escolha o tipo" : !area.value.trim() ? "Escreva o que aconteceu" : note ? "Salvar a mudança" : "Salvar a anotação";
    action.disabled = busy || !kind || !area.value.trim();
    if (remove) remove.disabled = busy;
  }

  async function run(work) {
    if (busy) return;
    busy = true;
    error.textContent = "";
    update();
    try {
      await work();
    } catch (e) {
      error.textContent = { 0: note ? lost.replace("A anotação", "A mudança") : lost,
        412: "Esta anotação mudou noutro aparelho. Copie o que escreveu, feche e abra-a de novo." }[e.status] ?? e.message;
      if (e.status === 412) onChanged?.();
    }
    busy = false;
    update();
  }

  async function save() {
    const next = { id, held_on, kind, body: area.value.trim() };
    let saved;
    try {
      saved = await putNote(space, student.id, next, note?.rev ?? null);
    } catch (e) {
      if (e.status !== 412 || note) throw e;
      // Uma nova só existe se um envio anterior chegou sem resposta: grava por cima dele.
      const first = (await api("GET", path)).find((n) => n.id === id);
      saved = await putNote(space, student.id, next, first?.rev ?? null);
    }
    onSaved(saved);
  }

  fill(day, h("span", {}, "Dia: ", h("strong", {}, noteDay(held_on).toLowerCase())), h("button", { class: "link", type: "button", onclick: () => {
    const date = input({ type: "date", required: true, max: today }, held_on);
    date.addEventListener("input", () => { held_on = date.value; });
    fill(day, field("Dia", date));
    date.focus();
  } }, "Mudar o dia"));
  area.value = body;
  area.addEventListener("input", update);
  update();

  const element = h("form", { class: "note-form", autocomplete: "off", onsubmit: (event) => {
    event.preventDefault();
    run(save);
  } },
  h("div", { class: "kinds", role: "group", "aria-label": "Tipo" }, choices), field("O que aconteceu", area), day,
  h("p", { class: "private" }, h("strong", {}, "Só você vê."), " Não escreva sobre saúde: fale disso com a coordenação."),
  error, h("div", { class: "note-buttons" }, remove, action));
  return { element, values: () => ({ kind, body: area.value, held_on: held_on || today }), dirty: () => area.value.trim() !== (note?.body ?? "") };
}

// noteDialog abre o formulário por cima da tela.
export function noteDialog(title, { onSaved, onRemoved, swap, ...options }) {
  const closing = (then) => (value) => {
    el.close();
    then(value);
  };
  const form = noteForm({ ...options, onSaved: closing(onSaved), onRemoved: onRemoved && closing(onRemoved) });
  const el = dialog(title, form.element);
  el.classList.add("sheet");
  if (swap) {
    el.querySelector(".close").before(h("button", { class: "link", type: "button", onclick: () => {
      el.close();
      swap(form.values()); // o que já se escreveu passa para o aluno certo
    } }, "Trocar"));
  }
  form.element.querySelector("button").focus();
}

const plain = (text) => text.normalize("NFD").replace(/\p{M}/gu, "").toLowerCase();

// noteAbout pergunta primeiro sobre quem é. students traz id, name, number e hint.
export function noteAbout({ space, group, students, draft, onSaved }) {
  const list = h("ul", { class: "people" });
  const search = input({ autocomplete: "off", type: "search" });
  const pick = (s) => {
    el.close();
    noteDialog(s.name, { space, student: s, draft, onSaved: () => onSaved(s),
      swap: (written) => noteAbout({ space, group, students, draft: written, onSaved }) });
  };
  const draw = () => {
    const found = students.filter((s) => plain(s.name).includes(plain(search.value.trim())));
    fill(list, found.map((s) => h("li", {}, h("button", { type: "button", onclick: () => pick(s) },
      h("span", { class: "number" }, String(s.number)), h("span", { class: "what" }, h("strong", {}, s.name)), s.hint && h("small", {}, s.hint)))));
    none.textContent = found.length ? "" : `${/^\d/.test(group) ? `Ninguém do ${group}` : "Ninguém"} com esse nome.`;
  };
  const none = h("p", { class: "muted", role: "status" });
  search.addEventListener("input", draw);
  draw();
  const el = dialog("Anotar sobre quem?", field("Procurar pelo nome", search), h("div", { class: "pick" }, list, none));
  el.classList.add("sheet");
  if (matchMedia("(pointer: fine)").matches) search.focus(); // no celular, o teclado tapava a lista
}
