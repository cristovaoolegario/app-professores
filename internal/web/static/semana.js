import { api } from "./api.js";
import { addDays, endMinutes, hour, isoDate, longDay, minutes, noClass, nowMinutes, parse, shortWeekday, weekRange, whenText } from "./dates.js";
import { editLesson } from "./aula.js";
import { clashNotice, weekClashes } from "./choque.js";
import { dialog } from "./dialog.js";
import { classColors, fill, h, icon } from "./dom.js";
import { schoolName } from "./materia.js";
import { query, titleOf, unplanned } from "./planos.js";
import { dayName, editSlot } from "./turma.js";
import { place } from "./lugar.js";

const hourHeight = 66; // pixels de uma hora na grelha
const shortest = 45; // minutos: menos do que isto não dá para ler nem tocar

const plural = (n, one, many) => `${n} ${n === 1 ? one : many}`;
const start = (l) => minutes(l.starts_at);
const end = endMinutes;
const px = (mins) => `${Math.round((mins * hourHeight) / 60)}px`;

// O dia pedido no endereço, ou hoje.
function askedDay() {
  const asked = new URLSearchParams(place.search).get("data") ?? "";
  const day = /^\d{4}-\d{2}-\d{2}$/.test(asked) ? isoDate(parse(asked)) : "";
  return /^\d{4}-\d{2}-\d{2}$/.test(day) ? day : isoDate(new Date());
}

async function load(me, day) {
  const spaces = await Promise.all(me.workspaces.map(async (ws) => {
    const space = `/workspaces/${ws.id}`;
    const [week, courses] = await Promise.all([api("GET", `${space}/week?date=${day}`), api("GET", `${space}/courses`)]);
    const mine = (x) => x.teacher_id === me.id; // a coordenação também recebe as aulas dos outros
    return {
      monday: week.monday,
      makesPlans: week.makes_plans,
      courses: courses.filter(mine),
      lessons: week.items.filter(mine).map((l) => ({
        ...l,
        school: schoolName(l.school_name, ws),
        base: `/espacos/${ws.id}/materias/${l.course_id}`,
      })),
    };
  }));
  return {
    monday: spaces[0].monday,
    makesPlans: spaces.some((s) => s.makesPlans),
    lessons: spaces.flatMap((s) => s.lessons).sort((a, b) => a.day.localeCompare(b.day) || start(a) - start(b)),
    colors: classColors(spaces.flatMap((s) => s.courses)),
  };
}

// states diz o que mostrar em cada aula, e o que ela abre. A próxima só se destaca no próprio dia.
function states({ lessons, makesPlans }, now) {
  const today = isoDate(now);
  const next = lessons.find((l) => l.day === today && !noClass(l) && end(l) > nowMinutes(now));
  const state = (l) => {
    const over = l.day < today || (l.day === today && end(l) <= nowMinutes(now));
    if (noClass(l)) return { kind: "off", note: noClass(l) };
    if (l.attendance_taken_at) return { kind: "taken", note: l.waiting ? "Por enviar" : "Chamada feita" };
    if (over) return { kind: "todo", note: "Sem chamada" };
    const bare = makesPlans && unplanned(l, now);
    if (l === next) return { kind: "next", bare, note: `${whenText(l.starts_at, now)}${bare ? ", sem plano" : ""}` };
    return bare ? { kind: "bare", bare, note: "Sem plano" } : { kind: "" };
  };
  // Quem faz planos quer ver o de uma aula futura; as outras abrem a chamada.
  const link = (l) => `${l.base}/${makesPlans && l.day > today && !noClass(l) ? "plano" : "chamada"}?${query(l)}`;
  return new Map(lessons.map((l) => [l, { ...state(l), link: link(l) }]));
}

// lanes põe lado a lado as aulas de um dia que se sobrepõem.
function lanes(lessons) {
  const bottom = (l) => Math.max(end(l), start(l) + shortest);
  const placed = new Map();
  let group = [];
  let limit = 0;
  const close = () => {
    const width = Math.max(0, ...group.map((l) => placed.get(l).lane + 1));
    group.forEach((l) => { placed.get(l).width = width; });
    group = [];
  };
  for (const l of lessons) {
    if (start(l) >= limit) close();
    const busy = group.filter((g) => bottom(g) > start(l)).map((g) => placed.get(g).lane);
    let lane = 0;
    while (busy.includes(lane)) lane++;
    placed.set(l, { lane, height: bottom(l) - start(l) });
    limit = group.length ? Math.max(limit, bottom(l)) : bottom(l);
    group.push(l);
  }
  close();
  return placed;
}

function grid({ days, lessons, colors }, state, today, clashing) {
  const first = Math.floor(Math.min(7 * 60, ...lessons.map(start)) / 60);
  const last = Math.min(24, Math.ceil(Math.max(12 * 60, ...lessons.map((l) => Math.max(end(l), start(l) + shortest))) / 60));
  const hours = Array.from({ length: last - first }, (_, i) => first + i);
  const card = (l, { lane, width, height }) => {
    const { kind, note, bare, link } = state.get(l);
    const title = titleOf(l);
    const clash = clashing.has(l) && "Choque de horário";
    const label = [l.class_name, l.ends_at ? `${hour(l.starts_at)} às ${hour(l.ends_at)}` : hour(l.starts_at), title, l.school, note, clash]
      .filter(Boolean).join(", ");
    return h("li", { css: { top: px(start(l) - first * 60), height: px(height), left: `${(100 * lane) / width}%`, width: `${100 / width}%` } },
      h("a", { class: `slot ${kind}`, tint: colors.get(l.class_id), href: link, "aria-label": label, title: label },
        h("span", { class: "top" }, h("strong", {}, l.class_name), h("span", {}, hour(l.starts_at)), kind === "taken" && icon("check")),
        height >= 80 && h("span", {}, l.school),
        h("span", { class: height >= 80 && "topic" }, ["todo", "off"].includes(kind) ? note : clash ? "Choque" : bare ? "Sem plano" : title)));
  };
  return h("section", { class: "week-grid pc-only", "aria-label": "Horário da semana" },
    h("div", { css: { "--days": String(days.length), "--hour": `${hourHeight}px`, "min-width": `${52 + days.length * 134}px` } },
      h("div", { class: "hours", "aria-hidden": "true", css: { height: px(hours.length * 60) } },
        hours.map((n) => h("span", { css: { top: px((n - first) * 60) } }, `${n}h`))),
      days.map((day) => {
        const own = lessons.filter((l) => l.day === day);
        const places = lanes(own);
        return h("section", { class: day === today ? "day today-column" : "day", "aria-label": longDay(day) },
          h("p", { "aria-hidden": "true" }, shortWeekday(day), h("strong", {}, String(Number(day.slice(8))))),
          h("ul", { css: { height: px(hours.length * 60) } }, own.map((l) => card(l, places.get(l)))));
      })));
}

function dayList({ lessons, colors }, state, day, today, clashing) {
  const own = lessons.filter((l) => l.day === day);
  const real = own.filter((l) => !noClass(l)).length;
  const row = (l) => {
    const { kind, note, link } = state.get(l);
    return h("li", {}, h("a", { class: `lesson-card ${kind}`, tint: colors.get(l.class_id), href: link },
      h("span", { class: "time" }, h("strong", {}, hour(l.starts_at)), l.ends_at && h("span", {}, hour(l.ends_at))),
      h("span", { class: "what" },
        h("span", { class: "top" }, h("strong", {}, l.class_name), note && h("span", { class: "note" }, note)),
        h("span", { class: "topic" }, titleOf(l)), h("small", {}, l.school), clashing.has(l) && h("strong", { class: "clash" }, "Choque de horário"))));
  };
  const title = day === today ? longDay(day).replace(/^[^,]+/, "Hoje") : longDay(day);
  return h("section", { class: "day-list phone-only", "aria-labelledby": "day-title" },
    h("header", {}, h("h2", { id: "day-title" }, title), h("span", {}, real ? plural(real, "aula", "aulas") : "Sem aulas")),
    h("ul", {}, own.map(row)));
}

// loadCourses traz as matérias de quem pergunta, com os horários ainda em uso.
async function loadCourses(me) {
  const today = isoDate(new Date());
  const spaces = await Promise.all(me.workspaces.map(async (ws) => {
    const space = `/workspaces/${ws.id}`;
    const [courses, classes, slots] = await Promise.all([
      api("GET", `${space}/courses`), api("GET", `${space}/classes`), api("GET", `${space}/timetable`),
    ]);
    const mine = courses.filter((c) => c.teacher_id === me.id).map((course) => {
      const group = classes.find((k) => k.id === course.class_id);
      return { space, course, label: `${group.name}, ${course.subject}, ${schoolName(group.school_name, ws)}` };
    });
    return {
      choices: mine,
      slots: slots.filter((s) => !s.valid_until || s.valid_until >= today)
        .map((slot) => ({ slot, choice: mine.find((c) => c.course.id === slot.course_id) })).filter((s) => s.choice),
    };
  }));
  const choices = spaces.flatMap((s) => s.choices);
  const slots = spaces.flatMap((s) => s.slots)
    .sort((a, b) => a.slot.weekday - b.slot.weekday || start(a.slot) - start(b.slot));
  return { choices, slots };
}

const noCourses = () => dialog("Ainda sem turmas",
  h("p", {}, "Primeiro crie uma turma."), h("a", { class: "button primary", href: "/turmas" }, "Ir para Turmas"));

// changeTimetable lista os horários, de todos os espaços, para os mudar.
async function changeTimetable(me, onSaved) {
  const { choices, slots } = await loadCourses(me);
  if (!choices.length) {
    noCourses();
    return;
  }
  const go = (options) => () => {
    el.close();
    editSlot({ me, ...options, onSaved });
  };
  const el = dialog("Mudar o horário",
    slots.length > 0 && h("ul", { class: "people" }, slots.map(({ slot, choice }) => {
      const when = `${dayName(slot.weekday)}, ${hour(slot.starts_at)} às ${hour(slot.ends_at)}`;
      return h("li", {}, h("button", { type: "button", "aria-label": `Editar ${when}: ${choice.label}`, onclick: go({ ...choice, slot }) },
        h("span", { class: "what" }, h("strong", {}, when), h("small", {}, choice.label)), h("span", { class: "go" }, "Editar")));
    })),
    h("button", { class: "button primary", type: "button", onclick: go({ choices }) }, "Adicionar horário"),
  );
}

// addLesson marca uma aula que não está no horário; onSaved recebe o dia dela.
async function addLesson(me, day, onSaved) {
  const { choices } = await loadCourses(me);
  if (choices.length) editLesson({ me, choices, day, onSaved });
  else noCourses();
}

export async function show(main, me) {
  let day = askedDay();
  let data = await load(me, day);
  const problem = h("p", { class: "alert", role: "alert" });

  const draw = () => {
    const now = new Date();
    const today = isoDate(now);
    const monday = parse(data.monday);
    const at = (n) => isoDate(addDays(monday, n));
    // O fim de semana só aparece se tiver aulas, ou se for o dia escolhido ou hoje.
    const used = [...data.lessons.map((l) => l.day), day, today].filter((d) => d <= at(6)).sort().at(-1);
    const days = Array.from({ length: 7 }, (_, i) => at(i)).filter((d, i) => i < 5 || d <= used);
    const state = states(data, now);
    const pairs = weekClashes(data.lessons, today);
    const clashing = new Set(pairs.flat());
    const missing = (list) => list.filter((l) => state.get(l).kind === "todo").length;
    const total = missing(data.lessons);
    const bare = data.lessons.filter((l) => state.get(l).bare).length;
    const real = data.lessons.filter((l) => !noClass(l)).length;
    const range = weekRange(days[0], days.at(-1));
    // A semana atual abre em hoje; as outras, na segunda.
    const target = (n) => (today >= at(n) && today <= at(n + 6) ? today : at(n));
    const move = (label, n, sign) => h("a", { class: "arrow", href: `/semana?data=${target(n)}`, "aria-label": label }, sign);

    const pick = (d) => {
      day = d;
      place.rename(`/semana?data=${d}`); // voltar da chamada traz ao mesmo dia
      draw();
      main.querySelector('.days [aria-pressed="true"]').focus();
    };
    const dayButton = (d) => {
      const left = missing(data.lessons.filter((l) => l.day === d));
      const label = `${longDay(d)}${d === today ? ", hoje" : ""}${left ? `, ${plural(left, "aula", "aulas")} sem chamada` : ""}`;
      return h("button", { type: "button", "aria-pressed": String(d === day), "aria-label": label, onclick: () => pick(d) },
        h("span", {}, shortWeekday(d)), h("strong", {}, String(Number(d.slice(8)))), h("span", { class: left ? "dot missing" : "dot" }));
    };
    const action = (label, work) => h("button", { class: "button", type: "button", onclick: async () => {
      problem.textContent = "";
      try {
        await work();
      } catch (e) {
        problem.textContent = e.message;
      }
    } }, label);

    fill(main, h("div", { class: "week" },
      h("header", { class: "week-head" },
        h("div", { class: "title" }, h("h1", {}, "Semana"),
          h("p", {}, h("span", { class: "phone-only" }, `${range}, `), h("span", { class: bare > 0 && "pc-only" }, real ? plural(real, "aula", "aulas") : "sem aulas"),
            total > 0 && h("span", { class: "pc-only" }, ", ", h("strong", {}, `${total} sem chamada`)),
            bare > 0 && [h("span", { class: "pc-only" }, ", "), `${bare} sem plano`])),
        h("div", { class: "arrows" }, move("Semana anterior", -7, icon("previous")), h("strong", { class: "pc-only" }, range), move("Próxima semana", 7, icon("next"))),
        h("div", { class: "days phone-only", css: { "--days": String(days.length) } }, days.map(dayButton))),
      clashNotice(pairs),
      dayList(data, state, day, today, clashing),
      grid({ ...data, days }, state, today, clashing),
      h("div", { class: "week-actions" }, problem, (today < at(0) || today > at(6)) && h("a", { class: "button", href: "/semana" }, "Voltar a esta semana"),
        action("Marcar aula extra", () => addLesson(me, day, goTo)), action("Mudar o horário", () => changeTimetable(me, refresh)))));
  };

  async function refresh() {
    data = await load(me, day);
    draw();
  }
  async function goTo(d) {
    day = d;
    place.rename(`/semana?data=${d}`);
    await refresh();
  }
  draw();

  // A página aberta acompanha a hora; ao voltar a ela, traz também o que mudou.
  setInterval(() => {
    if (!document.hidden && !main.contains(document.activeElement)) draw();
  }, 30_000);
  document.addEventListener("visibilitychange", () => {
    if (!document.hidden && !main.contains(document.activeElement)) refresh().catch(() => {}); // sem rede fica o que estava
  });
}
