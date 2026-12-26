import { api } from "./api.js";
import { addDays, endMinutes, hour, isoDate, longDay, minutes, noClass, parse, shortDay } from "./dates.js";
import { h } from "./dom.js";
import { schoolName } from "./materia.js";

const overlap = (a, b) => minutes(a.starts_at) < endMinutes(b) && minutes(b.starts_at) < endMinutes(a);
const span = (l) => (l.ends_at ? `${hour(l.starts_at)} às ${hour(l.ends_at)}` : hour(l.starts_at));

// spacesOf diz onde procurar as aulas de teacher. As próprias, em todos os
// espaços; as de outra pessoa, só neste: o resto do dia dela não é da escola.
const spacesOf = (me, teacher, space) => me.workspaces.filter((w) => teacher === me.id || `/workspaces/${w.id}` === space);

// lessonClashes devolve as aulas de teacher que coincidem com lesson, nesse dia.
export async function lessonClashes(me, { teacher, space, lesson, skip }) {
  const found = await Promise.all(spacesOf(me, teacher, space).map(async (ws) => {
    const { items } = await api("GET", `/workspaces/${ws.id}/week?date=${lesson.held_on}`);
    return items.filter((l) => l.teacher_id === teacher && l.day === lesson.held_on && !noClass(l)
      && (!skip || l.lesson_id !== skip) && overlap(l, lesson))
      .map((l) => `${l.class_name}, ${schoolName(l.school_name, ws)}, ${span(l)}`);
  }));
  return found.flat();
}

const later = (...days) => days.filter(Boolean).sort().at(-1);
const sooner = (...days) => days.filter(Boolean).sort()[0]; // sem dia = sem fim

// firstDay é o primeiro dia da semana weekday (1 = segunda) a partir de iso.
const firstDay = (iso, weekday) => isoDate(addDays(parse(iso), (weekday - (parse(iso).getDay() || 7) + 7) % 7));

// slotClashes devolve os horários de teacher que coincidem com slot, de hoje em
// diante. Se a própria matéria já tem aula nessa hora não avisa: o servidor recusa,
// e "mesmo assim" não ia servir. skip é o horário que se está a mudar.
export async function slotClashes(me, { teacher, space, course, slot, skip }) {
  const today = isoDate(new Date());
  let refused = false;
  const own = firstDay(later(slot.valid_from, today), slot.weekday);
  const found = await Promise.all(spacesOf(me, teacher, space).map(async (ws) => {
    const path = `/workspaces/${ws.id}`;
    const [slots, courses, classes] = await Promise.all([api("GET", `${path}/timetable`), api("GET", `${path}/courses`), api("GET", `${path}/classes`)]);
    return slots.flatMap((s) => {
      const c = courses.find((x) => x.id === s.course_id && x.teacher_id === teacher);
      if (!c || s.id === skip || s.weekday !== slot.weekday || !overlap(s, slot)) return [];
      const first = firstDay(later(s.valid_from, own), s.weekday);
      const last = sooner(s.valid_until, slot.valid_until);
      if (last && first > last) return [];
      if (c.id === course.id) refused = true;
      const group = classes.find((k) => k.id === c.class_id);
      return [`${group.name}, ${schoolName(group.school_name, ws)}, ${span(s)}${first > own ? `, a partir de ${shortDay(first)}` : ""}`];
    });
  }));
  return refused ? [] : found.flat();
}

// clashGuard avisa uma vez e deixa seguir ao segundo toque. Mudar o formulário
// volta a pedir o aviso. find devolve os choques, já em texto.
export function clashGuard() {
  let warned = false;
  return async (el, find) => {
    if (warned) return;
    const clashes = await find();
    if (!clashes.length) return;
    const button = el.querySelector(".button.primary");
    const label = button.textContent;
    warned = true;
    button.textContent = `${label} mesmo assim`;
    el.addEventListener("input", () => {
      warned = false;
      button.textContent = label;
    }, { once: true });
    throw new Error(`Choque de horário com ${clashes.join("; ")}.`);
  };
}

// weekClashes junta os pares de aulas que coincidem, de today em diante.
export function weekClashes(lessons, today) {
  const real = lessons.filter((l) => l.day >= today && !noClass(l));
  return real.flatMap((a, i) => real.slice(i + 1).filter((b) => a.day === b.day && overlap(a, b)).map((b) => [a, b]));
}

export function clashNotice(pairs) {
  if (!pairs.length) return false;
  const text = (l) => `${l.class_name} (${l.school}, ${span(l)})`;
  return h("section", { class: "clashes", "aria-label": "Choque de horário" },
    h("h2", {}, "Choque de horário"),
    h("ul", {}, pairs.map(([a, b]) => h("li", {}, h("strong", {}, longDay(a.day)), `: ${text(a)} e ${text(b)}`))));
}
