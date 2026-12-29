import { api } from "./api.js";
import { addDays, endMinutes, hour, isoDate, noClass, nowMinutes, shortDay, weekday } from "./dates.js";
import { editDaysOff, span } from "./diassemaula.js";
import { classColors, fill, h, tile } from "./dom.js";
import { spaceName } from "./escolas.js";
import { schoolName } from "./materia.js";
import { editTerms, manages, termWord } from "./periodos.js";
import { createCourse } from "./turma.js";
import { place } from "./lugar.js";

const plural = (n, one, many) => `${n} ${n === 1 ? one : many}`;
const capital = (s) => s[0].toUpperCase() + s.slice(1);
const show = (value) => (value / 100).toFixed(1).replace(".", ",");

function dayText(day, now) {
  if (day === isoDate(now)) return "Hoje";
  if (day === isoDate(addDays(now, 1))) return "Amanhã";
  return `${capital(weekday(day))}${day > isoDate(addDays(now, 6)) ? ` ${shortDay(day)}` : ""}`;
}

async function load(me, ws, now) {
  const path = `/workspaces/${ws.id}`;
  const today = isoDate(now);
  const [settings, courses, classes, terms, slots, pending, members, daysOff, ...weeks] = await Promise.all([
    api("GET", path), api("GET", `${path}/courses`), api("GET", `${path}/classes`), api("GET", `${path}/terms`),
    api("GET", `${path}/timetable`), api("GET", `${path}/pending?date=${today}`), manages(ws) ? api("GET", `${path}/members`) : [], manages(ws) ? api("GET", `${path}/days-off`) : [],
    ...[-7, 0, 7].map((d) => api("GET", `${path}/week?date=${isoDate(addDays(now, d))}`)),
  ]);
  const lessons = weeks.flatMap((w) => w.items);

  const describe = async (course) => {
    const group = classes.find((k) => k.id === course.class_id);
    const base = { ...course, group, ws, link: `/espacos/${ws.id}/materias/${course.id}`, school: schoolName(group.school_name, ws) };
    if (course.teacher_id !== me.id) return { ...base, teacher: members.find((m) => m.id === course.teacher_id)?.name };
    const own = lessons.filter((l) => l.course_id === course.id && !noClass(l));
    const next = own.find((l) => l.day > today || (l.day === today && endMinutes(l) > nowMinutes(now)));
    const yearTerms = terms.filter((t) => t.school_year === group.school_year);
    const term = yearTerms.findLast((t) => t.starts_on <= today);
    let below;
    if (term) {
      const summary = await api("GET", `${path}/courses/${course.id}/summary`);
      const averages = summary.filter((s) => !s.left_on).map((s) => s.terms.find((t) => t.number === term.number).average).filter((a) => a !== null);
      const n = averages.filter((a) => a < settings.pass_mark).length;
      if (averages.length) {
        below = `${n || "Ninguém"} abaixo de ${show(settings.pass_mark)} no ${term.number}º ${termWord(yearTerms)}`;
      }
    }

    const missed = own.filter((l) => l.day < today && !l.attendance_taken_at);
    const grades = pending.assessments.filter((a) => a.course_id === course.id);
    const missing = grades.reduce((n, a) => n + a.missing, 0);
    const notices = [];
    if (!course.students) notices.push("Ainda sem alunos");
    if (!slots.some((s) => s.course_id === course.id && (!s.valid_until || s.valid_until >= today))) notices.push("Falta o horário");
    if (missed.length === 1) {
      const day = missed[0].day === isoDate(addDays(now, -1)) ? "ontem" : `${weekday(missed[0].day)}, ${shortDay(missed[0].day)}`;
      notices.push(`Chamada de ${day} por fazer`);
    } else if (missed.length) notices.push(`${missed.length} chamadas por fazer`);
    if (missing) {
      notices.push(`${missing === 1 ? "Falta 1 nota" : `Faltam ${missing} notas`}${grades.length === 1 ? `: ${grades[0].title}` : ` em ${grades.length} avaliações`}`);
    }
    return { ...base, mine: true, next, below, notices };
  };
  return { ws, classes, terms, daysOff, courses: await Promise.all(courses.map(describe)) };
}

const isPrivate = (c) => c.ws.kind === "personal" && !c.group.school_name;

function card(c, color, now) {
  const count = isPrivate(c) && c.students === 1 ? "" : `, ${plural(c.students, "aluno", "alunos")}`;
  return h("article", { class: isPrivate(c) ? "class-card private" : "class-card", tint: color, "aria-label": `${c.group.name}, ${c.subject}` },
    h("h3", { class: c.group.name.length > 5 && "long" }, c.group.name),
    h("p", { class: "next" }, c.next ? [h("span", { class: "pc-only" }, "Próxima aula"), h("strong", {}, `${dayText(c.next.day, now)}, ${hour(c.next.starts_at)}`)]
      : "Sem próxima aula"),
    h("p", { class: "what" }, h("span", { class: "pc-only" }, c.school), h("strong", {}, `${c.subject}${count}`), c.below && h("span", { class: "pc-only" }, c.below)),
    h("div", { class: "notices" }, c.notices.map((n) => h("span", { class: "tag missing" }, n)),
      !c.notices.length && h("span", { class: "pc-only" }, "Tudo em dia")),
    h("div", { class: "links" }, h("a", { href: `${c.link}/chamada` }, "Chamada"), h("a", { href: `${c.link}/notas` }, "Notas"),
      h("a", { href: `${c.link}/alunos` }, "Alunos"), h("a", { href: `${c.link}/aulas` }, "Aulas"), h("a", { href: `${c.link}/provas` }, "Provas"),
      !isPrivate(c) && h("a", { href: `${c.link}/pareceres` }, "Pareceres")));
}

async function archived(main, me, reload) {
  const spaces = await Promise.all(me.workspaces.map(async (ws) => {
    const path = `/workspaces/${ws.id}`;
    const [classes, courses] = await Promise.all([api("GET", `${path}/classes?archived=true`), api("GET", `${path}/courses?archived=true`)]);
    return classes.map((k) => ({ ...k, ws, courses: courses.filter((c) => c.class_id === k.id) }));
  }));
  const error = h("p", { class: "alert", role: "alert" });
  const reopen = async (k, event) => {
    event.target.disabled = true;
    try {
      await api("PATCH", `/workspaces/${k.ws.id}/classes/${k.id}`, { archived: false });
      await reload();
    } catch (e) {
      error.textContent = e.message;
      event.target.disabled = false;
    }
  };
  const rows = spaces.flat().map((k) => h("li", {}, h("div", {},
    h("span", { class: "what" }, h("strong", {}, `${k.name}, ${k.school_year}`), h("small", {}, schoolName(k.school_name, k.ws)),
      k.courses.map((c) => h("small", {}, h("a", { href: `/espacos/${k.ws.id}/materias/${c.id}/notas` }, `Notas de ${c.subject}`))), k.ws.kind === "personal" && !k.school_name && h("small", {}, h("a", { href: "/cobranca" }, "Cobrança"))),
    manages(k.ws) && h("button", { class: "button", type: "button", "aria-label": `Reabrir ${k.name}`, onclick: (e) => reopen(k, e) }, "Reabrir"))));
  fill(main, h("div", { class: "groups" },
    h("header", { class: "groups-head" }, h("div", {}, h("h1", {}, "Turmas arquivadas")), h("a", { class: "button", href: "/turmas" }, "Ver as atuais")),
    h("section", { class: "card" }, error, rows.length ? h("ul", { class: "people" }, rows) : h("p", { class: "muted" }, "Não há turmas arquivadas."))));
}

export async function open(main, me, _setBadge, reload) {
  if (new URLSearchParams(place.search).has("arquivadas")) {
    await archived(main, me, reload);
    return;
  }
  const now = new Date();
  const spaces = await Promise.all(me.workspaces.map((ws) => load(me, ws, now)));
  const courses = spaces.flatMap((s) => s.courses);
  const colors = classColors(courses.filter((c) => c.mine));
  const mine = courses.filter((c) => c.mine)
    .sort((a, b) => a.group.name.localeCompare(b.group.name, "pt-BR", { numeric: true }) || a.subject.localeCompare(b.subject, "pt-BR"));
  const schools = [...new Set(mine.filter((c) => !isPrivate(c)).map((c) => c.school))].sort((a, b) => a.localeCompare(b, "pt-BR"));
  const lone = mine.filter(isPrivate);
  const cards = (list) => list.map((c) => card(c, colors.get(c.class_id), now));

  // Conta turmas, não matérias: duas matérias na mesma turma são os mesmos alunos.
  const groups = (list) => [...new Map(list.map((c) => [c.class_id, c])).values()];
  const classes = groups(mine.filter((c) => !isPrivate(c)));
  const summary = [
    classes.length && `${plural(classes.length, "turma", "turmas")}, ${plural(classes.reduce((n, c) => n + c.students, 0), "aluno", "alunos")}`,
    lone.length && plural(groups(lone).length, "aula particular", "aulas particulares"),
  ].filter(Boolean).join(" e ") || "Ainda não tem turmas";

  const managed = spaces.filter((s) => manages(s.ws));
  const problem = h("p", { class: "alert", role: "alert" });
  const attempt = (work) => async () => {
    problem.textContent = "";
    try {
      await work();
    } catch (e) {
      problem.textContent = e.message;
    }
  };
  const addButton = (kind, text, options) => h("button", { class: kind, type: "button", onclick: attempt(() => createCourse({ me, ...options })) }, text);

  const others = managed.filter((s) => s.ws.kind === "school").map((s) => {
    const rows = [
      ...s.courses.filter((c) => !c.mine).map((c) => h("li", {}, h("a", { class: "row-link", href: `${c.link}/alunos` },
        tile(c.group.name), h("span", { class: "what" }, h("strong", {}, c.subject), h("br"),
          h("small", {}, [c.teacher ?? "Sem professor ativo", plural(c.students, "aluno", "alunos")].join(", ")))))),
      ...s.classes.filter((k) => !s.courses.some((c) => c.class_id === k.id)).map((k) => h("li", { class: "row-link" },
        tile(k.name), h("span", { class: "what" }, "Sem matéria"), addButton("button", "Adicionar matéria", { workspace: s.ws, classId: k.id }))),
    ];
    return rows.length > 0 && h("section", { class: "card" }, h("header", {}, h("h2", {}, `Outras turmas: ${s.ws.name}`)), h("ul", {}, rows));
  });

  const label = (s, year) => `${spaceName(s.ws)}, ${year}`;
  const eachYear = (row) => managed.flatMap((s) => [...new Set(s.classes.map((k) => k.school_year))].map((year) => row(s, year)));
  const years = eachYear((s, year) => {
    const terms = s.terms.filter((t) => t.school_year === year);
    return h("li", {}, h("div", {},
      h("span", { class: "what" }, h("strong", {}, label(s, year)),
        h("small", {}, terms.length ? `${plural(terms.length, termWord(terms), `${termWord(terms)}s`)}, de ${shortDay(terms[0].starts_on)} a ${shortDay(terms.at(-1).ends_on)}`
          : "Por definir. As notas precisam deles.")),
      h("button", { class: "button", type: "button", "aria-label": `${terms.length ? "Alterar" : "Definir"} bimestres: ${label(s, year)}`,
        onclick: attempt(() => editTerms({ workspace: s.ws, year, onSaved: reload })) }, terms.length ? "Alterar" : "Definir")));
  });
  const off = eachYear((s, year) => {
    const days = s.daysOff.filter((d) => d.starts_on.startsWith(year) || d.ends_on.startsWith(year));
    const next = days.find((d) => d.ends_on >= isoDate(now));
    return h("li", {}, h("div", {},
      h("span", { class: "what" }, h("strong", {}, label(s, year)),
        h("small", {}, next ? `O próximo: ${next.name}, ${span(next)}` : days.length ? "Já passaram todos" : "Nenhum marcado, nem os feriados.")),
      h("button", { class: "button", type: "button", "aria-label": `${days.length ? "Alterar" : "Marcar"} dias sem aula: ${label(s, year)}`,
        onclick: () => editDaysOff({ workspace: s.ws, year, days, onSaved: reload }) }, days.length ? "Alterar" : "Marcar")));
  });

  fill(main, h("div", { class: "groups" },
    h("header", { class: "groups-head" }, h("div", {}, h("h1", {}, "Turmas"), h("p", {}, `${summary}.`)),
      h("a", { class: "button pc-only", href: "/turmas?arquivadas" }, "Ver arquivadas")),
    problem,
    h("div", { class: "class-cards" }, schools.map((school) => h("section", { "aria-label": school },
      h("h2", { class: "phone-only" }, school), cards(mine.filter((c) => !isPrivate(c) && c.school === school))))),
    h("section", { class: "class-cards", "aria-label": "Aulas particulares" },
      lone.length > 0 && h("h2", {}, "Aulas particulares"), cards(lone),
      lone.length > 0 && h("a", { class: "button billing-link", href: "/cobranca" }, "Cobrança das aulas particulares"),
      managed.length > 0 && addButton("add", "Adicionar turma ou aluno particular")),
    others,
    years.length > 0 && h("section", { class: "card" }, h("header", {}, h("h2", {}, "Bimestres")), h("ul", { class: "people" }, years)),
    off.length > 0 && h("section", { class: "card" }, h("header", {}, h("h2", {}, "Dias sem aula")), h("ul", { class: "people" }, off)),
    spaces.some((s) => !manages(s.ws)) && h("p", { class: "foot muted" }, "Nas escolas, quem cadastra turmas e alunos é a coordenação."),
    h("a", { class: "archived-link phone-only", href: "/turmas?arquivadas" }, "Ver turmas arquivadas")));
}
