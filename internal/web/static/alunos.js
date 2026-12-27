import { history, nearLimit, standing } from "./aluno.js";
import { noteCount } from "./anotar.js";
import { api } from "./api.js";
import { hour, isoDate, shortDay } from "./dates.js";
import { formDialog } from "./dialog.js";
import { fill, h } from "./dom.js";
import { courseHead, findCourse, message, schoolName } from "./materia.js";
import { manages } from "./periodos.js";
import { dayName, editCourse, editSlot, namesField, readNames } from "./turma.js";
import { place } from "./lugar.js";

export async function show(main, me, _setBadge, reload) {
  const [, , ws, , courseId] = place.path.split("/");
  const space = `/workspaces/${ws}`;
  const workspace = me.workspaces.find((w) => w.id === ws);
  const { course, group } = workspace ? await findCourse(space, courseId) : {};
  if (!group) {
    message(main, "Alunos", "Esta turma não existe, ou não tem acesso a ela.");
    return;
  }
  const mine = course.teacher_id === me.id;
  const path = `${space}/courses/${courseId}`;
  const [students, slots, summary, terms, settings, counts] = await Promise.all([
    api("GET", `${space}/classes/${group.id}/students`), api("GET", `${space}/timetable`), api("GET", `${path}/summary`),
    api("GET", `${space}/terms`), api("GET", space), mine ? api("GET", `${path}/notes`) : [],
  ]);
  const today = isoDate(new Date());
  const active = students.filter((s) => !s.left_on);
  const canManage = manages(workspace);
  const canSchedule = canManage || mine;
  const timetable = slots.filter((s) => s.course_id === course.id && (!s.valid_until || s.valid_until >= today));

  const add = () => {
    const names = namesField("Cole a lista de uma planilha, ou abra um arquivo CSV. Entram no fim da chamada, por esta ordem.", active.map((s) => s.name));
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

  const read = standing(terms, group.school_year, settings);
  const latest = read.terms.at(-1);
  const rows = students.map((s) => {
    const result = summary.find((r) => r.student_id === s.id);
    return { ...s, result, absences: result?.absences ?? { counted: 0, limit: 0 }, notes: counts.find((c) => c.student_id === s.id)?.notes ?? 0,
      href: `${place.path}/${s.id}`, history: history(s) };
  });

  // No celular, uma linha por aluno, toda ela para tocar.
  const line = (s) => {
    const average = latest && read.average(s.result, latest);
    const { counted } = s.absences;
    const missed = counted === 1 ? "1 falta" : counted ? `${counted} faltas` : latest ? "sem faltas" : "Sem faltas";
    return h("li", { class: s.left_on && "left" }, h("a", { href: s.href },
      h("span", { class: "number" }, String(s.roll_number)),
      h("span", { class: "what" }, h("strong", {}, s.name),
        h("small", {}, latest && (average === null ? "Sem notas, " : ["Média ", read.grade(average), ", "]), h("span", { class: nearLimit(s.absences) && "near" }, missed)),
        s.history && h("small", {}, s.history)),
      s.notes > 0 && h("small", { class: "count" }, noteCount(s.notes))));
  };

  const cells = (s) => h("tr", { class: s.left_on && "left" }, h("td", { class: "number" }, String(s.roll_number)),
    h("th", { scope: "row" }, h("a", { href: s.href }, s.name), s.history && h("small", {}, s.history)),
    read.terms.map((t) => h("td", {}, read.grade(read.average(s.result, t)))),
    h("td", {}, !s.absences.counted ? h("span", { class: "muted" }, "Nenhuma")
      : nearLimit(s.absences) ? h("span", { class: "near" }, `${s.absences.counted} de ${s.absences.limit}`) : String(s.absences.counted)),
    mine && h("td", {}, s.notes > 0 && h("strong", {}, String(s.notes))));
  const table = () => h("table", { class: "pc-only" }, h("thead", {}, h("tr", {},
    h("th", { scope: "col", class: "number" }, "Nº"), h("th", { scope: "col" }, "Aluno"), read.terms.map((t) => h("th", { scope: "col" }, t.name)),
    h("th", { scope: "col" }, "Faltas"), mine && h("th", { scope: "col" }, "Anotações"))), h("tbody", {}, rows.map(cells)));

  const slotRow = (s) => {
    const text = `${dayName(s.weekday)}, ${hour(s.starts_at)} às ${hour(s.ends_at)}`;
    const dates = [s.valid_from > today && `a partir de ${shortDay(s.valid_from)}`, s.valid_until && `até ${shortDay(s.valid_until)}`].filter(Boolean).join(" ");
    const what = h("span", { class: "what" }, h("strong", {}, text), dates && h("small", {}, dates));
    return h("li", {}, canSchedule
      ? h("button", { type: "button", "aria-label": `Editar ${text}`, onclick: () => editSlot({ me, space, course, slot: s, onSaved: reload }) },
        what, h("span", { class: "go" }, "Editar"))
      : h("div", {}, what));
  };

  fill(main, h("div", { class: "roster" },
    courseHead({
      screen: "Alunos", name: group.name, subject: course.subject, school: schoolName(group.school_name, workspace), students: active.length, tabs: true,
    }),
    group.archived_at && h("p", { class: "notice" }, "Esta turma está arquivada."),
    canManage && h("div", { class: "actions" }, h("button", { class: "button", type: "button", onclick: () => editCourse({ workspace, course, group, onSaved: reload }) }, "Editar turma")),
    h("p", { class: "hint phone-only" }, [active.length === 1 ? "1 aluno." : `${active.length} alunos.`,
      latest && `Médias do ${latest.name}.`, mine && "Só você vê as anotações."].filter(Boolean).join(" ")),
    h("div", { class: "columns" },
      h("section", { class: "card students-card", "aria-labelledby": "students-title" },
        h("header", { class: "pc-only" }, h("h2", { id: "students-title" }, "Alunos"), mine && h("span", {}, "Só você vê as anotações")),
        students.length ? [h("ul", { class: "people phone-only" }, rows.map(line)), table()] : h("p", { class: "muted" }, "Ainda não há alunos."),
        canManage && h("button", { class: "button", type: "button", onclick: add }, "Adicionar alunos")),
      h("section", { class: "card", "aria-labelledby": "slots-title" },
        h("header", {}, h("h2", { id: "slots-title" }, "Horário")),
        timetable.length ? h("ul", { class: "people" }, timetable.map(slotRow))
          : h("p", { class: "muted" }, "Ainda sem horário. As aulas só aparecem em Hoje, e a chamada só abre, depois de o preencher."),
        canSchedule && h("button", { class: "button", type: "button", onclick: () => editSlot({ me, space, course, onSaved: reload }) }, "Adicionar horário"))),
    !canManage && h("p", { class: "foot muted" }, "Nas escolas, quem cadastra turmas e alunos é a coordenação.")));
}
