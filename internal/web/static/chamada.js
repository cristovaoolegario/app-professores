import { noteAbout } from "./anotar.js";
import { api, isOffline } from "./api.js";
import { cancelLesson, editLesson } from "./aula.js";
import { addDays, hour, isoDate, longDay, minutes, noClass, parse, periodLength } from "./dates.js";
import { fill, h, icon } from "./dom.js";
import { alone, deliver, note, register, sendContent, showWaiting } from "./envio.js";
import { entryKey } from "./fila.js";
import { drop, keep, waitingFor } from "./guardado.js";
import { courseHead, findCourse, message, schoolName } from "./materia.js";
import { query as at, unplanned } from "./planos.js";
import { place } from "./lugar.js";

const searchWeeks = 10; // até onde as setas procuram outra aula (passa por cima das férias)

const plural = (n, one, many) => `${n} ${n === 1 ? one : many}`;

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
  const [, , ws, , courseId] = place.path.split("/");
  const query = new URLSearchParams(place.search);
  const today = isoDate(new Date());
  const day = query.get("dia") ?? today;
  const time = query.get("hora") ?? "";
  const space = `/workspaces/${ws}`;
  const open = (l) => `${place.path}?dia=${l.day}&hora=${l.starts_at.slice(0, 5)}`;

  if (!query.has("dia")) { // vem de outra tela da turma: abre a aula mais recente
    const latest = await neighbor(space, courseId, isoDate(addDays(new Date(), 1)), "", -1, today);
    if (latest) place.replace(open(latest));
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
  // A chamada feita aqui sem internet, se ainda não chegou ao servidor.
  const key = entryKey({ ...lesson, ws });
  const entry = waitingFor(key);
  const onServer = lesson.waiting ? lesson.saved_at : lesson.attendance_taken_at;
  const [students, summary, saved, details] = await Promise.all([
    api("GET", `${space}/classes/${course.class_id}/students`),
    api("GET", `${space}/courses/${courseId}/summary`),
    onServer ? api("GET", `${space}/lessons/${lesson.lesson_id}/attendance`) : { marks: {} },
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
  let queued = Boolean(entry); // feita, mas ainda só neste aparelho
  let stored = entry?.marks ?? saved.marks; // a última chamada terminada
  let marks = { ...stored }; // o que está na tela
  let undo; // o que havia antes de terminar; só enquanto a página está aberta
  let saving = false;

  const changed = () => JSON.stringify(Object.entries(marks).sort()) !== JSON.stringify(Object.entries(stored).sort());

  // As faltas do resumo já contam esta aula: tira-as para somar as da tela.
  const weight = (mark) => (mark === "absent" || (mark === "justified" && settings.justified_counts) ? periods : 0);
  const totals = new Map(summary.map((s) => [s.student_id, {
    before: s.absences.counted - weight(saved.marks[s.student_id]), limit: s.absences.limit,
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
  const after = h("div", { class: "after" }, h("div", { class: "result" }, done, undoButton), content.element, mine && noteSection());

  // Com a chamada feita, é a hora de anotar o que aconteceu com alguém.
  function noteSection() {
    const status = h("p", { role: "status" });
    const write = h("button", { class: "button", type: "button", onclick: () => noteAbout({
      space, group: lesson.class_name, draft: { held_on: day },
      students: present.map((s) => ({ id: s.id, name: s.name, number: s.roll_number,
        hint: { absent: day === today ? "Faltou hoje" : "Faltou", justified: "Falta justificada" }[marks[s.id]] })),
      onSaved: (s) => fill(status, `Anotação salva em ${s.name}. `, h("a", { href: place.path.replace(/chamada$/, `alunos/${s.id}`) }, "Ver o aluno")),
    }) }, "Anotar sobre um aluno");
    const offline = h("p", { class: "muted" }, "Para anotar sobre um aluno, é preciso internet.");
    const draw = () => {
      write.hidden = isOffline();
      offline.hidden = !isOffline();
    };
    addEventListener("rede", draw);
    draw();
    return h("div", { class: "noting" }, write, offline, status);
  }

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
    if (editButton) editButton.disabled = saving || queued || changed(); // mudar de página perdia as marcas
    after.hidden = pending;
    undoButton.hidden = !undo;
    const text = pending ? "" : `${queued ? "Guardada neste aparelho, por enviar" : "Chamada feita"}: ${away ? absences : "ninguém faltou"}`;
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

  const record = (more) => ({
    user: me.id, ws, course_id: courseId, lesson_id: lessonId, day, starts_at: lesson.starts_at.slice(0, 5), periods,
    class_name: lesson.class_name, subject: course.subject, names: Object.fromEntries(present.map((s) => [s.id, s.name])), ...more,
  });

  async function save() {
    const ok = await run(async () => {
      const before = waitingFor(key);
      const old = taken ? stored : null;
      const next = { ...marks };
      try {
        const id = await deliver(record({ marks: next, base: before ? before.base : old }));
        lessonId = id ?? lessonId;
        queued = !id;
      } catch (e) {
        if (waitingFor(key)?.problem) { // fica guardada até a pessoa escolher
          queued = true;
          stored = next;
          taken = true;
          showWaiting(() => place.reload());
        }
        throw e;
      }
      undo = { marks: old, entry: before };
      stored = next;
      taken = true;
    });
    if (ok) done.focus();
  }

  async function revert() {
    const ok = await run(() => alone(async () => { // se está mesmo a ser enviada, espera
      if (queued) { // ainda não saiu daqui: basta repor a fila
        if (undo.entry) keep(undo.entry);
        else drop(key);
        queued = Boolean(undo.entry);
      } else {
        const path = `${space}/lessons/${lessonId}/attendance`;
        if (undo.marks) await api("PUT", path, { marks: undo.marks });
        else await api("DELETE", path);
        await note(record(), lessonId, undo.marks);
      }
      stored = undo.marks ?? {};
      if (undo.marks) marks = { ...stored };
      else taken = false; // as marcas ficam na tela, para corrigir
      undo = undefined;
    }));
    if (ok) (finish.hidden ? done : finish).focus();
  }

  addEventListener("enviada", ({ detail }) => {
    if (detail.key !== key) return;
    lessonId = detail.id;
    queued = Boolean(waitingFor(key));
    update();
  });

  // O conteúdo da aula grava-se sozinho, pouco depois de parar de escrever: fica
  // logo no aparelho e só sai de lá quando o servidor o aceita.
  function contentField() {
    const status = h("p", { class: "muted", role: "status" });
    const area = h("textarea", { id: "content", rows: "2", maxlength: "4000", disabled: !mine });
    const own = `${key}|conteudo`; // como em fila.js
    let server = registered?.content_taught ?? null;
    const waitingHere = mine ? waitingFor(own) : undefined;
    let last = waitingHere ? waitingHere.content : server;
    let timer;
    let busy = false;
    area.value = last ?? "";
    const report = () => {
      const left = waitingFor(own);
      status.textContent = !left ? "Salvo."
        : left.problem ? "Precisa da sua atenção: toque em Ver, no topo." : "Guardado neste aparelho, por enviar.";
    };
    const keepNow = () => {
      clearTimeout(timer);
      const value = area.value.trim() || null;
      if (value === last) return false;
      const before = waitingFor(own);
      try {
        keep({ ...record(), names: undefined, content: value, base: before ? before.base : server, rev: crypto.randomUUID() });
      } catch {
        status.textContent = "Não há espaço neste aparelho para guardar.";
        return false;
      }
      last = value;
      return true;
    };
    const store = async () => {
      if (!keepNow() || busy) return;
      busy = true;
      status.textContent = "Salvando…";
      try {
        while (waitingFor(own) && !waitingFor(own).problem) await sendContent(own);
      } catch {
        // Sem rede: fica na fila, e segue quando ela voltar.
      }
      busy = false;
      report();
    };
    area.addEventListener("input", () => {
      status.textContent = "";
      clearTimeout(timer);
      timer = setTimeout(store, 1000);
    });
    area.addEventListener("change", store);
    // A fechar a página não há tempo para a fila: o pedido sai já, e repeti-lo não faz mal.
    addEventListener("pagehide", () => {
      if (!keepNow() || !lessonId) return;
      const { content, base } = waitingFor(own);
      api("PATCH", `${space}/lessons/${lessonId}`, { content_taught: content, base }, { keepalive: true }).catch(() => {});
    });
    addEventListener("enviada", ({ detail }) => {
      if (detail.key !== own) return;
      server = detail.base;
      lessonId = detail.lesson_id;
      if (!busy) report();
    });
    addEventListener("fila", () => { if (!busy && waitingFor(own)?.problem) report(); });
    if (waitingHere) report();
    // Muitas vezes deu-se o que estava planejado: basta um toque.
    const theme = mine && lesson.plan?.theme;
    const offer = theme && h("button", { class: "link", type: "button", onclick: () => {
      area.value = theme;
      area.dispatchEvent(new Event("input"));
      area.focus();
    } }, `Usar o tema do plano: ${theme}`);
    const showOffer = () => { if (offer) offer.hidden = area.value.trim() !== ""; };
    area.addEventListener("input", showOffer);
    showOffer();
    return { element: h("div", { class: "content" }, h("label", { for: "content" }, "Escrever o que foi dado"), area, offer, status) };
  }

  const planning = mine && (lesson.plan ? "Abrir o plano" : week.makes_plans && unplanned(lesson, new Date()) && "Planejar");
  const headButton = (label, onclick) => h("button", { class: "button edit-lesson", type: "button", onclick }, label);

  // Depois de mudar a aula, a página abre de novo com o que ficou no servidor.
  async function setCancelled(cancelled, reason) {
    lessonId ??= await register(record());
    if (cancelled && taken) await api("DELETE", `${space}/lessons/${lessonId}/attendance`);
    await api("PATCH", `${space}/lessons/${lessonId}`, { cancelled, cancel_reason: reason });
    stored = marks; // nada por gravar: não pergunta ao sair
    place.reload();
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
      onSaved: (d, t) => place.replace(open({ day: d, starts_at: t })),
      onDeleted: () => place.replace(`/semana?data=${day}`),
    }));
  }

  const move = h("p", { class: "move", role: "status" });
  const arrow = (label, drawing, step, none) => h("button", {
    class: "arrow", type: "button", "aria-label": label,
    onclick: async () => {
      move.textContent = "";
      try {
        const l = await neighbor(space, courseId, day, lesson.starts_at.slice(0, 5), step, today);
        if (l) place.go(open(l));
        else move.textContent = none;
      } catch (e) {
        move.textContent = e.message;
      }
    },
  }, icon(drawing));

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
      arrow("Aula anterior", "previous", -1, "Não há aula antes desta."),
      h("div", {}, h("h2", {}, `${day === today ? "Hoje" : longDay(day)}, ${span}`),
        off && h("p", { class: "off" }, off),
        h("p", {}, `${[course.subject, lesson.plan?.theme ?? registered?.topic].filter(Boolean).join(": ")}, vale ${plural(periods, "hora-aula", "horas-aula")}`),
        h("p", { class: "lesson-buttons" }, planning && h("a", { class: "button edit-lesson", href: place.path.replace(/chamada$/, `plano?${at(lesson)}`) }, planning), editButton)),
      arrow("Próxima aula", "next", 1, "Esta é a aula mais recente."), move),
    h("p", { class: "hint" }, hint),
    !off && h("ul", { class: "students", "aria-label": "Alunos" }, rows.map((r) => r.row)),
    h("footer", {}, !off && summaryText, error, finish, after)));
  document.body.classList.add("task"); // no celular, o rodapé toma o lugar do menu
  update();

  addEventListener("beforeunload", (event) => {
    if (editable && changed()) event.preventDefault(); // marcas por gravar
  });
}
