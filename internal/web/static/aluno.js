// A página de um aluno numa matéria: como está e, para quem a dá, as anotações.
import { api } from "./api.js";
import { kinds, noteCount, noteDay, noteDialog, noteForm, putNote } from "./anotar.js";
import { isoDate, shortDay } from "./dates.js";
import { field, formDialog, input, select } from "./dialog.js";
import { fill, h, icon } from "./dom.js";
import { place } from "./lugar.js";
import { findCourse, message, schoolName } from "./materia.js";
import { manages, termWord } from "./periodos.js";

const decimal = new Intl.NumberFormat("pt-BR", { minimumFractionDigits: 1, maximumFractionDigits: 2, useGrouping: false });
const show = (value) => decimal.format(value / 100);

// history conta por onde o aluno passou.
export function history(s) {
  if (s.left_on) return s.to_class ? `Passou para ${s.to_class} em ${shortDay(s.left_on)}` : `Saiu em ${shortDay(s.left_on)}`;
  return s.transferred && `Veio de ${s.from_class ?? "outra turma"} em ${shortDay(s.joined_on)}`;
}

// standing diz como lê o resumo quem mostra as médias: só os períodos que já começaram.
export function standing(allTerms, year, settings) {
  const all = allTerms.filter((t) => t.school_year === year);
  const today = isoDate(new Date());
  const word = termWord(all);
  return {
    word,
    terms: all.filter((t) => t.starts_on <= today).map((t) => ({ number: t.number, name: `${t.number}º ${word}` })),
    average: (row, term) => row?.terms?.find((t) => t.number === term.number)?.average ?? null,
    grade: (value) => h("strong", { class: value === null ? "muted" : value >= settings.pass_mark ? "good" : "bad" }, value === null ? "–" : show(value)),
  };
}

export const nearLimit = (absences) => ["near", "over"].includes(absences?.level);

// needText diz o que falta para passar, contando com as médias que tem agora.
function needText(row, word, passMark) {
  const { average, remaining, needed, reachable, passed } = row?.forecast ?? {};
  if (average === undefined) return "";
  const pass = show(passMark);
  if (average === null) return "Ainda sem notas.";
  if (!remaining) return passed ? `Fecha o ano com ${show(average)}.` : `Fica com ${show(average)}, abaixo de ${pass}.`;
  if (!needed) return `Já garantiu ${pass}.`;
  if (!reachable) return `Já não chega a ${pass} só com as notas: precisa de recuperação.`;
  return remaining === 1 ? `Precisa de ${show(needed)} no ${word} que falta para fechar o ano com ${pass}.`
    : `Precisa de ${show(needed)} em cada um dos ${remaining} ${word}s que faltam para fechar o ano com ${pass}.`;
}

function move({ space, group, workspace, student, targets, onSaved }) {
  const today = isoDate(new Date());
  const label = (k) => (k.school_name === group.school_name ? k.name : `${k.name}, ${schoolName(k.school_name, workspace)}`);
  const which = select([["", "Escolha a turma"], ...targets.map((k) => [k.id, label(k)])]);
  which.required = true;
  const date = input({ type: "date", required: true, max: today }, today);
  formDialog(`Mudar ${student.name} de turma`, {
    body: [field("Turma nova", which), field("A partir de", date, "Nesse dia já conta na turma nova."),
      h("p", { class: "muted" }, `As notas e as faltas ficam guardadas em ${group.name}. Na turma nova, começa sem notas e sem faltas.`)],
    action: "Mudar de turma",
    send: async () => {
      await api("POST", `${space}/classes/${group.id}/students/${student.id}/transfer`, { class_id: which.value, moved_on: date.value });
      await onSaved();
    },
  });
}

// lossText avisa do que se perde ao apagar um aluno. Das anotações, só diz que existem.
const lossText = ({ diary, notes, reports }) => `${[diary && "Este aluno já tem notas ou faltas.",
  notes && "Há anotações de professores sobre este aluno, que só quem as escreveu vê.",
  reports && "Há pareceres sobre este aluno."].filter(Boolean).join(" ")} Se só saiu da turma, preencha a data. Apagar tira tudo dele, em todas as turmas, e não dá para desfazer.`;

function edit(context) {
  const { space, group, workspace, student: s, onSaved, onDeleted } = context;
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
      await onSaved();
    },
    extra: (run) => [!s.left_on && h("button", { class: "button", type: "button", onclick: async () => {
      let targets;
      await run(async () => {
        targets = (await api("GET", `${space}/classes`)).filter((k) => k.id !== group.id && k.school_year === group.school_year);
        if (!targets.length) throw new Error(`Não há outra turma de ${group.school_year}. Crie-a primeiro, em Turmas.`);
      });
      if (!el.open) move({ ...context, targets });
    } }, "Mudar de turma"), workspace.role === "admin" && h("button", { class: "button danger", type: "button", onclick: (event) => run(async () => {
      try {
        await api("DELETE", `${space}/students/${s.id}${sure ? "" : "?unused=true"}`);
      } catch (e) {
        if (e.status !== 409) throw e;
        const records = await api("GET", `${space}/students/${s.id}/records`);
        sure = true; // só o segundo toque apaga o que ele já tem
        event.target.textContent = records.reports || (records.diary && records.notes) ? "Apagar com tudo" : records.diary ? "Apagar com as notas e as faltas" : "Apagar com as anotações";
        throw new Error(lossText(records));
      }
      onDeleted();
    }) }, "Apagar aluno")],
  });
}

let composer; // a anotação que se está a escrever nesta página
let guarded = false;

export async function open(main, me, _setBadge, reload) {
  const [, , ws, , courseId, , studentId] = place.path.split("/");
  const space = `/workspaces/${ws}`;
  const workspace = me.workspaces.find((w) => w.id === ws);
  const { course, group } = workspace ? await findCourse(space, courseId) : {};
  if (!group) {
    message(main, "Aluno", "Esta turma não existe, ou não tem acesso a ela.");
    return;
  }
  const mine = course.teacher_id === me.id;
  const path = `${space}/students/${studentId}/notes`;
  const [students, summary, terms, settings] = await Promise.all([
    api("GET", `${space}/classes/${group.id}/students`), api("GET", `${space}/courses/${courseId}/summary`), api("GET", `${space}/terms`), api("GET", space),
  ]);
  const student = students.find((s) => s.id === studentId);
  if (!student) {
    message(main, "Aluno", "Este aluno não está nesta turma.");
    return;
  }
  let notes = mine ? await api("GET", path).catch((e) => {
    if (e.status) throw e;
    return null; // sem internet, mostra o resto
  }) : null;

  const base = place.path.replace(/\/alunos\/[^/]+$/, "");
  const row = summary.find((s) => s.student_id === studentId);
  const read = standing(terms, group.school_year, settings);
  const absences = row?.absences ?? { counted: 0, limit: 0 };
  const need = needText(row, read.word, settings.pass_mark);
  const of = absences.limit ? ` de ${absences.limit}` : "";
  const missed = h("strong", { class: nearLimit(absences) && "near" }, String(absences.counted));

  const only = students.length === 1 && workspace.kind === "personal"; // uma aula particular
  const number = /^\d/.test(group.name) ? `Número ${student.roll_number} do ${group.name}` : `Número ${student.roll_number}, ${group.name}`;
  const head = h("header", { class: "student-head" },
    h("a", { class: "arrow", href: `${base}/alunos`, "aria-label": `Voltar para os alunos: ${group.name}` }, icon("previous")),
    h("div", {}, h("h1", {}, student.name),
      h("p", {}, !only && `${number}, `, h("span", { class: !only && "pc-only" }, `${course.subject}, `), schoolName(group.school_name, workspace)),
      history(student) && h("p", {}, history(student))),
    manages(workspace) && h("button", { class: "button", type: "button", onclick: () => edit({
      space, group, workspace, student, onSaved: reload, onDeleted: () => place.replace(`${base}/alunos`),
    }) }, "Editar"));

  const title = h("h2", { id: "notes-title", tabindex: "-1" });
  const status = h("div", { role: "status" });
  const error = h("p", { class: "alert", role: "alert" });
  const list = h("ul", { class: "notes" });

  const undo = (note) => async (event) => {
    event.target.disabled = true;
    error.textContent = "";
    try {
      insert(await putNote(space, studentId, note, null));
    } catch (e) {
      error.textContent = e.message;
      event.target.disabled = false;
    }
  };
  const drawNotes = (gone) => {
    title.textContent = notes.length ? noteCount(notes.length) : "Anotações";
    fill(status, gone && h("p", { class: "gone" }, "Anotação apagada.", h("button", { class: "link", type: "button", onclick: undo(gone) }, "Desfazer")));
    fill(list, notes.length ? notes.map((n) => h("li", {},
      h("div", {}, h("strong", {}, noteDay(n.held_on)), h("span", { class: "kind", tint: kinds[n.kind][1] }, kinds[n.kind][0]),
        h("button", { class: "link", type: "button", "aria-label": `Editar a anotação de ${noteDay(n.held_on).toLowerCase()}`, onclick: () => change(n) }, "Editar")),
      h("p", {}, n.body))) : h("li", { class: "muted" }, `Ainda não anotou nada sobre ${student.name}.`));
  };
  // insert põe a anotação no lugar dela: as mais recentes primeiro.
  const insert = (note) => {
    const old = notes.findIndex((n) => n.id === note.id);
    if (notes[old]?.held_on === note.held_on) notes[old] = note;
    else {
      notes = notes.filter((n) => n.id !== note.id);
      const at = notes.findIndex((n) => n.held_on <= note.held_on);
      notes.splice(at < 0 ? notes.length : at, 0, note);
    }
    error.textContent = "";
    drawNotes();
    title.focus();
  };
  const change = (note) => noteDialog("Editar a anotação", {
    space, student, note, onSaved: insert,
    onRemoved: () => {
      notes = notes.filter((n) => n.id !== note.id);
      error.textContent = "";
      drawNotes(note);
    },
    onChanged: async () => {
      notes = await api("GET", path).catch(() => notes);
      drawNotes();
    },
  });

  const inline = h("section", { class: "card pc-only", "aria-labelledby": "write-title" });
  const compose = (draft) => {
    composer = noteForm({ space, student, draft, onSaved: (note) => {
      compose();
      insert(note);
    } });
    fill(inline, h("h2", { id: "write-title" }, "Anotar"), composer.element);
  };
  if (notes) {
    compose(composer?.values()); // depois de editar o aluno, o que se escrevia continua lá
    drawNotes();
    document.body.classList.add("task"); // no celular, o rodapé toma o lugar do menu
    if (!guarded) addEventListener("beforeunload", (event) => { if (composer.dirty()) event.preventDefault(); });
    guarded = true;
  }

  const line = (label, value) => h("p", { class: "stat" }, h("span", {}, label), value);
  fill(main, h("div", { class: "student-page" }, head,
    h("div", { class: "student-body" },
      h("div", { class: "phone-only standing" },
        h("div", { class: "boxes" },
          read.terms.map((t) => h("a", { href: `${base}/notas?periodo=${t.number}` }, h("span", {}, t.name), read.grade(read.average(row, t)))),
          h("a", { href: `${base}/chamada` }, h("span", {}, `Faltas${of}`), missed)),
        need && h("p", {}, need)),
      mine && h("div", { class: "student-notes" }, notes && inline,
        h("section", { class: "card", "aria-labelledby": notes ? "notes-title" : undefined, "aria-label": notes ? undefined : "Anotações" },
          notes ? [h("header", {}, title, h("span", { class: "phone-only" }, "Só você vê")), status, error, list]
            : h("p", { class: "muted" }, "Para ver as anotações e escrever outras, é preciso internet."))),
      h("section", { class: "card pc-only", "aria-labelledby": "standing-title" }, h("h2", { id: "standing-title" }, "Como está"),
        read.terms.map((t) => line(`Média do ${t.name}`, read.grade(read.average(row, t)))),
        line(absences.limit ? `Faltas, de ${absences.limit}` : "Faltas", missed.cloneNode(true)),
        need && h("p", { class: "need" }, need),
        h("a", { class: "button", href: `${base}/notas` }, "Ver as notas"), h("a", { class: "button", href: `${base}/chamada` }, "Ver a chamada"))),
    notes && h("footer", { class: "phone-only" }, h("button", { class: "button primary", type: "button",
      onclick: () => noteDialog(`Anotar sobre ${student.name}`, { space, student, onSaved: insert }) }, "Anotar"))));
}
