import { api } from "./api.js";
import { h } from "./dom.js";
import { roles } from "./invites.js";

const when = new Intl.DateTimeFormat("pt-BR", { day: "2-digit", month: "2-digit", year: "numeric", hour: "2-digit", minute: "2-digit" });
const person = (name) => name ?? "uma conta excluída";
const course = (e) => [e.class_name, e.subject].filter(Boolean).join(", ");

const phrases = {
  invited: (e) => `convidou uma pessoa: ${roles[e.to_role]}`,
  joined: (e) => `entrou na equipe: ${roles[e.to_role]}`,
  left: (e) => (e.actor_id === e.target_id ? "saiu da equipe" : `tirou ${person(e.target)} da equipe`),
  role_changed: (e) => `mudou ${e.actor_id === e.target_id ? "o próprio papel" : `o papel de ${person(e.target)}`}: de ${roles[e.from_role]} para ${roles[e.to_role]}`,
  course_handed: (e) => `passou ${course(e)} de ${person(e.previous)} para ${person(e.target)}`,
  course_deleted: (e) => `apagou a matéria ${course(e)}`,
  class_archived: (e) => `arquivou a turma ${e.class_name}`,
  class_reopened: (e) => `reabriu a turma ${e.class_name}`,
  class_deleted: (e) => `apagou a turma ${e.class_name}`,
  student_deleted: () => "apagou um aluno",
  rules_changed: () => "mudou o nome ou as regras da escola",
};

function sentence(e) {
  const text = `${person(e.actor)} ${(phrases[e.action] ?? (() => "fez uma mudança"))(e)}`;
  return `${text[0].toUpperCase()}${text.slice(1)}.`;
}

// historySection só pede a lista quando alguém a quer ver.
export function historySection(space) {
  const list = h("ul", { class: "people", tabindex: "-1" });
  const error = h("p", { class: "alert", role: "alert" });
  let last;
  const load = async () => {
    button.disabled = true;
    error.textContent = "";
    try {
      const { items, more } = await api("GET", `${space}/history${last ? `?before=${last}` : ""}`);
      const rows = items.map((e) => h("li", {}, h("div", { class: "person-row" },
        h("span", { class: "what" }, h("span", {}, sentence(e)), h("small", {}, when.format(new Date(e.at)))))));
      list.append(...rows);
      if (!items.length) list.replaceWith(h("p", { class: "muted" }, "Ainda não há mudanças."));
      last = items.at(-1)?.id;
      button.textContent = "Ver mais";
      button.hidden = !more;
      if (!more) list.focus(); // o botão desaparece com o foco
    } catch (e) {
      error.textContent = e.message;
    }
    button.disabled = false;
  };
  const button = h("button", { class: "button", type: "button", onclick: load }, "Ver histórico");
  return h("section", { "aria-label": "Histórico" }, h("h2", {}, "Histórico"),
    h("p", { class: "muted" }, "Convites, papéis, entradas e saídas, matérias entregues, turmas arquivadas ou apagadas, alunos apagados e regras, durante um ano. Só a administração vê."),
    list, error, button);
}
