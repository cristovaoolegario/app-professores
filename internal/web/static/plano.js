import { api, isOffline } from "./api.js";
import { addDays, hour, isoDate, longDay, minutes, noClass, nowMinutes, weekday } from "./dates.js";
import { dialog, field, input } from "./dialog.js";
import { classColors, fill, h, icon, tile } from "./dom.js";
import { place } from "./lugar.js";
import { courseHead, findCourse, message, schoolName } from "./materia.js";
import { clock, dayText, lengthOf, over, query, ruler, script, span, titleOf, totalOf } from "./planos.js";

const copyWeeks = 4; // até onde se procuram outras aulas para usar o plano
const plural = (n, one, many) => `${n} ${n === 1 ? one : many}`;

export async function show(main, me) {
  const [, , ws, , courseId] = place.path.split("/");
  const asked = new URLSearchParams(place.search);
  const [day, time] = [asked.get("dia") ?? "", asked.get("hora") ?? ""];
  const space = `/workspaces/${ws}`;
  if (!/^\d{4}-\d{2}-\d{2}$/.test(day) || !/^\d{2}:\d{2}$/.test(time)) {
    message(main, "Plano de aula", "Não há aula desta matéria neste dia e hora.");
    return;
  }
  const [{ course, group }, week, settings] = await Promise.all([
    findCourse(space, courseId), api("GET", `${space}/week?date=${day}`), api("GET", space),
  ]);
  const lesson = week.items.find((l) => l.course_id === courseId && l.day === day && l.starts_at.startsWith(time));
  const mine = course?.teacher_id === me.id;
  let plan = lesson?.plan;
  // A semana só traz os planos de quem dá a matéria, e só os das aulas que há.
  if (course && (!lesson || !mine)) {
    plan = (await api("GET", `${space}/courses/${courseId}/plans`)).find((p) => p.day === day && p.starts_at.startsWith(time));
  }
  if (!course || (!lesson && !plan)) {
    message(main, "Plano de aula", "Não há aula desta matéria neste dia e hora.");
    return;
  }
  if (!plan && !mine) {
    message(main, "Plano de aula", "Esta aula ainda não tem plano.");
    return;
  }
  const base = `/espacos/${ws}/materias/${courseId}`;
  const at = { day, starts_at: time };
  const today = day === isoDate(new Date());
  const context = {
    main, me, space, base, course, lesson, plan, mine, day, time, today,
    here: `${base}/plano?${query(at)}`,
    api: `${space}/courses/${courseId}/plans/${day}/${time}`,
    back: today ? { href: "/hoje", label: "Voltar para Hoje" } : { href: `/semana?data=${day}`, label: "Voltar para a Semana" },
    name: group.name, school: schoolName(group.school_name, settings), students: course.students,
    when: `${today ? "Hoje" : longDay(day)}, ${lesson ? span(lesson) : hour(time)}`,
  };
  document.body.classList.add("task"); // no celular, o rodapé toma o lugar do menu
  if (mine && (!plan || asked.has("editar"))) edit(context);
  else view(context);
}

const head = (c, title, back) => courseHead({
  screen: "Aulas", title, name: c.name, subject: c.course.subject, school: c.school, students: c.students, back,
});

const bar = (c, back, detail, ...tools) => h("div", { class: "plan-bar" },
  h("a", { class: "arrow pc-only", href: back.href, "aria-label": back.label }, icon("previous")),
  h("div", {}, h("h2", {}, c.when), h("p", { class: "phone-only" }, detail)), tools);

function view(c) {
  const { plan, lesson, mine, day } = c;
  const off = lesson ? noClass(lesson) : "Já não há aula neste dia e hora";
  const steps = h("ol", { class: "steps" });
  const line = h("div");
  const status = h("p", { class: "muted", role: "status" });
  const error = h("p", { class: "alert", role: "alert" });

  const draw = () => {
    const now = new Date();
    const live = !off && day === isoDate(now);
    let end = minutes(c.time);
    const parts = plan.steps.map((s) => {
      const from = end;
      end += s.minutes;
      return { ...s, from, left: end - nowMinutes(now), current: live && from <= nowMinutes(now) && end > nowMinutes(now), past: live && end <= nowMinutes(now) };
    });
    fill(line, parts.length > 0 && ruler(`Roteiro: ${script(plan.steps)}`, parts.map((s) => ({ minutes: s.minutes, kind: s.current ? "now" : s.past ? "past" : "" }))));
    fill(steps, parts.map((s) => h("li", { class: s.current && "now", "aria-current": s.current && "step" },
      h("span", { class: "time" }, clock(s.from)),
      h("div", {},
        h("p", { class: "step-head" }, h("strong", {}, s.title), h("span", {}, `${s.minutes} min`)),
        s.current && h("p", { class: "left" }, `Agora, ${s.left === 1 ? "falta" : "faltam"} ${s.left} min`),
        s.text && h("p", { class: "text" }, s.text)))));
  };
  draw();
  setInterval(() => document.hidden || draw(), 15_000);
  document.addEventListener("visibilitychange", () => document.hidden || draw());

  const copy = h("button", { class: "button", type: "button", onclick: async () => {
    error.textContent = "";
    status.textContent = "";
    copy.disabled = true;
    try {
      await copyTo(c, (n) => { status.textContent = `Copiado para ${plural(n, "aula", "aulas")}.`; });
    } catch (e) {
      error.textContent = e.message;
    }
    copy.disabled = false;
  } }, "Usar em outra aula");
  const attendance = `${c.base}/chamada?${query({ day, starts_at: c.time })}`;
  const future = day > isoDate(new Date());

  fill(c.main, h("div", { class: "plan" },
    head(c, "Plano", c.back),
    bar(c, c.back, `${c.course.subject}, ${c.school}`, mine && h("a", { class: "button", href: `${c.here}&editar` }, "Editar o plano")),
    h("div", { class: "plan-body" },
      h("section", { class: "card", "aria-labelledby": "theme" },
        off && h("p", { class: "plan-off" }, `${off}.`),
        h("h2", { class: "theme", id: "theme" }, plan.theme), line, steps,
        !plan.steps.length && h("p", { class: "muted" }, "Sem roteiro.")),
      plan.bring && h("section", { class: "card bring" }, h("h3", {}, "Levar"), h("p", { class: "text" }, plan.bring))),
    h("footer", { class: "plan-actions" }, status, error, mine && copy,
      lesson && h("a", { class: future || off || !mine ? "button" : "button primary", href: attendance },
        future || off ? "Abrir a aula" : lesson.attendance_taken_at || !mine ? "Ver a chamada" : "Fazer a chamada"))));
}

// copyTo deixa escolher as aulas que recebem uma cópia deste plano, em todos os espaços.
async function copyTo(c, onDone) {
  const now = new Date();
  const total = totalOf(c.plan.steps);
  const spaces = await Promise.all(c.me.workspaces.map(async (w) => {
    const space = `/workspaces/${w.id}`;
    const [courses, ...weeks] = await Promise.all([api("GET", `${space}/courses`),
      ...Array.from({ length: copyWeeks }, (_, i) => api("GET", `${space}/week?date=${isoDate(addDays(now, 7 * i))}`))]);
    return {
      courses: courses.filter((x) => x.teacher_id === c.me.id),
      lessons: weeks.flatMap((x) => x.items).filter((l) => l.teacher_id === c.me.id && !noClass(l) && !l.attendance_taken_at && !over(l, now)
        && !(l.course_id === c.course.id && l.day === c.day && l.starts_at.startsWith(c.time))).map((l) => ({ ...l, space })),
    };
  }));
  const colors = classColors(spaces.flatMap((s) => s.courses));
  const other = (l) => Number(l.course_id !== c.course.id); // primeiro as desta matéria
  const lessons = spaces.flatMap((s) => s.lessons)
    .sort((a, b) => other(a) - other(b) || a.day.localeCompare(b.day) || a.starts_at.localeCompare(b.starts_at));
  const picked = new Set();
  let done = 0;

  const rows = h("ul", { class: "targets" });
  const warning = h("p", { class: "plan-off", role: "status" });
  const error = h("p", { class: "alert", role: "alert" });
  const send = h("button", { class: "button primary", type: "button", onclick: copy });
  const when = (l) => `${dayText(l.day)}, ${hour(l.starts_at)}`;
  const buttons = lessons.map((l) => {
    const note = h("small");
    const button = h("button", { type: "button", onclick: () => {
      if (!picked.delete(l)) picked.add(l);
      update();
    } }, tile(l.class_name, colors.get(l.class_id)), h("span", { class: "what" }, h("strong", {}, when(l)), note), icon("check"));
    return { l, note, button };
  });
  function update(busy = false) {
    for (const { l, note, button } of buttons) {
      note.textContent = l.plan ? `Já tem plano: ${titleOf(l)}` : `${l.course_id === c.course.id ? "" : `${l.subject}, `}${lengthOf(l)} min, sem plano`;
      button.disabled = busy || Boolean(l.plan);
      button.setAttribute("aria-pressed", String(picked.has(l)));
    }
    const short = [...picked].filter((l) => lengthOf(l) < total);
    warning.textContent = !short.length ? ""
      : short.length === 1 ? `A aula de ${weekday(short[0].day)} tem ${lengthOf(short[0])} min e o plano, ${total}. Depois de copiar, ajuste os tempos.`
        : `${short.length} destas aulas são mais curtas do que o plano, de ${total} min. Depois de copiar, ajuste os tempos.`;
    send.disabled = busy || !picked.size;
    send.textContent = picked.size ? `Copiar para ${plural(picked.size, "aula", "aulas")}` : "Escolha uma aula";
  }
  async function copy() {
    error.textContent = "";
    update(true);
    try {
      for (const l of [...picked]) {
        const { theme, steps, bring } = c.plan;
        try {
          await api("PUT", `${l.space}/courses/${l.course_id}/plans/${l.day}/${l.starts_at.slice(0, 5)}`, { theme, steps, bring, base: null });
        } catch (e) {
          throw e.status === 412 ? new Error(`${l.class_name}, ${when(l)}, já tem outro plano. Abra-o para ver.`) : e;
        }
        picked.delete(l); // se a seguinte falhar, esta já está
        l.plan = { theme };
        done++;
      }
      el.close();
    } catch (e) {
      error.textContent = e.message;
      update();
    }
  }
  fill(rows, buttons.map(({ button }) => h("li", {}, button)));
  update();
  const el = dialog("Usar em outra aula",
    h("p", { class: "muted" }, lessons.length ? "Cada aula fica com a sua cópia. Mudar uma não muda as outras." : `Não há mais aulas nas próximas ${copyWeeks} semanas.`),
    rows, h("div", { class: "copy-foot" }, warning, error, lessons.length > 0 && send));
  el.addEventListener("close", () => done && onDone(done));
}

let ids = 0;

// step é um passo do roteiro no formulário. No celular só um está aberto de cada vez.
function step(data, { changed, open, move, remove }) {
  const id = `passo-${++ids}`;
  const title = input({ id, maxlength: "100", autocomplete: "off" }, data.title);
  const text = h("textarea", { id: `${id}-texto`, rows: "2", maxlength: "2000" });
  text.value = data.text;
  const s = { data, title, text };
  const time = h("span", { class: "time" });
  const name = h("strong");
  const length = h("span", { class: "muted" });
  const amount = h("strong", { class: "minutes", "aria-live": "polite" });
  const button = (props, ...children) => h("button", { type: "button", ...props }, ...children);
  const change = (minutesNow) => () => {
    data.minutes = Math.min(600, Math.max(5, minutesNow(data.minutes)));
    changed();
  };
  const less = button({ class: "square", onclick: change((m) => Math.ceil(m / 5) * 5 - 5) }, "−");
  const more = button({ class: "square", onclick: change((m) => Math.floor(m / 5) * 5 + 5) }, "+");
  const up = button({ class: "square", onclick: () => move(s, -1) }, icon("up"));
  const down = button({ class: "square", onclick: () => move(s, 1) }, icon("down"));
  const gone = button({ class: "link remove", onclick: () => remove(s) }, "Tirar");
  const line = button({ class: "step-line", "aria-expanded": "false", onclick: () => {
    open(s);
    title.focus();
  } }, h("span", { class: "time" }), name, length);
  title.addEventListener("input", () => { data.title = title.value; changed(); });
  text.addEventListener("input", () => { data.text = text.value; changed(); });
  s.row = h("li", {}, line, h("div", { class: "step-fields" }, time,
    h("div", { class: "stepper" }, less, amount, more),
    h("div", { class: "step-title" }, h("label", { class: "phone-only", for: id }, "Passo"), title),
    h("div", { class: "step-text" }, h("label", { class: "phone-only", for: `${id}-texto` }, "O que fazer"), text),
    h("div", { class: "step-moves" }, up, down, gone)));
  s.update = (from, n, last) => {
    const called = data.title.trim() || `passo ${n}`;
    time.textContent = clock(from);
    line.firstChild.textContent = clock(from);
    name.textContent = data.title.trim() || "Novo passo";
    length.textContent = `${data.minutes} min`;
    amount.textContent = `${data.minutes} min`;
    less.disabled = data.minutes <= 5;
    more.disabled = data.minutes >= 600;
    up.disabled = n === 1;
    down.disabled = last;
    title.setAttribute("aria-label", `Passo ${n}`);
    text.setAttribute("aria-label", `O que fazer no passo ${n}`);
    for (const [el, label] of [[less, "Menos tempo"], [more, "Mais tempo"], [up, "Subir"], [down, "Descer"], [gone, "Tirar"]]) {
      el.setAttribute("aria-label", `${label}: ${called}`);
    }
  };
  s.focusMove = (by) => (by < 0 && !up.disabled ? up : by > 0 && !down.disabled ? down : up.disabled ? down : up).focus();
  return s;
}

function edit(c) {
  const { plan, lesson } = c;
  const length = lesson ? lengthOf(lesson) : 0;
  const theme = input({ maxlength: "100", autocomplete: "off", required: true }, plan?.theme ?? lesson?.topic);
  const bring = h("textarea", { rows: "3", maxlength: "2000" });
  bring.value = plan?.bring ?? "";
  let base = plan?.rev ?? null;
  let steps = [];
  let busy = false;

  const rows = h("ol", { class: "edit-steps" });
  const line = h("div");
  const sum = h("p", { class: "sum", role: "status" });
  const error = h("p", { class: "alert", role: "alert" });
  const save = h("button", { class: "button primary", form: "plan-form" }, "Salvar o plano");

  // Um passo que se abriu e ficou vazio não conta.
  const content = () => ({
    theme: theme.value.trim(), bring: bring.value.trim(),
    steps: steps.map(({ data }) => ({ title: data.title.trim(), minutes: data.minutes, text: data.text.trim() })).filter((s) => s.title || s.text),
  });
  let opened; // o passo aberto no celular

  function update() {
    let end = minutes(c.time);
    steps.forEach((s, i) => {
      s.update(end, i + 1, i === steps.length - 1);
      s.row.classList.toggle("open", s === opened);
      end += s.data.minutes;
    });
    const total = totalOf(steps.map((s) => s.data));
    const left = length - total;
    fill(line, ruler(length ? `${total} de ${length} minutos planejados` : `${total} minutos planejados`,
      [...steps.map((s) => ({ minutes: s.data.minutes, kind: s === opened ? "past open" : "past" })), left > 0 && { minutes: left, kind: "free" }].filter(Boolean)));
    const text = !length ? `${total} min` : steps.length ? `${total} de ${length} min` : `Aula de ${length} min`;
    fill(sum, text, length > 0 && steps.length > 0 && left !== 0 && [" ", h("strong", { class: left < 0 && "over" }, left > 0 ? `Sobram ${left} min` : `Passa ${-left} min da aula`)]);
  }
  const actions = {
    changed: update,
    open: (s) => { opened = s; update(); },
    move: (s, by) => {
      const i = steps.indexOf(s);
      [steps[i], steps[i + by]] = [steps[i + by], steps[i]];
      rows.append(...steps.map((x) => x.row));
      update();
      s.focusMove(by);
    },
    remove: (s) => {
      steps = steps.filter((x) => x !== s);
      s.row.remove();
      update();
      add.focus();
    },
  };
  const addStep = (data) => {
    const s = step({ ...data }, actions);
    steps.push(s);
    rows.append(s.row);
    return s;
  };
  const add = h("button", { class: "button add-step", type: "button", onclick: () => {
    const left = length - totalOf(steps.map((s) => s.data));
    opened = addStep({ title: "", text: "", minutes: left > 0 ? Math.min(left, 20) : 10 });
    update();
    opened.title.focus();
  } }, "Adicionar passo");
  plan?.steps.forEach(addStep);
  update();
  let saved = JSON.stringify(content());

  // run faz um pedido e sai da tela; se falhar, fica tudo como estava.
  async function run(work, next) {
    if (busy) return;
    busy = true;
    save.disabled = true;
    error.textContent = "";
    try {
      await work();
      saved = undefined; // nada por gravar: não pergunta ao sair
      place.replace(next);
    } catch (e) {
      error.textContent = e.message;
      busy = false;
      save.disabled = false;
    }
  }
  const submit = (event) => {
    event.preventDefault();
    const data = content();
    if (!data.theme) {
      error.textContent = "Escreva o tema da aula.";
      theme.focus();
      return;
    }
    const nameless = steps.find((s) => s.data.text.trim() && !s.data.title.trim());
    if (nameless) {
      actions.open(nameless);
      error.textContent = "Dê um nome a este passo.";
      nameless.title.focus();
      return;
    }
    run(async () => {
      try {
        await api("PUT", c.api, { ...data, base });
      } catch (e) {
        if (e.status !== 412) throw e;
        // Salvar outra vez, já avisado, fica com este.
        base = (await api("GET", `${c.space}/courses/${c.course.id}/plans`)).find((p) => p.day === c.day && p.starts_at.startsWith(c.time))?.rev ?? null;
        throw new Error("Este plano mudou em outro aparelho. Salve de novo para ficar com o que está aqui, ou volte sem salvar para ver o outro.");
      }
    }, c.here);
  };

  let sure = false;
  const erase = plan && h("button", { class: "button danger", type: "button", onclick: () => {
    if (!sure) {
      sure = true;
      erase.textContent = "Apagar mesmo este plano";
      return;
    }
    run(() => api("DELETE", c.api), `${c.base}/aulas`);
  } }, "Apagar o plano");

  const back = plan ? { href: c.here, label: "Voltar sem salvar" } : c.back;
  fill(c.main, h("div", { class: "plan editing" },
    head(c, "Planejar", back),
    bar(c, back, length ? `Aula de ${length} min` : c.course.subject),
    h("form", { class: "plan-body", id: "plan-form", novalidate: true, onsubmit: submit, onkeydown: (event) => {
      if (event.key === "Enter" && event.target.tagName === "INPUT") event.preventDefault(); // só o botão salva
    } },
    h("section", { class: "card" }, field("Tema", theme),
      h("div", { class: "script-head" }, h("h2", {}, "Roteiro"), sum), line, rows, add),
    h("section", { class: "card bring" }, field("Levar", bring), erase)),
    h("footer", { class: "plan-actions" }, error, h("a", { class: "button pc-only", href: back.href }, "Cancelar"), save)));
  if (isOffline()) error.textContent = "Sem internet. Só dá para salvar o plano quando ela voltar.";
  if (!plan) theme.focus();

  addEventListener("beforeunload", (event) => {
    if (saved !== undefined && JSON.stringify(content()) !== saved) event.preventDefault();
  });
}
