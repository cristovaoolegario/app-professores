import { api } from "./api.js";
import { addDays, endMinutes, greeting, hour, isoDate, longDay, minutes, monthOf, noClass, nowMinutes, shortDay, weekday, whenText } from "./dates.js";
import { classColors, h, initials, tile } from "./dom.js";
import { inviteNotices } from "./invites.js";
import { schoolName } from "./materia.js";
import { query, script, span, titleOf, unplanned } from "./planos.js";

const plural = (n, one, many) => `${n} ${n === 1 ? one : many}`;
const list = new Intl.ListFormat("pt-BR", { type: "conjunction" });

const start = (l) => minutes(l.starts_at);
const end = endMinutes;

async function load(me, now) {
  const today = isoDate(now);
  const lastWeek = isoDate(addDays(now, -7));
  const spaces = await Promise.all(me.workspaces.map(async (ws) => {
    const path = `/workspaces/${ws.id}`;
    const [week, before, pending, courses] = await Promise.all([
      api("GET", `${path}/week?date=${today}`),
      api("GET", `${path}/week?date=${lastWeek}`),
      api("GET", `${path}/pending?date=${today}`),
      api("GET", `${path}/courses`),
    ]);
    const mine = (x) => x.teacher_id === me.id; // a coordenação também recebe as aulas dos outros
    const screen = (course) => `/espacos/${ws.id}/materias/${course}`;
    return {
      lessons: [...before.items, ...week.items].filter(mine).map((l) => ({
        ...l,
        school: schoolName(l.school_name, ws),
        attendance: `${screen(l.course_id)}/chamada?${query(l)}`,
        planning: `${screen(l.course_id)}/plano?${query(l)}`,
        scores: `${screen(l.course_id)}/notas`,
      })),
      assessments: pending.assessments.map((a) => ({ ...a, scores: `${screen(a.course_id)}/notas?avaliacao=${a.id}` })),
      absences: pending.absences,
      bills: pending.bills ?? [], // as cópias antigas do aparelho não o têm
      makesPlans: week.makes_plans,
      courses: courses.filter(mine),
    };
  }));
  const all = (key) => spaces.flatMap((s) => s[key]);
  const lessons = all("lessons").sort((a, b) => a.day.localeCompare(b.day) || start(a) - start(b));
  return {
    today,
    lessons: lessons.filter((l) => l.day === today),
    coming: lessons.find((l) => l.day > today && !noClass(l)),
    missed: lessons.filter((l) => l.day < today && !l.attendance_taken_at && !noClass(l)),
    assessments: all("assessments").sort((a, b) => a.held_on.localeCompare(b.held_on)),
    absences: all("absences"),
    bills: all("bills"),
    makesPlans: spaces.some((s) => s.makesPlans),
    colors: classColors(all("courses")),
  };
}

const nextLesson = (data, now) => data.lessons.find((l) => !noClass(l) && end(l) > nowMinutes(now));

// As aulas de hoje que há mesmo; as de feriado aparecem na lista, mas não contam.
const real = (data) => data.lessons.filter((l) => !noClass(l)).length;

const key = (l) => l && `${l.day} ${l.course_id} ${l.starts_at}`;

function hero(data, lesson, now) {
  if (!lesson) {
    const next = data.coming;
    return h("section", { class: "hero empty" },
      h("h2", {}, real(data) ? "Acabaram as aulas de hoje" : "Nenhuma aula hoje"),
      h("p", {}, next
        ? `A próxima é ${weekday(next.day)}, às ${hour(next.starts_at)}: ${next.class_name}, ${next.subject}.`
        : "Não há mais aulas no horário desta semana."));
  }
  const taken = lesson.attendance_taken_at;
  const { plan } = lesson;
  const planning = plan ? "Abrir o plano" : data.makesPlans && !taken && "Planejar";
  return h("section", { class: "hero", "aria-label": "Próxima aula" },
    h("p", { class: lesson.class_name.length > 5 ? "class-name long" : "class-name" }, lesson.class_name),
    h("p", { class: "when" }, whenText(lesson.starts_at, now)),
    h("div", { class: "details" },
      h("p", {}, [span(lesson), plan && lesson.subject, lesson.school].filter(Boolean).join(", ")),
      h("p", { class: "title" }, titleOf(lesson)),
      plan ? plan.steps.length > 0 && h("p", {}, script(plan.steps)) : lesson.topic && h("p", {}, lesson.subject)),
    h("div", { class: planning ? "actions both" : "actions" },
      h("a", { class: "button", href: lesson.attendance }, taken ? "Rever a chamada" : "Fazer a chamada"),
      planning ? h("a", { class: "button quiet", href: lesson.planning }, planning)
        : h("a", { class: "button quiet", href: lesson.scores }, "Ver as notas")));
}

function absences(warnings) {
  if (!warnings.length) return null;
  const students = new Set(warnings.map((w) => w.student_id)).size;
  const over = warnings.some((w) => w.level === "over");
  const classes = [...new Set(warnings.map((w) => w.class_name))];
  return h("details", { class: "notice" },
    h("summary", {},
      h("h2", {}, `${plural(students, "aluno", "alunos")} perto ${over ? "ou acima " : ""}do limite de faltas`),
      h("span", { class: "button show" }, students === 1 ? "Ver quem é" : "Ver quem são"),
      h("span", { class: "button hide" }, "Esconder")),
    h("ul", { "aria-label": `Faltas em ${list.format(classes)}` }, warnings.map((w) =>
      h("li", {}, h("strong", {}, w.name), `, ${w.class_name}, ${w.subject}: `,
        h("span", { class: w.level === "over" ? "over" : undefined },
          `${plural(w.counted, "falta", "faltas")}, o limite é ${w.limit}`)))));
}

function day(data, current, now) {
  const status = (l) => {
    if (noClass(l)) return false; // o motivo já está por baixo da matéria
    if (l.waiting) return h("span", { class: "tag missing" }, "Por enviar");
    if (l.attendance_taken_at) return h("span", { class: "tag" }, "Chamada feita");
    return end(l) <= nowMinutes(now) && h("span", { class: "tag missing" }, "Sem chamada");
  };
  // A próxima já tem o botão no cartão de cima.
  const bare = (l) => data.makesPlans && l !== current && unplanned(l, now);
  return h("section", { class: "card", "aria-labelledby": "day-title" },
    h("header", {}, h("h2", { id: "day-title" }, "O seu dia"),
      real(data) > 0 && h("span", {}, plural(real(data), "aula", "aulas"))),
    data.lessons.length ? h("ul", {}, data.lessons.map((l) => h("li", { class: bare(l) && "bare" },
      h("a", { class: l === current ? "row-link now" : noClass(l) ? "row-link off" : "row-link", href: l.attendance },
        h("span", { class: "time" }, h("strong", {}, hour(l.starts_at)),
          l.ends_at && h("br"), l.ends_at && h("small", {}, hour(l.ends_at))),
        tile(l.class_name, data.colors.get(l.class_id)),
        h("span", { class: "what" }, h("strong", {}, titleOf(l)), h("br"), h("small", {}, noClass(l) || l.school)),
        status(l)),
      bare(l) && h("a", { class: "tag bare", href: l.planning, "aria-label": `Sem plano, planejar: ${l.class_name}, ${hour(l.starts_at)}` },
        h("span", { class: "phone-only" }, "Sem plano"), h("span", { class: "pc-only" }, "Planejar")))))
      : h("p", { class: "muted" }, "As aulas aparecem aqui quando estiverem no horário."),
    !data.colors.size && h("p", {}, h("a", { class: "button primary", href: "/turmas" }, "Criar a primeira turma")));
}

function stopped(data) {
  const row = (href, item, title, detail, action) => h("li", {},
    h("a", { class: "row-link", href }, tile(item.class_name, data.colors.get(item.class_id)),
      h("span", { class: "what" }, h("strong", {}, title), h("br"), h("small", {}, detail)),
      h("span", { class: "go" }, action)));
  const yesterday = isoDate(addDays(new Date(), -1));
  const rows = [
    ...data.missed.map((l) => row(l.attendance, l,
      l.day === yesterday ? "Chamada de ontem" : `Chamada de ${weekday(l.day)}, ${shortDay(l.day)}`,
      `${l.subject}, ${hour(l.starts_at)}`, "Fazer")),
    ...data.assessments.map((a) => row(a.scores, a, a.title,
      `${a.missing === 1 ? "Falta 1 nota" : `Faltam ${a.missing} notas`}, ${a.subject}, ${shortDay(a.held_on)}`, "Lançar")),
    ...data.bills.map((b) => row(`/cobranca?cobrar=${b.month.slice(0, 7)}.${b.course_id}`, b,
      `Pagamento de ${monthOf(b.month)} atrasado`, `Venceu em ${shortDay(b.due_on)}`, "Cobrar")),
  ];
  return h("section", { class: "card", "aria-labelledby": "stopped-title" },
    h("header", {}, h("h2", { id: "stopped-title" }, "Está parado"), rows.length > 0 && h("span", {}, String(rows.length))),
    rows.length ? h("ul", {}, rows) : h("p", { class: "muted" }, "Nada pendente."));
}

function head(me, data, next, now) {
  // Quem entrou por e-mail e ainda não disse o nome tem o começo do e-mail.
  const named = me.name !== me.email.split("@")[0];
  const count = real(data) ? `${plural(real(data), "aula", "aulas")} hoje` : "Sem aulas hoje";
  const upcoming = next && start(next) > nowMinutes(now) ? `, a próxima é às ${hour(next.starts_at)}` : "";
  return h("header", { class: "today-head" },
    h("div", {},
      h("h1", {}, greeting(now) + (named ? `, ${me.name.trim().split(/\s+/)[0]}` : "")),
      h("p", {}, `${longDay(data.today)}. ${count}`, h("span", { class: "next" }, upcoming), ".")),
    h("a", { class: "initials", href: "/ajustes", "aria-label": "Conta e ajustes" }, initials(me.name)));
}

// show desenha Hoje e mantém-na em dia enquanto a página estiver aberta.
export async function show(main, me, setBadge) {
  let data = await load(me, new Date());
  let loadedAt = Date.now();
  let shown;
  let stale = false; // há dados novos por desenhar

  const render = () => {
    const now = new Date();
    const next = nextLesson(data, now);
    shown = next;
    stale = false;
    main.replaceChildren(h("div", { class: "today" },
      head(me, data, next, now),
      inviteNotices(me.invites),
      hero(data, next, now),
      absences(data.absences),
      h("div", { class: "columns" }, day(data, next, now), stopped(data))));
    setBadge(data.missed.length + data.assessments.length + data.bills.length + (data.absences.length ? 1 : 0));
  };
  render();

  const refresh = async () => {
    if (document.hidden) return;
    const now = new Date();
    if (isoDate(now) !== data.today || Date.now() - loadedAt > 5 * 60_000) {
      loadedAt = Date.now(); // também quando falha: tenta de novo daqui a 5 minutos
      try {
        data = await load(me, now);
        stale = true;
      } catch {
        return; // fica o que já estava na tela
      }
    }
    const lesson = nextLesson(data, now);
    // Dados novos esperam se a página estiver a ser usada; a aula seguinte, não.
    const busy = main.contains(document.activeElement) || main.querySelector("details[open]");
    if (key(lesson) !== key(shown) || (stale && !busy)) {
      render();
    } else if (shown) {
      main.querySelector(".when").textContent = whenText(shown.starts_at, now);
    }
  };
  addEventListener("enviada", () => {
    loadedAt = 0; // a etiqueta "Por enviar" sai já
    refresh();
  });
  setInterval(refresh, 15_000);
  document.addEventListener("visibilitychange", refresh);
}
