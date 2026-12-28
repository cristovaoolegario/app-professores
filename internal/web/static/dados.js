import { api } from "./api.js";
import { forget } from "./guardado.js";
import { field, formDialog, input } from "./dialog.js";
import { h } from "./dom.js";
import { place } from "./lugar.js";

function deleteAccount(me) {
  const email = input({ type: "email", required: true, autocomplete: "off" });
  const inSchool = me.workspaces.some((w) => w.kind === "school");
  const el = formDialog("Excluir a conta", {
    body: [h("p", {}, "Apaga as aulas particulares e as escolas que criou, com todas as turmas, alunos, chamadas e notas. ", h("strong", {}, "Não dá para desfazer.")),
      inSchool && h("p", {}, "O diário das escolas que usam o app é delas e fica lá, sem o seu nome nem o seu e-mail."),
      h("p", { class: "muted" }, "Se quiser guardar uma cópia, baixe os dados antes."),
      field("Escreva o seu e-mail para confirmar", email)],
    action: "Excluir para sempre",
    messages: {
      409: "É a única pessoa na administração de uma escola. Antes de sair, é preciso haver outra.",
      422: "Este não é o e-mail da sua conta.",
    },
    send: async () => {
      await api("DELETE", "/me", { email: email.value });
      await forget();
      place.replace("/entrar");
    },
  });
  el.querySelector(".primary").classList.add("danger");
}

// dataSection é a parte dos Ajustes sobre os dados da pessoa.
export function dataSection(me) {
  const owned = me.workspaces.some((w) => w.kind === "school" && w.role === "admin");
  return h("section", { class: "data", "aria-label": "Os seus dados" }, h("h2", {}, "Os seus dados"),
    h("p", {}, `Baixe turmas, alunos, aulas, faltas e notas em planilhas: aulas particulares e escolas que criou${owned ? " ou administra" : ""}. Vão também as suas anotações sobre alunos, de todas as escolas.`),
    h("p", {}, h("a", { href: "/privacidade" }, "Aviso de privacidade"), ": o que fica guardado, quem vê e por quanto tempo."),
    h("p", { class: "muted" }, "O arquivo tem nomes, notas e anotações sobre alunos. Guarde-o num lugar seguro."),
    h("div", { class: "data-buttons" },
      h("a", { class: "button", href: "/api/me/export", download: "meus-dados.zip" }, "Baixar os dados"),
      h("button", { class: "button danger", type: "button", onclick: () => deleteAccount(me) }, "Excluir a conta")));
}
