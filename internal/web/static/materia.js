import { api } from "./api.js";
import { h, icon } from "./dom.js";
import { place } from "./lugar.js";

// courseHead é o topo das telas de uma matéria: turma, escola e separadores.
export function courseHead({ screen, name, subject, school, students }) {
  const base = place.path.replace(/\/[^/]+$/, "");
  const tab = (title, path) => {
    const current = title === screen;
    return h("a", { href: current ? place.path + place.search : path, "aria-current": current && "page" }, title);
  };
  const back = screen === "Alunos" ? "Turmas" : "Hoje";
  return h("header", { class: "course" },
    h("a", { class: "back", href: `/${back.toLowerCase()}`, "aria-label": `Voltar para ${back}` }, icon("previous")),
    h("h1", {}, h("span", { class: "phone-only" }, `${screen}: `), name),
    h("p", {}, h("strong", {}, `${subject}, ${school}`), h("br"), students === 1 ? "1 aluno" : `${students} alunos`),
    h("nav", { "aria-label": "Turma" }, tab("Chamada", `${base}/chamada`), tab("Notas", `${base}/notas`), tab("Alunos", `${base}/alunos`)));
}

export const schoolName = (own, workspace) => own ?? (workspace.kind === "personal" ? "Aula particular" : workspace.name);

// findCourse devolve a matéria e a turma dela, mesmo arquivada, ou nada.
export async function findCourse(space, id) {
  for (const query of ["", "?archived=true"]) {
    const [courses, classes] = await Promise.all([
      api("GET", `${space}/courses${query}`), api("GET", `${space}/classes${query}`),
    ]);
    const course = courses.find((c) => c.id === id);
    const group = classes.find((k) => k.id === course?.class_id);
    if (group) return { course, group };
  }
  return {};
}

// message ocupa a tela toda quando não há nada para mostrar.
export const message = (main, title, text) => main.replaceChildren(h("div", { class: "page" },
  h("h1", {}, title), h("p", {}, text), h("a", { class: "button", href: "/hoje" }, "Voltar a Hoje")));
