import { api } from "./api.js";
import { isoDate } from "./dates.js";
import { field, formDialog, input, select } from "./dialog.js";
import { h } from "./dom.js";
import { manages } from "./periodos.js";

// readNames lê uma lista colada: um nome por linha, com ou sem número à frente.
export const readNames = (text) => text.split(/\r?\n/)
  .map((line) => line.replace(/^\s*\d+\s*[.ºª)\-–]*\s*/, "").replace(/\s+/g, " ").trim()).filter(Boolean);

// namesField mostra quantos nomes a lista tem, para conferir antes de enviar.
export function namesField(help) {
  const area = h("textarea", { rows: "6" });
  const count = h("p", { class: "muted", role: "status" });
  area.addEventListener("input", () => {
    const n = readNames(area.value).length;
    count.textContent = n ? (n === 1 ? "1 aluno" : `${n} alunos`) : "";
  });
  return { area, element: h("div", {}, field("Alunos, um por linha", area, help), count) };
}

export async function teacherSelect(space, value) {
  const members = await api("GET", `${space}/members`);
  return select(members.map((m) => [m.id, m.name]), value);
}

const optionalCount = (value) => input({ type: "number", min: "0", max: "2000", inputmode: "numeric" }, value || "");
const periodsHelp = "Serve para avisar do limite de faltas. Pode preencher depois.";

// createCourse abre o formulário de turma nova, ou de matéria nova numa turma que já existe.
export async function createCourse({ me, workspace, classId }) {
  const spaces = me.workspaces.filter(manages);
  const now = new Date();
  // Em dezembro já se prepara o ano seguinte.
  const year = now.getFullYear() + (now.getMonth() === 11 ? 1 : 0);
  const [classes, teachers] = await Promise.all([
    Promise.all(spaces.map((w) => api("GET", `/workspaces/${w.id}/classes`))),
    Promise.all(spaces.map((w) => w.kind === "school" && teacherSelect(`/workspaces/${w.id}`, me.id))),
  ]);

  const where = select(spaces.map((w, i) => [String(i), w.kind === "school" ? w.name : "Só minhas (sem coordenação)"]),
    String(Math.max(0, spaces.findIndex((w) => (workspace ? w.id === workspace.id : w.kind === "personal")))));
  const existing = h("select");
  const name = input({ required: true, maxlength: "80", placeholder: "7º A" });
  const school = input({ maxlength: "80", autocomplete: "off" });
  const schoolYear = input({ type: "number", min: "2000", max: "2100", required: true, inputmode: "numeric" }, year);
  const subject = input({ required: true, maxlength: "80", placeholder: "Matemática" });
  const planned = optionalCount();
  const names = namesField("Pode colar a lista de uma planilha. Numa aula particular, deixe vazio: o aluno é o nome acima.");
  const teacher = h("div");
  const existingField = field("Turma", existing);
  const schoolField = field("Escola", school, "Deixe vazio se for aula particular.");
  const fresh = h("div", { class: "group" }, field("Nome da turma ou do aluno", name), schoolField, field("Ano letivo", schoolYear));

  const space = () => Number(where.value);
  const sync = () => {
    const isNew = !existing.value;
    fresh.hidden = names.element.hidden = !isNew;
    name.required = schoolYear.required = isNew;
  };
  const changeSpace = () => {
    const list = classes[space()];
    existing.replaceChildren(h("option", { value: "" }, "Turma nova"),
      ...list.map((k) => h("option", { value: k.id }, [k.name, k.school_name, k.school_year].filter(Boolean).join(", "))));
    if (list.some((k) => k.id === classId)) existing.value = classId;
    existingField.hidden = !list.length;
    schoolField.hidden = spaces[space()].kind === "school";
    teacher.replaceChildren(...(teachers[space()] ? [field("Quem dá a matéria", teachers[space()])] : []));
    teacher.hidden = !teachers[space()];
    sync();
  };
  where.addEventListener("change", changeSpace);
  existing.addEventListener("change", sync);
  changeSpace();

  const whereField = field("Onde", where);
  whereField.hidden = spaces.length < 2;
  formDialog("Adicionar turma", {
    body: [whereField, existingField, fresh, field("Matéria", subject), teacher,
      field("Horas-aula no ano", planned, periodsHelp), names.element],
    action: "Adicionar",
    messages: { 422: "Confira os dados: há um texto vazio ou longo demais, ou mais de 200 alunos." },
    send: async () => {
      const w = spaces[space()];
      const course = {
        subject: subject.value, planned_periods: Number(planned.value), teacher_id: teachers[space()] ? teachers[space()].value : me.id,
      };
      let id;
      if (existing.value) id = (await api("POST", `/workspaces/${w.id}/courses`, { ...course, class_id: existing.value })).id;
      else {
        const own = w.kind === "personal" ? school.value.trim() || null : null;
        const students = readNames(names.area.value);
        id = (await api("POST", `/workspaces/${w.id}/classes`, {
          name: name.value, school_year: Number(schoolYear.value), school_name: own, course,
          students: !students.length && w.kind === "personal" && !own ? [name.value] : students,
        })).course_id;
      }
      location.assign(`/espacos/${w.id}/materias/${id}/alunos`);
    },
  });
}

// editCourse corrige a turma e a matéria, ou arquiva a turma.
export async function editCourse({ workspace, course, group, onSaved }) {
  const space = `/workspaces/${workspace.id}`;
  const personal = workspace.kind === "personal";
  const teacher = personal ? null : await teacherSelect(space, course.teacher_id);
  const name = input({ required: true, maxlength: "80" }, group.name);
  const school = input({ maxlength: "80", autocomplete: "off" }, group.school_name);
  const subject = input({ required: true, maxlength: "80" }, course.subject);
  const planned = optionalCount(course.planned_periods);
  const archive = (archived) => api("PATCH", `${space}/classes/${group.id}`, { archived });
  formDialog("Editar turma", {
    body: [field("Nome da turma ou do aluno", name), personal && field("Escola", school, "Deixe vazio se for aula particular."),
      field("Matéria", subject), teacher && field("Quem dá a matéria", teacher), field("Horas-aula no ano", planned, periodsHelp)],
    action: "Salvar",
    send: async () => {
      await api("PATCH", `${space}/classes/${group.id}`,
        { name: name.value, ...(personal ? { school_name: school.value.trim() || null } : {}) });
      await api("PATCH", `${space}/courses/${course.id}`,
        { subject: subject.value, planned_periods: Number(planned.value), ...(teacher ? { teacher_id: teacher.value } : {}) });
      onSaved();
    },
    extra: (run) => [group.archived_at
      ? h("button", { class: "button", type: "button", onclick: () => run(async () => { await archive(false); onSaved(); }) }, "Reabrir turma")
      : h("button", { class: "button danger", type: "button", onclick: () => run(async () => {
        await archive(true);
        location.assign("/turmas");
      }) }, "Arquivar turma"),
    !group.archived_at && h("p", { class: "muted" }, "Arquivar tira a turma das listas, com todas as matérias. Nada se perde, e pode reabri-la.")],
  });
}

const days = ["Segunda", "Terça", "Quarta", "Quinta", "Sexta", "Sábado", "Domingo"];
export const dayName = (weekday) => days[weekday - 1];

// editSlot cria um horário da matéria, ou corrige slot. Com choices, pergunta primeiro a matéria.
export function editSlot({ space, course, slot, choices, onSaved }) {
  const which = choices && select(choices.map((c, i) => [String(i), c.label]));
  const weekday = select(days.map((d, i) => [String(i + 1), d]), String(slot?.weekday ?? 1));
  const from = input({ type: "time", required: true }, slot?.starts_at.slice(0, 5));
  const to = input({ type: "time", required: true }, slot?.ends_at.slice(0, 5));
  const since = input({ type: "date", required: true }, slot?.valid_from ?? isoDate(new Date()));
  const until = input({ type: "date" }, slot?.valid_until);
  formDialog(slot ? "Editar horário" : "Adicionar horário", {
    body: [which && field("Turma", which), field("Dia", weekday), h("div", { class: "two" }, field("Começa", from), field("Acaba", to)),
      h("div", { class: "two" }, field("Vale desde", since, !slot && "As aulas aparecem a partir deste dia."), slot && field("Último dia", until)),
      slot && h("p", { class: "muted" }, "Se o horário mudou a meio do ano, preencha o último dia e adicione o novo: as aulas já dadas ficam como estavam.")],
    action: slot ? "Salvar" : "Adicionar",
    messages: { 409: "Esta matéria já tem uma aula nessa hora.", 422: "Confira as horas e as datas: o fim vem depois do começo." },
    send: async () => {
      const data = {
        weekday: Number(weekday.value), starts_at: from.value, ends_at: to.value, valid_from: since.value, valid_until: until.value || null,
      };
      if (slot) await api("PUT", `${space}/timetable/${slot.id}`, data);
      else {
        const target = which ? choices[which.value] : { space, course };
        await api("POST", `${target.space}/courses/${target.course.id}/timetable`, data);
      }
      await onSaved();
    },
    extra: (run) => [slot && h("button", { class: "button danger", type: "button", onclick: () => run(async () => {
      await api("DELETE", `${space}/timetable/${slot.id}`);
      await onSaved();
    }) }, "Apagar horário")],
  });
}
