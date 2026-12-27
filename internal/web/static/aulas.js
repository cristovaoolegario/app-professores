import { api } from "./api.js";
import { addDays, hour, isoDate, noClass } from "./dates.js";
import { fill, h } from "./dom.js";
import { place } from "./lugar.js";
import { courseHead, findCourse, message, schoolName } from "./materia.js";
import { dayText, over, query, script, span, titleOf } from "./planos.js";

const step = 4; // semanas de cada vez
const recent = 10; // aulas dadas à vista

export async function show(main, me) {
  const [, , ws, , courseId] = place.path.split("/");
  const space = `/workspaces/${ws}`;
  const workspace = me.workspaces.find((w) => w.id === ws);
  const { course, group } = workspace ? await findCourse(space, courseId) : {};
  if (!group) {
    message(main, "Aulas", "Esta turma não existe, ou não tem acesso a ela.");
    return;
  }
  const mine = course.teacher_id === me.id;
  const now = new Date();
  const base = place.path.replace(/\/[^/]+$/, "");
  const loadWeeks = (from) => Promise.all(Array.from({ length: step }, (_, i) => api("GET", `${space}/week?date=${isoDate(addDays(now, 7 * (from + i)))}`)));
  const [plans, registered, first] = await Promise.all([
    api("GET", `${space}/courses/${courseId}/plans`), api("GET", `${space}/courses/${courseId}/lessons`), loadWeeks(0),
  ]);
  const makesPlans = first[0].makes_plans;
  const key = (l) => `${l.day} ${l.starts_at.slice(0, 5)}`;
  const planOf = new Map(plans.map((p) => [key(p), { ...p, plan: p }]));
  const ownOf = (weeks) => weeks.flatMap((w) => w.items).filter((l) => l.course_id === courseId && !noClass(l))
    .map((l) => ({ ...l, plan: planOf.get(key(l))?.plan }));
  let coming = ownOf(first);
  let weeks = step;
  const soon = new Map(coming.map((l) => [key(l), l]));
  const past = (l) => over(soon.get(key(l)) ?? l, now);

  const link = (l) => `${base}/${l.plan || !past(l) ? "plano" : "chamada"}?${query(l)}`;
  const row = (l, { title, detail, go, time = span(l) }) => h("li", {}, h("a", { class: "row-link lesson-row", href: link(l) },
    h("span", { class: "when" }, h("strong", {}, dayText(l.day)), h("small", {}, time)),
    h("span", { class: "what" }, title, detail && h("small", {}, detail)), h("span", { class: "go" }, go)));
  const planned = (l) => ({ title: h("strong", {}, l.plan.theme), detail: l.plan.steps.length > 0 && script(l.plan.steps) });

  const upcoming = (l) => {
    if (l.plan) return row(l, { ...planned(l), go: "Abrir" });
    const title = makesPlans && !l.attendance_taken_at ? h("span", { class: "tag bare" }, "Sem plano") : h("strong", {}, titleOf(l));
    if (mine) return row(l, { title, go: "Planejar" });
    return h("li", {}, h("div", { class: "row-link lesson-row" },
      h("span", { class: "when" }, h("strong", {}, dayText(l.day)), h("small", {}, span(l))), h("span", { class: "what" }, h("strong", {}, titleOf(l)), h("small", {}, "Sem plano"))));
  };

  // As dadas são as que têm chamada, e as que ficaram com plano e sem chamada.
  const given = [
    ...registered.filter((l) => l.attendance_taken_at).map((l) => ({ ...l, day: l.held_on, subject: course.subject, plan: planOf.get(`${l.held_on} ${l.starts_at.slice(0, 5)}`)?.plan })),
    ...plans.filter((p) => p.has_lesson && !registered.some((l) => l.attendance_taken_at && key({ ...l, day: l.held_on }) === key(p))).map((p) => ({ ...planOf.get(key(p)), missing: true })),
  ].filter(past).sort((a, b) => key(b).localeCompare(key(a)));
  const done = (l) => row(l, {
    title: h("strong", {}, titleOf(l)), time: hour(l.starts_at), go: "Ver",
    detail: l.missing ? "Sem chamada" : l.content_taught || "Não ficou escrito o que foi dado",
  });
  const stray = plans.filter((p) => !p.has_lesson).map((p) => planOf.get(key(p)));

  const card = (id, title, note, list, empty, more) => h("section", { class: "card", "aria-labelledby": id },
    h("header", {}, h("h2", { id }, title), note && h("span", {}, note)),
    list.length ? h("ul", {}, list) : h("p", { class: "muted" }, empty), more);

  const error = h("p", { class: "alert", role: "alert" });
  let all = false;
  const draw = () => {
    const next = coming.filter((l) => !over(l, now));
    const bare = makesPlans && mine ? next.filter((l) => !l.plan && !l.attendance_taken_at).length : 0;
    const more = h("button", { class: "button", type: "button", onclick: async () => {
      more.disabled = true;
      error.textContent = "";
      try {
        coming = [...coming, ...ownOf(await loadWeeks(weeks))];
        weeks += step;
        draw();
      } catch (e) {
        error.textContent = e.message;
        more.disabled = false;
      }
    } }, "Ver mais semanas");
    const rest = h("button", { class: "button", type: "button", onclick: () => { all = true; draw(); } }, `Ver todas, ${given.length}`);
    fill(lists,
      card("next-title", "Próximas aulas", bare > 0 && `${bare} sem plano`, next.map(upcoming), `Nenhuma aula nas próximas ${weeks} semanas.`, [error, more]),
      stray.length > 0 && card("stray-title", "Planos sem aula", "", stray.map((l) => row(l, { ...planned(l), go: "Abrir", time: hour(l.starts_at) })), ""),
      card("done-title", "Já dadas", "", (all ? given : given.slice(0, recent)).map(done), "Ainda nenhuma.", !all && given.length > recent && rest));
  };
  const lists = h("div", { class: "lesson-lists" });
  draw();
  fill(main, h("div", { class: "roster" },
    courseHead({ screen: "Aulas", name: group.name, subject: course.subject, school: schoolName(group.school_name, workspace), students: course.students, tabs: true }),
    lists));
}
