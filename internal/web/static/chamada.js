import { api } from "./api.js";
import { cancelLesson, editLesson } from "./aula.js";
import { addDays, hour, isoDate, longDay, minutes, noClass, parse, periodLength } from "./dates.js";
import { fill, h } from "./dom.js";
import { courseHead, findCourse, message, schoolName } from "./materia.js";

const searchWeeks = 10; // até onde as setas procuram outra aula (passa por cima das férias)

const plural = (n, one, many) => `${n} ${n === 1 ? one : many}`;
const icon = (path) => {
  const svg = document.createElementNS("http://www.w3.org/2000/svg", "svg");
  svg.setAttribute("viewBox", "0 0 24 24");
  svg.setAttribute("aria-hidden", "true");
  svg.append(document.createElementNS(svg.namespaceURI, "path"));
  svg.firstChild.setAttribute("d", path);
  return svg;
};

// neighbor procura a aula desta matéria antes (-1) ou depois (1) desta.
async function neighbor(space, courseId, day, time, step, today) {
  const at = (l) => `${l.day} ${l.starts_at.slice(0, 5)}`;
  const here = `${day} ${time}`;
  for (let i = 0; i <= searchWeeks; i++) {
    const date = isoDate(addDays(parse(day), 7 * i * step));
    const { items, monday } = await api("GET", `${space}/week?date=${date}`);
    const found = items.filter((l) => l.course_id === courseId && l.day <= today && !noClass(l))
      .filter((l) => (step < 0 ? at(l) < here : at(l) > here));
    if (found.length) return found.at(step < 0 ? -1 : 0);
    if (step > 0 && monday > today) return undefined;
  }
  return undefined;
}

export async function show(main, me) {
  const [, , ws, , courseId] = location.pathname.split("/");
  const query = new URLSearchParams(location.search);
  const today = isoDate(new Date());
  const day = query.get("dia") ?? today;
  const time = query.get("hora") ?? "";
  const space = `/workspaces/${ws}`;
  const open = (l) => `${location.pathname}?dia=${l.day}&hora=${l.starts_at.slice(0, 5)}`;

  if (!query.has("dia")) { // vem de outra tela da turma: abre a aula mais recente
    const latest = await neighbor(space, courseId, isoDate(addDays(new Date(), 1)), "", -1, today);
    if (latest) location.replace(open(latest));
    else message(main, "Chamada", "Ainda não houve aulas desta matéria.");
    return;
  }

  const [{ course }, week, settings] = await Promise.all([
    findCourse(space, courseId), api("GET", `${space}/week?date=${day}`), api("GET", space),
  ]);
  const lesson = week.items.find((l) => l.course_id === courseId && l.day === day && l.starts_at.startsWith(time || "?"));
  if (!course || !lesson) {
    message(main, "Chamada", "Não há aula desta matéria neste dia e hora.");
    return;
  }
  const [students, summary, saved, details] = await Promise.all([
    api("GET", `${space}/classes/${course.class_id}/students`),
    api("GET", `${space}/courses/${courseId}/summary`),
    lesson.lesson_id ? api("GET", `${space}/lessons/${lesson.lesson_id}/attendance`) : { marks: {} },
    lesson.lesson_id ? api("GET", `${space}/courses/${courseId}/lessons`) : [],
  ]);

  const registered = details.find((l) => l.id === lesson.lesson_id);
  const guess = lesson.ends_at ? Math.round((minutes(lesson.ends_at) - minutes(lesson.starts_at)) / periodLength) : 1;
  const periods = registered?.periods ?? Math.max(1, guess);
  const mine = course.teacher_id === me.id;
  const future = day > today;
  const off = noClass(lesson);
  const editable = mine && !future && !off;

  let lessonId = lesson.lesson_id;
  let taken = Boolean(lesson.attendance_taken_at);
  let stored = saved.marks; // o que está no servidor
  let marks = { ...stored }; // o que está na tela
  let undo; // o que havia antes de terminar; só enquanto a página está aberta
  let saving = false;

  const changed = () => JSON.stringify(Object.entries(marks).sort()) !== JSON.stringify(Object.entries(stored).sort());

  // As faltas do resumo já contam esta aula: tira-as para somar as da tela.
  const weight = (mark) => (mark === "absent" || (mark === "justified" && settings.justified_counts) ? periods : 0);
  const totals = new Map(summary.map((s) => [s.student_id, {
    before: s.absences.counted - weight(stored[s.student_id]), limit: s.absences.limit,
  }]));

  // Quem já tinha saído não aparece, nem quem ainda estava noutra turma, a não ser que tenha uma falta nesta aula.
  const present = students.filter((s) => stored[s.id]
    || ((!s.left_on || s.left_on > day) && (!s.transferred || s.joined_on <= day)));

  const rows = present.map((s) => {
    const number = h("span", { class: "number" }, String(s.roll_number));
    const count = h("small");
    const toggle = () => set(s.id, marks[s.id] ? undefined : "absent");
    const main = h("button", { class: "student", type: "button", disabled: !editable, onclick: toggle },
      number, h("span", {}, h("strong", {}, s.name), count));
    const justify = h("button", {
      class: "justify", type: "button", disabled: !editable,
      onclick: () => set(s.id, marks[s.id] === "justified" ? "absent" : "justified"),
    });
    // Repete o botão grande para o dedo; o teclado e o leitor de tela só usam o outro.
    const mark = h("button", { class: "mark", type: "button", tabindex: "-1", "aria-hidden": "true", disabled: !editable, onclick: toggle });
    const row = h("li", {}, main, justify, mark);
    const update = () => {
      const value = marks[s.id];
      const { before, limit } = totals.get(s.id) ?? { before: 0, limit: 0 };
      const total = before + weight(value);
      const near = limit > 0 && total > 0 && total * 100 >= limit * settings.absence_warn_percent;
      row.className = value ?? "";
      main.setAttribute("aria-pressed", String(Boolean(value)));
      main.setAttribute("aria-label", `${s.name}, ${{ absent: "faltou", justified: "falta justificada" }[value] ?? "presente"}`);
      mark.textContent = { absent: "F", justified: "FJ" }[value] ?? "•";
      justify.hidden = !value;
      justify.textContent = value === "justified" ? "Justificada" : "Justificar";
      justify.setAttribute("aria-label", `${justify.textContent}: ${s.name}`);
      justify.setAttribute("aria-pressed", String(value === "justified"));
      count.textContent = (total ? plural(total, "falta", "faltas") : "Sem faltas") + (near ? `, o limite é ${limit}` : "");
      count.className = near ? "near" : "";
    };
    return { row, update };
  });

  const summaryText = h("p", { class: "totals" });
  const error = h("p", { class: "alert", role: "alert" });
  const finish = h("button", { class: "button primary", type: "button", onclick: save });
  const done = h("p", { class: "done", role: "status", tabindex: "-1" });
  const undoButton = h("button", { class: "button", type: "button", onclick: revert }, "Desfazer");
  const content = contentField();
  const after = h("div", { class: "after" }, h("div", { class: "result" }, done, undoButton), content.element);

  function set(id, mark) {
    if (saving) return;
    if (mark) marks[id] = mark;
    else delete marks[id];
    update();
  }

  function update() {
    for (const r of rows) r.update();
    const away = Object.keys(marks).length;
    summaryText.replaceChildren(h("strong", {}, plural(present.length - away, "presente", "presentes")), ", ",
      h("strong", { class: "away" }, away ? plural(away, "faltou", "faltaram") : "ninguém faltou"));
    const absences = plural(away, "falta", "faltas");
    const pending = !taken || changed();
    finish.textContent = away ? `Terminar: ${absences}` : "Todo mundo veio";
    finish.hidden = !editable || !pending || !present.length;
    finish.disabled = saving;
    undoButton.disabled = saving;
    if (editButton) editButton.disabled = saving || changed(); // mudar de página perdia as marcas
    after.hidden = pending;
    undoButton.hidden = !undo;
    const text = pending ? "" : `Chamada feita: ${away ? absences : "ninguém faltou"}`;
    if (done.textContent !== text) done.textContent = text;
  }

  // run faz um pedido de cada vez e mostra o erro sem perder as marcas.
  async function run(work) {
    if (saving) return false;
    saving = true;
    error.textContent = "";
    update();
    try {
      await work();
      return true;
    } catch (e) {
      error.textContent = e.message;
      return false;
    } finally {
      saving = false;
      update();
    }
  }

  async function register() {
    try {
      lessonId = (await api("POST", `${space}/courses/${courseId}/lessons`,
        { held_on: day, starts_at: lesson.starts_at.slice(0, 5), periods })).id;
    } catch (e) {
      if (e.status !== 409) throw e;
      // Já foi registada noutro aparelho: usa essa.
      const { items } = await api("GET", `${space}/week?date=${day}`);
      lessonId = items.find((l) => l.course_id === courseId && l.day === day && l.starts_at === lesson.starts_at)?.lesson_id;
      if (!lessonId) throw e;
    }
  }

  async function save() {
    const ok = await run(async () => {
      if (!lessonId) await register();
      const before = taken ? stored : null;
      const next = { ...marks };
      await api("PUT", `${space}/lessons/${lessonId}/attendance`, { marks: next });
      undo = { marks: before };
      stored = next;
      taken = true;
    });
    if (ok) done.focus();
  }

  async function revert() {
    const ok = await run(async () => {
      const path = `${space}/lessons/${lessonId}/attendance`;
      if (undo.marks) {
        await api("PUT", path, { marks: undo.marks });
        stored = undo.marks;
        marks = { ...stored };
      } else {
        await api("DELETE", path);
        stored = {};
        taken = false; // as marcas ficam na tela, para corrigir
      }
      undo = undefined;
    });
    if (ok) (finish.hidden ? done : finish).focus();
  }

  // O conteúdo da aula grava-se sozinho, pouco depois de parar de escrever.
  // keepalive: o pedido chega ao fim mesmo que a pessoa saia da página.
  function contentField() {
    const status = h("p", { class: "muted", role: "status" });
    const area = h("textarea", { id: "content", rows: "2", maxlength: "4000", disabled: !mine });
    let last = area.value = registered?.content_taught ?? "";
    let timer;
    const store = async () => {
      clearTimeout(timer);
      const value = area.value;
      if (value === last || !lessonId) return;
      const before = last;
      last = value;
      status.textContent = "Salvando…";
      try {
        await api("PATCH", `${space}/lessons/${lessonId}`, { content_taught: value.trim() || null },
          { keepalive: true });
        status.textContent = "Salvo.";
      } catch (e) {
        last = before;
        status.textContent = e.message;
      }
    };
    area.addEventListener("input", () => {
      status.textContent = "";
      clearTimeout(timer);
      timer = setTimeout(store, 1000);
    });
    area.addEventListener("change", store);
    addEventListener("pagehide", store);
    return { element: h("div", { class: "content" }, h("label", { for: "content" }, "Escrever o que foi dado"), area, status) };
  }

  const headButton = (label, onclick) => h("button", { class: "button edit-lesson", type: "button", onclick }, label);

  // Depois de mudar a aula, a página abre de novo com o que ficou no servidor.
  async function setCancelled(cancelled, reason) {
    if (!lessonId) await register();
    if (cancelled && taken) await api("DELETE", `${space}/lessons/${lessonId}/attendance`);
    await api("PATCH", `${space}/lessons/${lessonId}`, { cancelled, cancel_reason: reason });
    stored = marks; // nada por gravar: não pergunta ao sair
    location.reload();
  }

  // Uma aula extra pode mudar de dia ou desaparecer; a do horário fica marcada como não dada.
  let editButton = false;
  if (mine && off) {
    editButton = headButton(future ? "Vai haver aula" : "Houve aula", () => run(() => setCancelled(false)));
  } else if (mine && lesson.slot_id) {
    editButton = headButton(future ? "Não vai haver aula" : "Não houve aula",
      () => cancelLesson({ future, taken, mark: (reason) => setCancelled(true, reason) }));
  } else if (mine && registered) {
    editButton = headButton("Editar aula extra", () => editLesson({
      me,
      choices: [{ space, course }],
      lesson: { ...registered, attendance_taken_at: taken },
      onSaved: (d, t) => location.replace(open({ day: d, starts_at: t })),
      onDeleted: () => location.replace(`/semana?data=${day}`),
    }));
  }

  const move = h("p", { class: "move", role: "status" });
  const arrow = (label, path, step, none) => h("button", {
    class: "arrow", type: "button", "aria-label": label,
    onclick: async () => {
      move.textContent = "";
      try {
        const l = await neighbor(space, courseId, day, lesson.starts_at.slice(0, 5), step, today);
        if (l) location.assign(open(l));
        else move.textContent = none;
      } catch (e) {
        move.textContent = e.message;
      }
    },
  }, icon(path));

  let hint = "Todos começam presentes. Toque em quem faltou.";
  if (off) hint = "Esta aula não pede chamada nem conta faltas.";
  else if (!mine) hint = "Só quem dá a matéria faz a chamada.";
  else if (future) hint = "Esta aula ainda não aconteceu.";
  else if (!present.length) hint = "Esta turma ainda não tem alunos.";

  const span = lesson.ends_at ? `${hour(lesson.starts_at)} às ${hour(lesson.ends_at)}` : hour(lesson.starts_at);
  fill(main, h("div", { class: "attendance" },
    courseHead({
      screen: "Chamada", name: lesson.class_name, subject: course.subject,
      school: schoolName(lesson.school_name, settings), students: students.filter((s) => !s.left_on).length,
    }),
    h("div", { class: "lesson" },
      arrow("Aula anterior", "M15 5l-7 7 7 7", -1, "Não há aula antes desta."),
      h("div", {}, h("h2", {}, `${day === today ? "Hoje" : longDay(day)}, ${span}`),
        off && h("p", { class: "off" }, off),
        h("p", {}, `${[course.subject, registered?.topic].filter(Boolean).join(": ")}, vale ${plural(periods, "hora-aula", "horas-aula")}`), editButton),
      arrow("Próxima aula", "M9 5l7 7-7 7", 1, "Esta é a aula mais recente."), move),
    h("p", { class: "hint" }, hint),
    !off && h("ul", { class: "students", "aria-label": "Alunos" }, rows.map((r) => r.row)),
    h("footer", {}, !off && summaryText, error, finish, after)));
  document.body.classList.add("task"); // no celular, o rodapé toma o lugar do menu
  update();

  addEventListener("beforeunload", (event) => {
    if (editable && changed()) event.preventDefault(); // marcas por gravar
  });
}
