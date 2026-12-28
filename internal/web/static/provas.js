import { api } from "./api.js";
import { addDays, hour, isoDate, noClass } from "./dates.js";
import { field, formDialog, input, select } from "./dialog.js";
import { fill, h } from "./dom.js";
import { place } from "./lugar.js";
import { courseHead, findCourse, message, schoolName } from "./materia.js";
import { plain, read } from "./notas.js";
import { dayText } from "./planos.js";
import { balance } from "./questoes.js";

const weeks = 8; // até onde se procuram aulas para a prova

export const countText = (n) => (n === 1 ? "1 questão" : `${n} questões`);

// daysOf devolve os dias das próximas aulas da matéria, com a hora da primeira.
async function daysOf(space, course) {
  const now = new Date();
  const found = await Promise.all(Array.from({ length: weeks }, (_, i) => api("GET", `${space}/week?date=${isoDate(addDays(now, 7 * i))}`)));
  const days = new Map();
  for (const l of found.flatMap((w) => w.items)) {
    if (l.course_id === course && l.day >= isoDate(now) && !noClass(l) && !days.has(l.day)) days.set(l.day, `${dayText(l.day)}, ${hour(l.starts_at)}`);
  }
  return days;
}

// examDialog pede os dados de uma prova: nova, ou a que vem em exam. sources são
// as provas de onde se podem copiar as questões. send recebe os dados e a origem.
export async function examDialog({ space, course, group, exam, sources = [], send, remove }) {
  const days = await daysOf(space, course.id);
  const today = isoDate(new Date());
  if (exam?.held_on && !days.has(exam.held_on)) days.set(exam.held_on, dayText(exam.held_on));
  const next = [...days.keys()].find((d) => d > today) ?? "";
  const topic = input({ maxlength: "100", autocomplete: "off" }, exam?.topic);
  const day = select([...[...days].sort(([a], [b]) => a.localeCompare(b)), ["", "Ainda não sei"], ["outro", "Outro dia"]], exam ? exam.held_on ?? "" : next);
  const date = input({ type: "date" });
  const other = field("Qual dia", date);
  const worth = input({ inputmode: "decimal", maxlength: "7", autocomplete: "off" }, plain(exam?.max_score ?? 1000));
  const from = select([["", "Começar do zero"], ...sources.map((s, i) => [String(i),
    `Copiar de ${s.topic}, ${s.class_name}${s.school_year === group.school_year ? "" : ` de ${s.school_year}`}`])], "");
  let sure = false;
  const el = formDialog(exam ? "Dados da prova" : "Criar uma prova", {
    body: [h("p", { class: "muted" }, `${course.subject}, ${group.name}`), field("Assunto", topic),
      h("div", { class: "day-worth" }, field("Dia da prova", day), field("Vale", worth)), other, !exam && field("Questões", from)],
    action: "",
    messages: { 412: "Esta prova mudou em outro aparelho. Volte à lista e abra-a de novo." },
    send: async () => {
      const max_score = read(worth.value, 1_000_000);
      if (!max_score) throw new Error("Em “Vale”, use um número maior que zero, como 10.");
      if (day.value === "outro" && !date.value) throw new Error("Escolha o dia da prova.");
      await send({ topic: topic.value.trim(), held_on: day.value === "outro" ? date.value : day.value || null, max_score }, sources[from.value]);
    },
    extra: (run) => [remove && h("button", { class: "button danger", type: "button", onclick: (event) => {
      if (sure) run(remove);
      else event.target.textContent = `Apagar mesmo esta prova${exam.assessment_id ? ". A coluna nas notas fica" : ""}`;
      sure = true;
    } }, "Apagar a prova")],
  });
  el.classList.add("sheet");
  const action = el.querySelector(".primary");
  const update = () => {
    action.disabled = !topic.value.trim();
    action.textContent = action.disabled ? "Escreva o assunto" : exam ? "Salvar os dados" : "Criar e escrever as questões";
    other.hidden = day.value !== "outro";
  };
  topic.addEventListener("input", update);
  day.addEventListener("change", update);
  update();
}

export async function show(main, me) {
  const [, , ws, , courseId] = place.path.split("/");
  const space = `/workspaces/${ws}`;
  const workspace = me.workspaces.find((w) => w.id === ws);
  const { course, group } = workspace ? await findCourse(space, courseId) : {};
  if (!group) {
    message(main, "Provas", "Esta turma não existe, ou não tem acesso a ela.");
    return;
  }
  const exams = await api("GET", `${space}/courses/${courseId}/exams`);
  const mine = course.teacher_id === me.id;
  const today = isoDate(new Date());
  const error = h("p", { class: "alert", role: "alert" });

  const create = h("button", { class: "button primary", type: "button", onclick: async () => {
    create.disabled = true;
    error.textContent = "";
    try {
      const found = await Promise.all(me.workspaces.map(async (w) => (await api("GET", `/workspaces/${w.id}/exams`)).map((e) => ({ ...e, space: `/workspaces/${w.id}` }))));
      const near = (e) => Number(e.course_id !== courseId); // primeiro as desta matéria
      const id = crypto.randomUUID(); // repetir o envio não faz outra prova
      await examDialog({ space, course, group, sources: found.flat().filter((e) => e.questions).sort((a, b) => near(a) - near(b)),
        send: async (data, source) => {
          const questions = source ? (await api("GET", `${source.space}/exams/${source.id}`)).questions : [];
          await api("PUT", `${space}/courses/${courseId}/exams/${id}`, { ...data, questions, base: null });
          place.go(`${place.path}/${id}`);
        } });
    } catch (e) {
      error.textContent = e.message;
    }
    create.disabled = false;
  } }, "Criar uma prova");

  const row = (e) => {
    const { text, kind } = balance(e.max_score, e.points);
    return h("li", {}, h("a", { class: "row-link lesson-row exam-row", href: `${place.path}/${e.id}` },
      h("span", { class: "when" }, h("strong", {}, e.held_on ? dayText(e.held_on) : "Ainda sem dia")),
      h("span", { class: "what" }, h("strong", {}, e.topic),
        h("small", {}, `${countText(e.questions)}, vale ${plain(e.max_score)}${e.assessment_id ? ", já está nas notas" : ""}`),
        kind !== "even" && h("span", { class: "tag bare" }, text)),
      h("span", { class: "go" }, "Abrir")));
  };
  const card = (id, title, list, empty) => h("section", { class: "card", "aria-labelledby": id }, h("header", {}, h("h2", { id }, title)),
    list.length ? h("ul", {}, list.map(row)) : h("p", { class: "muted" }, empty));
  const done = (e) => e.held_on && e.held_on < today;
  const later = (a, b) => (a.held_on ?? "9").localeCompare(b.held_on ?? "9");

  fill(main, h("div", { class: "roster" },
    courseHead({ screen: "Provas", name: group.name, subject: course.subject, school: schoolName(group.school_name, workspace), students: course.students, tabs: true }),
    h("div", { class: "exam-new" }, error, mine && create),
    h("div", { class: "lesson-lists" },
      card("next-title", "Por aplicar", exams.filter((e) => !done(e)).sort(later), mine ? "Nenhuma. As provas que criar aparecem aqui." : "Nenhuma."),
      card("done-title", "Já aplicadas", exams.filter(done), "Ainda nenhuma."))));
}
