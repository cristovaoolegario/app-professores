import { h } from "./dom.js";

// courseHead é o topo das telas de uma matéria: turma, escola e separadores.
export function courseHead({ screen, course, lesson, school, students }) {
  const base = location.pathname.replace(/\/[^/]+$/, "");
  const tab = (name, path) => h("a", { href: path, "aria-current": name === screen && "page" }, name);
  return h("header", { class: "course" },
    h("a", { class: "back", href: "/hoje", "aria-label": "Voltar para Hoje" }, "‹"),
    h("h1", {}, h("span", { class: "phone-only" }, `${screen}: `), lesson.class_name),
    h("p", {}, h("strong", {}, `${course.subject}, ${school}`), h("br"),
      students === 1 ? "1 aluno" : `${students} alunos`),
    h("nav", { "aria-label": "Turma" },
      tab("Chamada", screen === "Chamada" ? location.pathname + location.search : `${base}/chamada`),
      tab("Notas", `${base}/notas`)));
}
