import { api } from "./api.js";
import { hour, isoDate, shortDay } from "./dates.js";
import { field, formDialog, input, select } from "./dialog.js";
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
  const [students, slots] = await Promise.all([api("GET", `${space}/classes/${group.id}/students`), api("GET", `${space}/timetable`)]);
  const today = isoDate(new Date());
  const active = students.filter((s) => !s.left_on);
  const canManage = manages(workspace);
  const canSchedule = canManage || course.teacher_id === me.id;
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

  const move = (s, targets) => {
    const label = (k) => (k.school_name === group.school_name ? k.name : `${k.name}, ${schoolName(k.school_name, workspace)}`);
    const which = select([["", "Escolha a turma"], ...targets.map((k) => [k.id, label(k)])]);
    which.required = true;
    const date = input({ type: "date", required: true, max: today }, today);
    formDialog(`Mudar ${s.name} de turma`, {
      body: [field("Turma nova", which), field("A partir de", date, "Nesse dia já conta na turma nova."),
        h("p", { class: "muted" }, `As notas e as faltas ficam guardadas em ${group.name}. Na turma nova, começa sem notas e sem faltas.`)],
      action: "Mudar de turma",
      send: async () => {
        await api("POST", `${space}/classes/${group.id}/students/${s.id}/transfer`, { class_id: which.value, moved_on: date.value });
        await reload();
      },
    });
  };

  // history conta por onde o aluno passou.
  const history = (s) => {
    if (s.left_on) return s.to_class ? `Passou para ${s.to_class} em ${shortDay(s.left_on)}` : `Saiu em ${shortDay(s.left_on)}`;
    return s.transferred && `Veio de ${s.from_class ?? "outra turma"} em ${shortDay(s.joined_on)}`;
  };

  const edit = (s) => {
    const name = input({ required: true, maxlength: "100" }, s.name);
    const number = input({ type: "number", min: "1", max: "999", required: true, inputmode: "numeric" }, s.roll_number);
    const left = input({ type: "date" }, s.left_on);
    let sure = false;
    const el = formDialog("Editar aluno", {
      body: [field("Nome", name), field("Número da chamada", number),
        s.to_class ? h("p", { class: "muted" }, `${history(s)}. Para voltar, mude-o de turma a partir de ${s.to_class}.`)
          : field("Saiu da turma em", left, "Vazio se continua na turma. As notas e as faltas dele ficam guardadas.")],
      action: "Salvar",
      messages: { 409: "Já há um aluno com esse número." },
      send: async () => {
        await api("PATCH", `${space}/classes/${group.id}/students/${s.id}`, { roll_number: Number(number.value), left_on: s.to_class ? undefined : left.value || null });
        if (name.value.trim() !== s.name) await api("PATCH", `${space}/students/${s.id}`, { name: name.value });
        await reload();
      },
      extra: (run) => [!s.left_on && h("button", { class: "button", type: "button", onclick: async () => {
        let targets;
        await run(async () => {
          targets = (await api("GET", `${space}/classes`)).filter((k) => k.id !== group.id && k.school_year === group.school_year);
          if (!targets.length) throw new Error(`Não há outra turma de ${group.school_year}. Crie-a primeiro, em Turmas.`);
        });
        if (!el.open) move(s, targets);
      } }, "Mudar de turma"), workspace.role === "admin" && h("button", { class: "button danger", type: "button", onclick: (event) => run(async () => {
        try {
          await api("DELETE", `${space}/students/${s.id}${sure ? "" : "?unused=true"}`);
        } catch (e) {
          if (e.status !== 409) throw e;
          sure = true; // só o segundo toque apaga as notas e as faltas
          event.target.textContent = "Apagar com as notas e as faltas";
          throw new Error("Este aluno já tem notas ou faltas. Se só saiu da turma, preencha a data. Apagar tira tudo dele, em todas as turmas, e não dá para desfazer.");
        }
        await reload();
      }) }, "Apagar aluno")],
    });
  };

  const row = (s) => {
    const text = [h("span", { class: "number" }, String(s.roll_number)),
      h("span", { class: "what" }, h("strong", {}, s.name), history(s) && h("small", {}, history(s)))];
    return h("li", { class: s.left_on && "left" }, canManage
      ? h("button", { type: "button", "aria-label": `Editar ${s.name}`, onclick: () => edit(s) }, text, h("span", { class: "go" }, "Editar"))
      : h("div", {}, text));
  };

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
      screen: "Alunos", name: group.name, subject: course.subject, school: schoolName(group.school_name, workspace), students: active.length,
    }),
    group.archived_at && h("p", { class: "notice" }, "Esta turma está arquivada."),
    h("div", { class: "actions" },
      ["Chamada", "Notas", "Aulas"].map((name) => h("a", { class: "button phone-only", href: `/espacos/${ws}/materias/${courseId}/${name.toLowerCase()}` }, name)),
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
        canSchedule && h("button", { class: "button", type: "button", onclick: () => editSlot({ me, space, course, onSaved: reload }) }, "Adicionar horário"))),
    !canManage && h("p", { class: "foot muted" }, "Nas escolas, quem cadastra turmas e alunos é a coordenação.")));
}
