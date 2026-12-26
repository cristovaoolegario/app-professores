import { api } from "./api.js";
import { hour, isoDate, shortDay } from "./dates.js";
import { field, formDialog, input } from "./dialog.js";
import { fill, h } from "./dom.js";
import { courseHead, findCourse, message, schoolName } from "./materia.js";
import { manages } from "./periodos.js";
import { dayName, editCourse, editSlot, namesField, readNames } from "./turma.js";

export async function show(main, me, _setBadge, reload) {
  const [, , ws, , courseId] = location.pathname.split("/");
  const space = `/workspaces/${ws}`;
  const workspace = me.workspaces.find((w) => w.id === ws);
  const { course, group } = workspace ? await findCourse(space, courseId) : {};
  if (!group) {
    message(main, "Alunos", "Esta turma não existe, ou não tem acesso a ela.");
    return;
  }
  const [students, slots] = await Promise.all([api("GET", `${space}/classes/${group.id}/students`), api("GET", `${space}/timetable`)]);
  const today = isoDate(new Date());
  const active = students.filter((s) => !s.left_on);
  const canManage = manages(workspace);
  const canSchedule = canManage || course.teacher_id === me.id;
  const timetable = slots.filter((s) => s.course_id === course.id && (!s.valid_until || s.valid_until >= today));

  const add = () => {
    const names = namesField("Pode colar a lista de uma planilha. Entram no fim da chamada.");
    formDialog("Adicionar alunos", {
      body: names.element,
      action: "Adicionar",
      messages: { 422: "Escreva pelo menos um nome, até 200 de cada vez." },
      send: async () => {
        await api("POST", `${space}/classes/${group.id}/students`, { names: readNames(names.area.value) });
        await reload();
      },
    });
  };

  const edit = (s) => {
    const name = input({ required: true, maxlength: "100" }, s.name);
    const number = input({ type: "number", min: "1", max: "999", required: true, inputmode: "numeric" }, s.roll_number);
    const left = input({ type: "date" }, s.left_on);
    formDialog("Editar aluno", {
      body: [field("Nome", name), field("Número da chamada", number),
        field("Saiu da turma em", left, "Vazio se continua na turma. As notas e as faltas dele ficam guardadas.")],
      action: "Salvar",
      messages: { 409: "Já há um aluno com esse número." },
      send: async () => {
        await api("PATCH", `${space}/classes/${group.id}/students/${s.id}`, { roll_number: Number(number.value), left_on: left.value || null });
        if (name.value.trim() !== s.name) await api("PATCH", `${space}/students/${s.id}`, { name: name.value });
        await reload();
      },
      extra: (run) => [workspace.role === "admin" && h("button", { class: "button danger", type: "button", onclick: () => run(async () => {
        await api("DELETE", `${space}/students/${s.id}?unused=true`);
        await reload();
      }, { 409: "Este aluno já tem notas ou faltas. Preencha a data em que saiu." }) }, "Apagar aluno")],
    });
  };

  const row = (s) => {
    const text = [h("span", { class: "number" }, String(s.roll_number)),
      h("span", { class: "what" }, h("strong", {}, s.name), s.left_on && h("small", {}, `Saiu em ${shortDay(s.left_on)}`))];
    return h("li", { class: s.left_on && "left" }, canManage
      ? h("button", { type: "button", "aria-label": `Editar ${s.name}`, onclick: () => edit(s) }, text, h("span", { class: "go" }, "Editar"))
      : h("div", {}, text));
  };

  const slotRow = (s) => {
    const text = `${dayName(s.weekday)}, ${hour(s.starts_at)} às ${hour(s.ends_at)}`;
    const dates = [s.valid_from > today && `a partir de ${shortDay(s.valid_from)}`, s.valid_until && `até ${shortDay(s.valid_until)}`].filter(Boolean).join(" ");
    const what = h("span", { class: "what" }, h("strong", {}, text), dates && h("small", {}, dates));
    return h("li", {}, canSchedule
      ? h("button", { type: "button", "aria-label": `Editar ${text}`, onclick: () => editSlot({ space, course, slot: s, onSaved: reload }) },
        what, h("span", { class: "go" }, "Editar"))
      : h("div", {}, what));
  };

  fill(main, h("div", { class: "roster" },
    courseHead({
      screen: "Alunos", name: group.name, subject: course.subject, school: schoolName(group.school_name, workspace), students: active.length,
    }),
    group.archived_at && h("p", { class: "notice" }, "Esta turma está arquivada."),
    h("div", { class: "actions" },
      h("a", { class: "button phone-only", href: "chamada" }, "Chamada"), h("a", { class: "button phone-only", href: "notas" }, "Notas"),
      canManage && h("button", { class: "button", type: "button", onclick: () => editCourse({ workspace, course, group, onSaved: reload }) }, "Editar turma")),
    h("div", { class: "columns" },
      h("section", { class: "card", "aria-labelledby": "students-title" },
        h("header", {}, h("h2", { id: "students-title" }, "Alunos"), h("span", {}, String(active.length))),
        students.length ? h("ul", { class: "people" }, students.map(row)) : h("p", { class: "muted" }, "Ainda não há alunos."),
        canManage && h("button", { class: "button", type: "button", onclick: add }, "Adicionar alunos")),
      h("section", { class: "card", "aria-labelledby": "slots-title" },
        h("header", {}, h("h2", { id: "slots-title" }, "Horário")),
        timetable.length ? h("ul", { class: "people" }, timetable.map(slotRow))
          : h("p", { class: "muted" }, "Ainda sem horário. As aulas só aparecem em Hoje, e a chamada só abre, depois de o preencher."),
        canSchedule && h("button", { class: "button", type: "button", onclick: () => editSlot({ space, course, onSaved: reload }) }, "Adicionar horário"))),
    !canManage && h("p", { class: "foot muted" }, "Nas escolas, quem cadastra turmas e alunos é a coordenação.")));
}
