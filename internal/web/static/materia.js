import { h } from "./dom.js";

// courseHead é o topo das telas de uma matéria: turma, escola e separadores.
export function courseHead({ screen, name, subject, school, students }) {
  const base = location.pathname.replace(/\/[^/]+$/, "");
  const tab = (title, path) => {
    const current = title === screen;
    return h("a", { href: current ? location.pathname + location.search : path, "aria-current": current && "page" }, title);
  };
  return h("header", { class: "course" },
    h("a", { class: "back", href: "/hoje", "aria-label": "Voltar para Hoje" }, "‹"),
    h("h1", {}, h("span", { class: "phone-only" }, `${screen}: `), name),
    h("p", {}, h("strong", {}, `${subject}, ${school}`), h("br"), students === 1 ? "1 aluno" : `${students} alunos`),
    h("nav", { "aria-label": "Turma" }, tab("Chamada", `${base}/chamada`), tab("Notas", `${base}/notas`)));
}

export const schoolName = (own, workspace) => own ?? (workspace.kind === "school" ? workspace.name : "Aula particular");

// message ocupa a tela toda quando não há nada para mostrar.
export const message = (main, title, text) => main.replaceChildren(h("div", { class: "page" },
  h("h1", {}, title), h("p", {}, text), h("a", { class: "button", href: "/hoje" }, "Voltar a Hoje")));
