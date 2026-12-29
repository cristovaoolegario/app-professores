// Faz de conta que é o servidor: responde às telas como internal/api, com os
// dados inventados de exemplo.js. O que a pessoa muda fica no separador do
// navegador até ela o fechar. Troca o módulo com o mesmo nome do app.
import { picture } from "./comeco.js";
import { addDays, isoDate, parse } from "./dates.js";
import { newYear } from "./exemplo.js";
import { countAbsences, project, termAverage, yearAverage } from "./regras.js";

export class ApiError extends Error {
  constructor(message, status = 0) {
    super(message);
    this.status = status;
  }
}
export const isOffline = () => false;
export const signOut = async () => {};

const key = "demo-dados";

function load() {
  try {
    const saved = !picture && JSON.parse(sessionStorage.getItem(key));
    if (saved?.reports) return saved;
  } catch { /* começa de novo */ }
  return newYear();
}
const db = load();

function save() {
  if (picture) return;
  try {
    sessionStorage.setItem(key, JSON.stringify(db));
  } catch { /* sem espaço ou sem permissão: vale só nesta tela */ }
}
export const restart = () => sessionStorage.removeItem(key);

const today = () => isoDate(new Date());
const nowText = () => new Date().toISOString();
const by = (...keys) => (a, b) => {
  for (const k of keys) {
    const [x, y] = [a[k] ?? "~", b[k] ?? "~"];
    if (x !== y) return x < y ? -1 : 1;
  }
  return 0;
};
const fail = (status) => { throw new ApiError("Não deu certo. Tente de novo.", status); };
const off = () => { throw new ApiError("Isto está desligado na demonstração.", 403); };
const need = (x) => x ?? fail(404);
const own = (list, ws) => list.filter((x) => x.ws === ws);
const find = (list, ws, id) => need(list.find((x) => x.ws === ws && x.id === id));
const pick = (from, ...keys) => Object.fromEntries(keys.filter((k) => from[k] !== undefined).map((k) => [k, from[k]]));
const clock = (t) => (t.length === 5 ? `${t}:00` : t);
const add = (list, item) => {
  list.push(item);
  return item;
};
const newId = () => crypto.randomUUID();
const removeWhere = (list, test) => {
  for (let i = list.length - 1; i >= 0; i--) if (test(list[i])) list.splice(i, 1);
};

const planAt = (course_id, day, starts_at) => db.plans.find((p) => p.course_id === course_id && p.day === day && p.starts_at === starts_at);
const planOf = (...at) => {
  const plan = planAt(...at);
  return plan ? pick(plan, "theme", "steps", "bring", "rev") : null;
};
// movePlans leva os planos atrás da aula ou do horário que mudou, como os gatilhos do banco.
function movePlans(plans, day, starts_at) {
  for (const p of plans) if (!planAt(p.course_id, day(p), starts_at)) Object.assign(p, { day: day(p), starts_at });
}

const archivedIs = (query) => (k) => Boolean(k.archived_at) === (query.get("archived") === "true");
const active = (classId) => db.students.filter((s) => s.class_id === classId && !s.left_on);
const classOf = (course) => db.classes.find((k) => k.id === course.class_id);

function week(ws, date) {
  const day = parse(date);
  const monday = addDays(day, -((day.getDay() + 6) % 7));
  const info = (course_id) => {
    const course = db.courses.find((c) => c.id === course_id);
    const group = classOf(course);
    return { course_id, subject: course.subject, color: course.color, teacher_id: course.teacher_id, class_id: group.id, class_name: group.name, school_name: group.school_name };
  };
  const state = (l) => ({ lesson_id: l?.id ?? null, topic: l?.topic ?? null, attendance_taken_at: l?.attendance_taken_at ?? null, cancelled_at: l?.cancelled_at ?? null, cancel_reason: l?.cancel_reason ?? null });
  const items = [];
  const used = new Set();
  for (let i = 0; i < 7; i++) {
    const d = isoDate(addDays(monday, i));
    for (const s of own(db.slots, ws)) {
      if (s.weekday !== i + 1 || d < s.valid_from || (s.valid_until && d > s.valid_until) || classOf(db.courses.find((c) => c.id === s.course_id)).archived_at) continue;
      const lesson = db.lessons.find((l) => l.course_id === s.course_id && l.held_on === d && l.starts_at === s.starts_at);
      if (lesson) used.add(lesson.id);
      const holiday = !lesson && own(db.daysOff, ws).find((o) => d >= o.starts_on && d <= o.ends_on);
      items.push({ day: d, starts_at: s.starts_at, ends_at: s.ends_at, periods: null, slot_id: s.id, ...info(s.course_id), ...state(lesson), day_off: holiday ? holiday.name : null, plan: planOf(s.course_id, d, s.starts_at) });
    }
  }
  const [from, to] = [isoDate(monday), isoDate(addDays(monday, 6))];
  for (const l of own(db.lessons, ws)) {
    if (l.held_on < from || l.held_on > to || used.has(l.id)) continue;
    items.push({ day: l.held_on, starts_at: l.starts_at, ends_at: null, periods: l.periods, slot_id: null, ...info(l.course_id), ...state(l), day_off: null, plan: planOf(l.course_id, l.held_on, l.starts_at) });
  }
  return { monday: from, items: items.sort(by("day", "starts_at", "class_name", "subject")), makes_plans: db.plans.length > 0 };
}

function absencesOf(ws, course, student) {
  const sums = { absent: 0, justified: 0 };
  for (const l of db.lessons) if (l.course_id === course.id && db.marks[l.id]?.[student]) sums[db.marks[l.id][student]] += l.periods;
  return countAbsences(sums.absent, sums.justified, course.planned_periods, need(db.workspaces.find((w) => w.id === ws)));
}

function summary(ws, course) {
  const settings = db.workspaces.find((w) => w.id === ws);
  const terms = own(db.terms, ws).filter((t) => t.school_year === classOf(course).school_year).sort(by("number"));
  const tests = db.assessments.filter((a) => a.course_id === course.id);
  return db.students.filter((s) => s.class_id === course.class_id).sort(by("roll_number")).map((s) => {
    const valueOf = (a) => db.scores[`${a.id} ${s.id}`] ?? null;
    const results = terms.map((t) => {
      const mine = tests.filter((a) => a.term_id === t.id);
      const recovery = mine.find((a) => a.kind === "recovery");
      const extra = recovery && valueOf(recovery);
      const items = mine.filter((a) => a.kind !== "recovery").map((a) => ({ weight: a.weight, max: a.max_score, value: valueOf(a) }));
      return { number: t.number, closed: t.ends_on < today(), ...termAverage(items, extra === undefined || extra === null ? null : Math.floor((extra * 1000 + Math.floor(recovery.max_score / 2)) / recovery.max_score), settings.recovery) };
    });
    const graded = results.filter((r) => r.average !== null);
    const closed = graded.filter((r) => r.closed).map((r) => r.average);
    const all = graded.map((r) => r.average);
    return {
      student_id: s.id, name: s.name, roll_number: s.roll_number, left_on: s.left_on, counts_from: null, terms: results,
      year_average: yearAverage(closed), outlook: project(closed, terms.length, settings.pass_mark),
      forecast: { average: yearAverage(all), ...project(all, terms.length, settings.pass_mark) }, absences: absencesOf(ws, course, s.id),
    };
  });
}

// reports junta os pareceres de um período ao que ajuda a escrevê-los, como internal/api/reports.go.
function reports(ws, course, term) {
  const inTerm = ({ held_on: day }) => day >= term.starts_on && day <= term.ends_on;
  const given = db.lessons.filter((l) => l.course_id === course.id && l.attendance_taken_at && inTerm(l));
  return summary(ws, course).map(({ student_id, name, roll_number, left_on, terms }) => {
    const sums = { absent: 0, justified: 0 };
    for (const l of given) if (db.marks[l.id]?.[student_id]) sums[db.marks[l.id][student_id]] += l.periods;
    const saved = db.reports.find((r) => r.course_id === course.id && r.term_id === term.id && r.student_id === student_id);
    return { student_id, name, roll_number, left: left_on, average: terms.find((t) => t.number === term.number).average,
      missed: countAbsences(sums.absent, sums.justified, course.planned_periods, db.workspaces.find((w) => w.id === ws)).counted,
      given: given.reduce((n, l) => n + l.periods, 0), notes: db.notes.filter((n) => n.student_id === student_id && inTerm(n)).length,
      report: saved ? { ...pick(saved, "body", "ready", "rev"), author: db.me.name } : null };
  }).filter((r) => r.report || !r.left);
}

// Uma conta vence no mês seguinte, no dia que o professor escolheu.
const dueOn = (month) => isoDate(new Date(Number(month.slice(0, 4)), Number(month.slice(5, 7)), db.receiving.due_day));

function pending(ws, date) {
  const mine = own(db.courses, ws).filter((c) => c.teacher_id === db.me.id && !classOf(c).archived_at);
  const about = (c) => ({ course_id: c.id, subject: c.subject, class_id: c.class_id, class_name: classOf(c).name });
  return {
    assessments: mine.flatMap((c) => db.assessments.filter((a) => a.course_id === c.id && a.kind === "regular" && a.held_on && a.held_on <= date)
      .map((a) => ({ id: a.id, title: a.title, held_on: a.held_on, ...about(c), missing: active(c.class_id).filter((s) => db.scores[`${a.id} ${s.id}`] === undefined).length })))
      .filter((a) => a.missing).sort(by("held_on", "class_name", "title")),
    absences: mine.flatMap((c) => active(c.class_id).map((s) => ({ student_id: s.id, name: s.name, ...about(c), ...absencesOf(ws, c, s.id) })))
      .filter((a) => a.level === "near" || a.level === "over"),
    bills: billing(ws).months.filter((m) => m.total > m.paid && !m.unpriced && m.due_on < date)
      .map((m) => pick(m, "course_id", "subject", "class_id", "class_name", "month", "due_on")),
  };
}

function billing(ws) {
  const prices = own(db.prices, ws).sort(by("course_id", "valid_from"));
  const months = new Map();
  const at = (course_id, month) => {
    const id = `${month} ${course_id}`;
    if (!months.has(id)) {
      const course = db.courses.find((c) => c.id === course_id);
      months.set(id, { course_id, class_id: course.class_id, class_name: classOf(course).name, subject: course.subject, month, days: [], unpriced: 0, absences: 0, total: 0, paid: 0, paid_on: null, due_on: dueOn(month) });
    }
    return months.get(id);
  };
  for (const l of own(db.lessons, ws).filter((x) => x.attendance_taken_at).sort(by("held_on"))) {
    const m = at(l.course_id, `${l.held_on.slice(0, 7)}-01`);
    const price = prices.findLast((p) => p.course_id === l.course_id && p.valid_from <= l.held_on);
    m.days.push(l.held_on);
    if (price) m.total += price.cents;
    else m.unpriced++;
    if (Object.keys(db.marks[l.id] ?? {}).length) m.absences++;
  }
  for (const p of own(db.payments, ws)) Object.assign(at(p.course_id, p.month), { paid: p.cents, paid_on: p.paid_on });
  return { months: [...months.values()].sort(by("month", "class_name", "subject")), prices, settings: db.receiving };
}

const addCourse = (ws, body) => add(db.courses, { ws, id: newId(), color: "", planned_periods: 0, ...body, teacher_id: body.teacher_id || db.me.id });

function enroll(ws, class_id, names) {
  const last = Math.max(0, ...db.students.filter((s) => s.class_id === class_id).map((s) => s.roll_number));
  return names.map((name, i) => add(db.students, { ws, class_id, id: newId(), name, roll_number: last + i + 1, joined_on: today(), left_on: null, transferred: false, from_class: null, to_class: "" }));
}

// Cada rota recebe o espaço, os IDs do caminho, o corpo e a query.
const examRow = (e) => {
  const course = db.courses.find((c) => c.id === e.course_id);
  const { name: class_name, school_year } = classOf(course);
  return { ...pick(e, "id", "course_id", "topic", "held_on", "max_score", "assessment_id"), subject: course.subject, class_name, school_year,
    questions: e.questions.length, points: e.questions.reduce((sum, q) => sum + q.points, 0) };
};

const routes = [
  ["GET", "", (ws) => need(db.workspaces.find((w) => w.id === ws))],
  ["PATCH", "", (ws, _, body) => Object.assign(db.workspaces.find((w) => w.id === ws), body)],
  ["DELETE", "", (ws) => {
    if (own(db.classes, ws).length) fail(409);
    removeWhere(db.workspaces, (w) => w.id === ws);
  }],
  ["GET", "/members", (ws) => own(db.members, ws)],
  ["GET", "/invites", () => []],
  ["GET", "/week", (ws, _, __, query) => week(ws, query.get("date") ?? today())],
  ["GET", "/pending", (ws, _, __, query) => pending(ws, query.get("date") ?? today())],
  ["GET", "/billing", (ws) => billing(ws)],
  ["PUT", "/billing/settings", (_ws, _, body) => Object.assign(db.receiving, body)],
  ["GET", "/timetable", (ws) => own(db.slots, ws).sort(by("weekday", "starts_at"))],
  ["PUT", "/timetable/:", (ws, [id], body) => {
    const slot = find(db.slots, ws, id);
    const plans = db.plans.filter((p) => p.course_id === slot.course_id && p.starts_at === slot.starts_at && (parse(p.day).getDay() || 7) === slot.weekday
      && !db.lessons.some((l) => l.course_id === p.course_id && l.held_on === p.day && l.starts_at === p.starts_at));
    movePlans(plans, (p) => isoDate(addDays(parse(p.day), body.weekday - slot.weekday)), clock(body.starts_at));
    return Object.assign(slot, body, { starts_at: clock(body.starts_at), ends_at: clock(body.ends_at), valid_from: body.valid_from ?? today(), valid_until: body.valid_until ?? null });
  }],
  ["DELETE", "/timetable/:", (ws, [id]) => removeWhere(db.slots, (s) => s.id === id)],
  ["POST", "/courses/:/timetable", (ws, [course_id], body) => add(db.slots, { ws, id: newId(), course_id, weekday: body.weekday, starts_at: clock(body.starts_at), ends_at: clock(body.ends_at), valid_from: body.valid_from ?? today(), valid_until: body.valid_until ?? null })],
  ["GET", "/terms", (ws) => own(db.terms, ws).sort(by("school_year", "number"))],
  ["PUT", "/terms/:", (ws, [year], body) => {
    if (body.some((t, i) => t.starts_on > t.ends_on || (i && t.starts_on <= body[i - 1].ends_on))) fail(422);
    const old = own(db.terms, ws).filter((t) => t.school_year === Number(year));
    if (old.some((t) => t.number > body.length && db.assessments.some((a) => a.term_id === t.id))) fail(409);
    removeWhere(db.terms, (t) => old.includes(t));
    return body.map((t, i) => add(db.terms, { ws, id: old.find((o) => o.number === i + 1)?.id ?? newId(), school_year: Number(year), number: i + 1, ...t }));
  }],
  ["GET", "/days-off", (ws) => own(db.daysOff, ws).sort(by("starts_on"))],
  ["POST", "/days-off", (ws, _, body) => body.map((d) => add(db.daysOff, { ws, id: newId(), ...d }))],
  ["PUT", "/days-off/:", (ws, [id], body) => Object.assign(find(db.daysOff, ws, id), body)],
  ["DELETE", "/days-off/:", (ws, [id]) => removeWhere(db.daysOff, (d) => d.id === id)],
  ["GET", "/classes", (ws, _, __, query) => own(db.classes, ws).filter(archivedIs(query)).sort(by("name"))],
  ["POST", "/classes", (ws, _, { course, students, ...body }) => { // a turma, a matéria e os alunos num só pedido
    const group = add(db.classes, { ws, id: newId(), school_name: null, ...body, archived_at: null });
    if (students) enroll(ws, group.id, students);
    return { ...group, course_id: course && addCourse(ws, { ...course, class_id: group.id }).id };
  }],
  ["PATCH", "/classes/:", (ws, [id], { archived, ...body }) => Object.assign(find(db.classes, ws, id), body, archived === undefined ? {} : { archived_at: archived ? nowText() : null })],
  ["GET", "/classes/:/students", (ws, [id]) => db.students.filter((s) => s.class_id === id).sort(by("roll_number"))],
  ["POST", "/classes/:/students", (ws, [id], { names }) => enroll(ws, id, names)],
  ["PATCH", "/classes/:/students/:", (ws, [, id], body) => Object.assign(find(db.students, ws, id), pick(body, "roll_number", "left_on"))],
  ["PATCH", "/students/:", (ws, [id], { name }) => Object.assign(find(db.students, ws, id), { name })],
  ["GET", "/courses", (ws, _, __, query) => own(db.courses, ws).filter((c) => archivedIs(query)(classOf(c))).map((c) => ({ ...c, students: active(c.class_id).length })).sort(by("subject"))],
  ["POST", "/courses", (ws, _, body) => addCourse(ws, body)],
  ["PATCH", "/courses/:", (ws, [id], body) => Object.assign(find(db.courses, ws, id), body)],
  ["GET", "/courses/:/summary", (ws, [id]) => summary(ws, find(db.courses, ws, id))],
  ["GET", "/courses/:/lessons", (ws, [id]) => own(db.lessons, ws).filter((l) => l.course_id === id).sort(by("held_on", "starts_at"))],
  ["POST", "/courses/:/lessons", (ws, [course_id], body) => {
    const starts_at = clock(body.starts_at);
    if (db.lessons.some((l) => l.course_id === course_id && l.held_on === body.held_on && l.starts_at === starts_at)) fail(409);
    return add(db.lessons, { ws, id: newId(), course_id, topic: null, content_taught: null, attendance_taken_at: null, cancelled_at: null, cancel_reason: null, version: 1, ...body, starts_at });
  }],
  ["PATCH", "/lessons/:", (ws, [id], { cancelled, cancel_reason, base: _base, ...body }) => {
    const lesson = find(db.lessons, ws, id);
    const plan = planAt(lesson.course_id, lesson.held_on, lesson.starts_at);
    Object.assign(lesson, body);
    lesson.starts_at = clock(lesson.starts_at);
    if (plan) movePlans([plan], () => lesson.held_on, lesson.starts_at);
    if (cancelled !== undefined) Object.assign(lesson, { cancelled_at: cancelled ? nowText() : null, cancel_reason: cancelled ? cancel_reason ?? null : null });
    return lesson;
  }],
  ["GET", "/courses/:/plans", (ws, [id]) => db.plans.filter((p) => p.course_id === id).sort(by("day", "starts_at"))
    .map((p) => ({ ...p, has_lesson: week(ws, p.day).items.some((l) => l.course_id === id && l.day === p.day && l.starts_at === p.starts_at && !l.cancelled_at && !l.day_off) }))],
  ["PUT", "/courses/:/plans/:/:", (ws, [course_id, day, time], { base, ...body }) => {
    const old = planAt(course_id, day, clock(time));
    if (old && old.rev !== base) fail(412);
    return Object.assign(old ?? add(db.plans, { ws, course_id, day, starts_at: clock(time) }), body, { rev: newId() });
  }],
  ["DELETE", "/courses/:/plans/:/:", (ws, [course_id, day, time]) => removeWhere(db.plans, (p) => p === planAt(course_id, day, clock(time)))],
  ["GET", "/courses/:/notes", (ws, [id]) => active(find(db.courses, ws, id).class_id).map((s) => ({ student_id: s.id, notes: db.notes.filter((n) => n.student_id === s.id).length })).filter((c) => c.notes)],
  ["GET", "/students/:/notes", (ws, [id]) => db.notes.filter((n) => n.student_id === id).sort(by("held_on")).reverse()],
  ["PUT", "/students/:/notes/:", (ws, [student_id, id], { base, ...body }) => {
    const old = db.notes.find((n) => n.id === id);
    if (old && old.rev !== base) fail(412);
    return Object.assign(old ?? add(db.notes, { ws, id, student_id }), body, { rev: newId() });
  }],
  ["DELETE", "/students/:/notes/:", (ws, [, id]) => removeWhere(db.notes, (n) => n.id === id)],
  ["DELETE", "/lessons/:", (ws, [id]) => {
    removeWhere(db.lessons, (l) => l.id === id);
    delete db.marks[id];
  }],
  ["GET", "/lessons/:/attendance", (ws, [id]) => ({ marks: db.marks[id] ?? {} })],
  ["PUT", "/lessons/:/attendance", (ws, [id], { marks }) => {
    find(db.lessons, ws, id).attendance_taken_at = nowText();
    db.marks[id] = { ...marks };
  }],
  ["DELETE", "/lessons/:/attendance", (ws, [id]) => {
    find(db.lessons, ws, id).attendance_taken_at = null;
    delete db.marks[id];
  }],
  ["GET", "/courses/:/assessments", (ws, [id]) => own(db.assessments, ws).filter((a) => a.course_id === id).sort(by("held_on", "title"))],
  ["POST", "/courses/:/assessments", (ws, [course_id], body) => add(db.assessments, { ws, id: newId(), course_id, ...body })],
  ["PATCH", "/assessments/:", (ws, [id], { base: _base, ...body }) => {
    if (Object.entries(db.scores).some(([k, v]) => k.startsWith(`${id} `) && v > body.max_score)) fail(422);
    return Object.assign(find(db.assessments, ws, id), body);
  }],
  ["DELETE", "/assessments/:", (ws, [id]) => {
    removeWhere(db.assessments, (a) => a.id === id);
    for (const e of db.exams) if (e.assessment_id === id) e.assessment_id = null;
  }],
  ["GET", "/exams", (ws) => own(db.exams, ws).map(examRow).sort(by("held_on")).reverse()],
  ["GET", "/courses/:/exams", (ws, [id]) => own(db.exams, ws).filter((e) => e.course_id === id).map(examRow).sort(by("held_on")).reverse()],
  ["GET", "/exams/:", (ws, [id]) => {
    const exam = find(db.exams, ws, id);
    const column = db.assessments.find((a) => a.id === exam.assessment_id);
    return { ...exam, graded_on: column?.held_on ?? null, graded_max: column?.max_score ?? null };
  }],
  ["PUT", "/courses/:/exams/:", (ws, [course_id, id], { base, ...body }) => {
    const old = db.exams.find((e) => e.id === id);
    if (old && old.rev !== base) fail(412);
    return pick(Object.assign(old ?? add(db.exams, { ws, id, course_id, assessment_id: null }), body, { rev: newId() }), "rev");
  }],
  ["DELETE", "/exams/:", (ws, [id]) => removeWhere(db.exams, (e) => e.id === id)],
  ["PUT", "/exams/:/grades", (ws, [id], { term_id, weight }) => {
    const exam = find(db.exams, ws, id);
    exam.assessment_id ??= add(db.assessments, { ws, id: newId(), course_id: exam.course_id, term_id, kind: "regular", title: exam.topic, held_on: exam.held_on, weight, max_score: exam.max_score }).id;
    return pick(exam, "assessment_id");
  }],
  ["GET", "/courses/:/reports/:", (ws, [id, term]) => reports(ws, find(db.courses, ws, id), find(db.terms, ws, term))],
  ["PUT", "/courses/:/reports/:/:", (ws, [course_id, term_id, student_id], { base, ...body }) => {
    const old = db.reports.find((r) => r.course_id === course_id && r.term_id === term_id && r.student_id === student_id);
    if ((old?.rev ?? null) !== base) fail(412);
    return pick(Object.assign(old ?? add(db.reports, { course_id, term_id, student_id }), body, { rev: newId() }), "rev");
  }],
  ["GET", "/courses/:/scores", (ws, [id]) => db.assessments.filter((a) => a.course_id === id).flatMap((a) => db.students
    .filter((s) => db.scores[`${a.id} ${s.id}`] !== undefined).map((s) => ({ assessment_id: a.id, student_id: s.id, value: db.scores[`${a.id} ${s.id}`] })))],
  ["PUT", "/assessments/:/scores/:", (ws, [a, s], { value }) => {
    if (value === null) delete db.scores[`${a} ${s}`];
    else db.scores[`${a} ${s}`] = value;
  }],
  ["PUT", "/courses/:/prices/:", (ws, [course_id, valid_from], { cents }) => {
    removeWhere(db.prices, (p) => p.course_id === course_id && p.valid_from === valid_from);
    add(db.prices, { ws, course_id, valid_from, cents });
  }],
  ["DELETE", "/courses/:/prices/:", (ws, [course_id, from]) => removeWhere(db.prices, (p) => p.course_id === course_id && p.valid_from === from)],
  ["PUT", "/courses/:/payments/:", (ws, [course_id, month], { cents, paid_on }) => {
    removeWhere(db.payments, (p) => p.course_id === course_id && p.month === `${month}-01`);
    add(db.payments, { ws, course_id, month: `${month}-01`, cents, paid_on });
  }],
  ["DELETE", "/courses/:/payments/:", (ws, [course_id, month]) => removeWhere(db.payments, (p) => p.course_id === course_id && p.month === `${month}-01`)],
].map(([method, path, run]) => [method, new RegExp(`^${path.replaceAll(":", "([^/]+)")}$`), run]);

const account = (method, path, body) => {
  const { me } = db;
  if (path === "/me" && method === "PATCH") me.name = body.name;
  if (path === "/me" && method !== "DELETE") return { ...me, workspaces: db.workspaces.map((w) => pick(w, "id", "kind", "name", "role")) };
  if (path === "/workspaces" && method === "POST") {
    if (db.workspaces.some((w) => w.kind !== "personal" && w.name === body.name)) fail(409);
    const { pass_mark, recovery, justified_counts, absence_limit_percent, absence_warn_percent } = db.workspaces.find((w) => w.kind === "personal");
    return add(db.workspaces, { id: newId(), kind: "own_school", role: "admin", name: body.name, pass_mark, recovery, justified_counts, absence_limit_percent, absence_warn_percent });
  }
  return off();
};

// O que se pede fica feito antes de a função devolver: uma nota não se perde ao
// mudar logo de tela. As respostas são cópias, como as que viriam da rede.
export function api(method, path, body) {
  return new Promise((resolve) => {
    const [where, search] = path.split("?");
    const [, ws, rest] = where.match(/^\/workspaces\/([^/]+)(.*)$/) ?? [];
    const input = body === undefined ? undefined : structuredClone(body);
    let result;
    if (ws === undefined) result = account(method, where, input);
    else {
      const [, pattern, run] = routes.find(([m, p]) => m === method && p.test(rest)) ?? [null, null, off];
      result = run(ws, pattern ? rest.match(pattern).slice(1).map(decodeURIComponent) : [], input, new URLSearchParams(search));
    }
    if (method !== "GET") save();
    resolve(structuredClone(result ?? null));
  });
}
