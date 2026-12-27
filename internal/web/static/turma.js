import { api } from "./api.js";
import { clashGuard, slotClashes } from "./choque.js";
import { isoDate } from "./dates.js";
import { field, formDialog, input, select } from "./dialog.js";
import { h } from "./dom.js";
import { createSchool, repeated } from "./escolas.js";
import { manages } from "./periodos.js";
import { readFile, sameName } from "./planilha.js";
import { place } from "./lugar.js";

// readNames lê uma lista colada: um nome por linha, com ou sem número à frente.
export const readNames = (text) => text.split(/\r?\n/)
  .map((line) => line.replace(/^\s*\d+\s*[.ºª)\-–]*\s*/, "").replace(/\s+/g, " ").trim()).filter(Boolean);

// namesField é a lista de alunos, colada ou tirada de um CSV. Mostra quantos são, e
// quais já estão na turma, para conferir antes de enviar.
export function namesField(help, present = []) {
  const area = h("textarea", { rows: "6" });
  const count = h("p", { class: "muted", role: "status" });
  const repeated = h("p", { class: "alert" });
  const check = () => {
    const names = readNames(area.value);
    count.textContent = names.length ? (names.length === 1 ? "1 aluno" : `${names.length} alunos`) : "";
    const again = names.filter((n) => present.some((p) => sameName(p, n)));
    const some = again.slice(0, 3).join(", ") + (again.length > 3 ? ` e mais ${again.length - 3}` : "");
    repeated.textContent = again.length ? `Já na turma: ${some}. Se não forem outras pessoas, tire da lista.` : "";
  };
  area.addEventListener("input", check);

  const problem = h("p", { class: "alert", role: "alert" });
  const which = h("div");
  const file = h("input", { type: "file", accept: ".csv,.tsv,.txt,text/csv,text/plain", hidden: true, "aria-label": "Arquivo CSV" });
  file.addEventListener("change", async () => {
    const [chosen] = file.files;
    file.value = ""; // para poder escolher outra vez o mesmo
    if (!chosen) return;
    problem.textContent = "";
    which.replaceChildren();
    try {
      const { columns, best } = await readFile(chosen);
      const column = select(columns.map((c, i) => [String(i), `${c.title}: ${c.values[0]}…`]), String(best));
      const use = () => {
        area.value = columns[column.value].values.join("\n");
        check();
      };
      column.addEventListener("change", use);
      if (columns.length > 1) which.replaceChildren(field("Coluna com os nomes", column));
      use();
    } catch (e) {
      problem.textContent = e.message;
    }
  });
  const pick = h("button", { class: "button", type: "button", onclick: () => file.click() }, "Abrir arquivo CSV");
  return { area, element: h("div", { class: "group" }, field("Alunos, um por linha", area, help), count, repeated, h("div", {}, pick, file), problem, which) };
}

export async function teacherSelect(space, value) {
  const members = await api("GET", `${space}/members`);
  const active = members.some((m) => m.id === value); // quem dava a matéria pode ter saído
  return select([...(active ? [] : [["", "Sem professor ativo"]]), ...members.map((m) => [m.id, m.name])], active ? value : "");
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

  // Nada vem escolhido: as regras e os bimestres da turma dependem disto.
  const chosen = workspace ? spaces.findIndex((w) => w.id === workspace.id) : -1;
  const where = select([["", "Escolha"], ...spaces.map((w, i) => [String(i), w.kind === "personal" ? "Aula particular" : w.name]), ["new", "Outra escola"]],
    chosen < 0 ? "" : String(chosen));
  where.required = true;
  const existing = h("select");
  const name = input({ required: true, maxlength: "80", placeholder: "7º A" });
  const school = input({ maxlength: "80", autocomplete: "off" });
  const schoolYear = input({ type: "number", min: "2000", max: "2100", required: true, inputmode: "numeric" }, year);
  const subject = input({ required: true, maxlength: "80", placeholder: "Matemática" });
  const planned = optionalCount();
  const names = namesField("Cole a lista de uma planilha, ou abra um arquivo CSV. Ficam numerados por esta ordem. Numa aula particular, deixe vazio: o aluno é o nome acima.");
  const teacher = h("div");
  const existingField = field("Turma", existing);
  const schoolField = field("Nome da escola", school, "Fica só sua, com regras e bimestres próprios. Se a escola usa este app, espere o convite dela.");
  const fresh = h("div", { class: "group" }, field("Nome da turma ou do aluno", name), field("Ano letivo", schoolYear));

  const space = () => spaces[where.value]; // nada, se for uma escola nova
  const sync = () => {
    const isNew = !existing.value;
    fresh.hidden = names.element.hidden = !isNew;
    name.required = schoolYear.required = isNew;
  };
  const changeSpace = () => {
    const list = classes[where.value] ?? [];
    existing.replaceChildren(h("option", { value: "" }, "Turma nova"),
      ...list.map((k) => h("option", { value: k.id }, [k.name, k.school_name, k.school_year].filter(Boolean).join(", "))));
    if (list.some((k) => k.id === classId)) existing.value = classId;
    existingField.hidden = !list.length;
    schoolField.hidden = where.value !== "new";
    school.required = !schoolField.hidden;
    teacher.replaceChildren(...(teachers[where.value] ? [field("Quem dá a matéria", teachers[where.value])] : []));
    teacher.hidden = !teachers[where.value];
    sync();
  };
  where.addEventListener("change", changeSpace);
  existing.addEventListener("change", sync);
  changeSpace();

  formDialog("Adicionar turma", {
    body: [field("Onde", where), schoolField, existingField, fresh, field("Matéria", subject), teacher,
      field("Horas-aula no ano", planned, periodsHelp), names.element],
    action: "Adicionar",
    messages: { 422: "Confira os dados: há um texto vazio ou longo demais, ou mais de 200 alunos." },
    send: async () => {
      let w = space();
      if (!w) {
        // Se a turma falhar, a segunda tentativa usa a escola já criada.
        try {
          w = { id: await createSchool(school.value), kind: "own_school", name: school.value, role: "admin" };
        } catch (e) {
          throw e.status === 409 ? new Error(repeated) : e;
        }
        where.append(h("option", { value: String(spaces.push(w) - 1) }, w.name));
        where.value = String(spaces.length - 1);
        changeSpace();
      }
      const course = {
        subject: subject.value, planned_periods: Number(planned.value), teacher_id: teachers[where.value] ? teachers[where.value].value : me.id,
      };
      let id;
      if (existing.value) id = (await api("POST", `/workspaces/${w.id}/courses`, { ...course, class_id: existing.value })).id;
      else {
        const students = readNames(names.area.value);
        id = (await api("POST", `/workspaces/${w.id}/classes`, {
          name: name.value, school_year: Number(schoolYear.value), course,
          students: !students.length && w.kind === "personal" ? [name.value] : students,
        })).course_id;
      }
      place.go(`/espacos/${w.id}/materias/${id}/alunos`);
    },
  });
}

// editCourse corrige a turma e a matéria, ou arquiva a turma.
export async function editCourse({ workspace, course, group, onSaved }) {
  const space = `/workspaces/${workspace.id}`;
  // Turmas antigas têm só o nome da escola escrito; as novas ficam no espaço dela.
  const written = Boolean(group.school_name);
  const teacher = workspace.kind !== "school" ? null : await teacherSelect(space, course.teacher_id);
  const name = input({ required: true, maxlength: "80" }, group.name);
  const school = input({ maxlength: "80", autocomplete: "off" }, group.school_name);
  const subject = input({ required: true, maxlength: "80" }, course.subject);
  const planned = optionalCount(course.planned_periods);
  const archive = (archived) => api("PATCH", `${space}/classes/${group.id}`, { archived });
  formDialog("Editar turma", {
    body: [field("Nome da turma ou do aluno", name), written && field("Escola", school, "Deixe vazio se for aula particular."),
      field("Matéria", subject), teacher && field("Quem dá a matéria", teacher), field("Horas-aula no ano", planned, periodsHelp)],
    action: "Salvar",
    send: async () => {
      await api("PATCH", `${space}/classes/${group.id}`,
        { name: name.value, ...(written ? { school_name: school.value.trim() || null } : {}) });
      await api("PATCH", `${space}/courses/${course.id}`,
        { subject: subject.value, planned_periods: Number(planned.value), ...(teacher?.value ? { teacher_id: teacher.value } : {}) });
      onSaved();
    },
    extra: (run) => [group.archived_at
      ? h("button", { class: "button", type: "button", onclick: () => run(async () => { await archive(false); onSaved(); }) }, "Reabrir turma")
      : h("button", { class: "button danger", type: "button", onclick: () => run(async () => {
        await archive(true);
        place.go("/turmas");
      }) }, "Arquivar turma"),
    !group.archived_at && h("p", { class: "muted" }, "Arquivar tira a turma das listas, com todas as matérias. Nada se perde, e pode reabri-la.")],
  });
}

const days = ["Segunda", "Terça", "Quarta", "Quinta", "Sexta", "Sábado", "Domingo"];
export const dayName = (weekday) => days[weekday - 1];

// editSlot cria um horário da matéria, ou corrige slot. Com choices, pergunta primeiro a matéria.
export function editSlot({ me, space, course, slot, choices, onSaved }) {
  const which = choices && select(choices.map((c, i) => [String(i), c.label]));
  const weekday = select(days.map((d, i) => [String(i + 1), d]), String(slot?.weekday ?? 1));
  const from = input({ type: "time", required: true }, slot?.starts_at.slice(0, 5));
  const to = input({ type: "time", required: true }, slot?.ends_at.slice(0, 5));
  const since = input({ type: "date", required: true }, slot?.valid_from ?? isoDate(new Date()));
  const until = input({ type: "date" }, slot?.valid_until);
  const guard = clashGuard();
  const el = formDialog(slot ? "Editar horário" : "Adicionar horário", {
    body: [which && field("Turma", which), field("Dia", weekday), h("div", { class: "two" }, field("Começa", from), field("Acaba", to)),
      h("div", { class: "two" }, field("Vale desde", since, !slot && "As aulas aparecem a partir deste dia."), slot && field("Último dia", until)),
      slot && h("p", { class: "muted" }, "Se o horário mudou a meio do ano, preencha o último dia e adicione o novo: as aulas já dadas ficam como estavam.")],
    action: slot ? "Salvar" : "Adicionar",
    messages: { 409: "Esta matéria já tem uma aula nessa hora.", 422: "Confira as horas e as datas: o fim vem depois do começo." },
    send: async () => {
      const data = {
        weekday: Number(weekday.value), starts_at: from.value, ends_at: to.value, valid_from: since.value, valid_until: until.value || null,
      };
      const target = which ? choices[which.value] : { space, course };
      // Só pôr fim a um horário, ou encurtá-lo, não cria choques novos.
      const wider = !slot || slot.weekday !== data.weekday || data.starts_at < slot.starts_at.slice(0, 5) || data.ends_at > slot.ends_at.slice(0, 5)
        || data.valid_from < slot.valid_from || (slot.valid_until && (!data.valid_until || data.valid_until > slot.valid_until));
      if (wider) await guard(el, () => slotClashes(me, { teacher: target.course.teacher_id, ...target, slot: data, skip: slot?.id }));
      if (slot) await api("PUT", `${space}/timetable/${slot.id}`, data);
      else await api("POST", `${target.space}/courses/${target.course.id}/timetable`, data);
      await onSaved();
    },
    extra: (run) => [slot && h("button", { class: "button danger", type: "button", onclick: () => run(async () => {
      await api("DELETE", `${space}/timetable/${slot.id}`);
      await onSaved();
    }) }, "Apagar horário")],
  });
}
