// Envia as chamadas e as notas feitas neste aparelho, logo ou quando a internet voltar.
import { api, ApiError, isOffline } from "./api.js";
import { addDays, hour, isoDate, longDay, noClass } from "./dates.js";
import { dialog } from "./dialog.js";
import { fill, h } from "./dom.js";
import { drop, entryKey, keep, preparedKey, recall, remember, waiting, waitingFor } from "./guardado.js";

const wait = 10_000; // são pedidos pequenos: se demora mais, fica na fila
const plural = (n, one, many) => `${n} ${n === 1 ? one : many}`;

// amount diz quantas são: "1 chamada e 3 notas".
export function amount(entries) {
  const scores = entries.filter((e) => e.assessment).length;
  const lessons = entries.length - scores;
  return [lessons > 0 && plural(lessons, "chamada", "chamadas"), scores > 0 && plural(scores, "nota", "notas")].filter(Boolean).join(" e ");
}

// Vale a pena tentar mais tarde: não chegou, ou o servidor é que falhou.
const later = (e) => !e.status || e.status >= 500 || e.status === 429;

// Um envio de cada vez, também entre separadores do navegador.
export const alone = (work, name = "envio") => (navigator.locks ? navigator.locks.request(name, work) : work());

// register cria a aula no servidor, ou encontra-a se já existir.
export async function register({ ws, course_id, day, starts_at, periods }) {
  const space = `/workspaces/${ws}`;
  try {
    return (await api("POST", `${space}/courses/${course_id}/lessons`, { held_on: day, starts_at, periods }, { wait })).id;
  } catch (e) {
    if (e.status !== 409) throw e;
    // Já foi registada noutro aparelho: usa essa.
    const { items } = await api("GET", `${space}/week?date=${day}`);
    const id = items.find((l) => l.course_id === course_id && l.day === day && l.starts_at.startsWith(starts_at))?.lesson_id;
    if (!id) throw isOffline() ? new ApiError("Sem conexão. Verifique a internet.") : e;
    return id;
  }
}

// note põe nas cópias o que o servidor acabou de aceitar. marks null = por fazer.
export async function note({ ws, course_id, day, starts_at }, lessonId, marks) {
  localStorage.removeItem(preparedKey); // as contas de faltas mudaram: guarda-as de novo
  const space = `/workspaces/${ws}`;
  const path = `${space}/week?date=${day}`;
  const week = await recall(path);
  const lesson = week?.items.find((l) => l.course_id === course_id && l.day === day && l.starts_at.startsWith(starts_at.slice(0, 5)));
  if (lesson) {
    lesson.lesson_id = lessonId;
    lesson.attendance_taken_at = marks && new Date().toISOString();
    await remember(path, week);
  }
  await remember(`${space}/lessons/${lessonId}/attendance`, { marks: marks ?? {} });
}

// send envia uma chamada da fila e tira-a de lá. Se entretanto a pessoa a
// mudou, a nova fica, a partir do que o servidor já tem.
async function send(entry) {
  const key = entryKey(entry);
  const id = entry.lesson_id ?? await register(entry);
  const { marks, base, force } = entry;
  await api("PUT", `/workspaces/${entry.ws}/lessons/${id}/attendance`, force ? { marks } : { marks, base }, { wait });
  await note(entry, id, marks);
  const now = waitingFor(key);
  if (now && now.rev !== entry.rev) keep({ ...now, base: marks, lesson_id: id });
  else drop(key);
  dispatchEvent(new CustomEvent("enviada", { detail: { key, id } }));
  return id;
}

export const conflict = "Esta chamada foi mudada noutro aparelho. Escolha com qual fica.";

// deliver guarda a chamada e tenta enviá-la já. Devolve o ID da aula, ou
// undefined se ficou na fila. Se o servidor a recusar, fica como estava.
export async function deliver(entry) {
  const key = entryKey(entry);
  const before = waitingFor(key);
  keep({ ...entry, rev: crypto.randomUUID(), at: new Date().toISOString() });
  return alone(async () => {
    const now = waitingFor(key);
    try {
      return await send(now);
    } catch (e) {
      if (later(e)) return undefined;
      if (e.status === 412) {
        keep({ ...now, problem: 412 });
        throw new Error(conflict);
      }
      if (before) keep(before);
      else drop(key);
      throw e;
    }
  });
}

// sendScore envia uma nota da fila, se ainda lá estiver. Cada nota espera só por
// si própria: podem ir várias ao mesmo tempo. Sem rede dá erro e a nota fica; se o
// servidor a recusar, fica à espera da pessoa. keepalive: o pedido chega ao fim
// mesmo que se saia da página.
export const sendScore = (key) => alone(async () => {
  const entry = waitingFor(key);
  if (!entry || entry.problem) return;
  const { ws, assessment, student, value, base, force } = entry;
  try {
    await api("PUT", `/workspaces/${ws}/assessments/${assessment}/scores/${student}`, force ? { value } : { value, base }, { wait, keepalive: true });
  } catch (e) {
    if (later(e)) throw e;
    const now = waitingFor(key);
    if (now?.rev === entry.rev) keep({ ...now, problem: e.status });
    return;
  }
  await noteScore(entry);
  const now = waitingFor(key);
  if (now && now.rev !== entry.rev) keep({ ...now, base: value }); // mudou-a entretanto
  else if (now) drop(key);
  dispatchEvent(new CustomEvent("enviada", { detail: { key, value } }));
}, `envio ${key}`);

// noteScore põe a nota na cópia das notas da matéria, uma de cada vez.
const noteScore = ({ ws, course_id, assessment, student, value }) => alone(async () => {
  const path = `/workspaces/${ws}/courses/${course_id}/scores`;
  const rows = await recall(path);
  if (!rows) return;
  const others = rows.filter((r) => r.assessment_id !== assessment || r.student_id !== student);
  await remember(path, value === null ? others : [...others, { assessment_id: assessment, student_id: student, value }]);
}, "notas guardadas");

// flush envia o que está à espera. Para à primeira falha de rede.
export const flush = () => alone(async () => {
  for (const { problem, ...entry } of waiting()) {
    if (problem) continue; // espera pela pessoa
    try {
      if (entry.assessment) await sendScore(entryKey(entry));
      else await send(entry);
    } catch (e) {
      if (later(e)) return;
      const now = waitingFor(entryKey(entry));
      if (now) keep({ ...now, problem: e.status });
    }
  }
});

// prepare guarda o que a chamada precisa, das aulas de hoje até ao fim da
// próxima semana e das que ficaram por fazer, e as notas de todas as matérias que a
// pessoa dá. De tempos a tempos chega.
export async function prepare(me) {
  const age = Date.now() - Number(localStorage.getItem(preparedKey) ?? 0);
  if (isOffline() || (age >= 0 && age < 10 * 60_000)) return;
  const now = new Date();
  const today = isoDate(now);
  for (const ws of me.workspaces) {
    const space = `/workspaces/${ws.id}`;
    const [courses, , , ...weeks] = await Promise.all([api("GET", `${space}/courses`), api("GET", `${space}/classes`), api("GET", space),
      ...[-7, 0, 7].map((n) => api("GET", `${space}/week?date=${isoDate(addDays(now, n))}`))]);
    const lessons = weeks.flatMap((w) => w.items).filter((l) => l.teacher_id === me.id && !noClass(l) && (l.day >= today || !l.attendance_taken_at));
    const taught = courses.filter((c) => c.teacher_id === me.id);
    if (taught.length) await api("GET", `${space}/terms`);
    for (const { id } of taught) {
      await Promise.all(["summary", "assessments", "scores"].map((what) => api("GET", `${space}/courses/${id}/${what}`)));
    }
    for (const course of courses.filter((c) => lessons.some((l) => l.course_id === c.id))) {
      const own = lessons.filter((l) => l.course_id === course.id);
      const path = `${space}/courses/${course.id}`;
      await Promise.all([api("GET", `${space}/classes/${course.class_id}/students`),
        own.some((l) => l.lesson_id) && api("GET", `${path}/lessons`),
        ...own.filter((l) => l.saved_at ?? (l.attendance_taken_at && !l.waiting)).map((l) => api("GET", `${space}/lessons/${l.lesson_id}/attendance`))]);
    }
  }
  if (!isOffline()) localStorage.setItem(preparedKey, String(Date.now()));
}

const problems = {
  404: "A aula já não existe no servidor.", 403: "Já não dá esta matéria.", 409: "A aula está marcada como não dada.",
  422: "Algum destes alunos já não está na turma.",
};
const scoreProblems = {
  404: "A avaliação já não existe no servidor.", 403: "Já não dá esta matéria.",
  422: "A nota passa do que a avaliação vale agora, ou o aluno já não está na turma.",
};
const grade = (value) => (value === null || value === undefined ? "sem nota" : (value / 100).toLocaleString("pt-BR", { minimumFractionDigits: 1 }));

function marksText(marks, names) {
  const away = Object.entries(marks).map(([id, mark]) => `${names[id] ?? "outro aluno"}${mark === "justified" ? " (justificada)" : ""}`);
  return away.length ? `faltou: ${away.join(", ")}` : "ninguém faltou";
}

// showWaiting lista as chamadas e as notas por enviar, e deixa resolver as que o servidor recusou.
export async function showWaiting(onDone) {
  const list = h("ul", { class: "people" });
  const error = h("p", { class: "alert", role: "alert" });
  const el = dialog("Por enviar", h("p", { class: "muted" }, "Está guardado só neste aparelho. Vai sozinho quando houver internet, com o app aberto."), list, error);
  const attempt = (work) => async (event) => {
    event.target.disabled = true;
    error.textContent = "";
    try {
      await work();
      el.close();
      onDone();
    } catch (e) {
      error.textContent = e.message;
      event.target.disabled = false;
    }
  };
  const again = (entry, force) => attempt(async () => {
    const { problem: _old, ...clean } = entry;
    if (entry.assessment) {
      keep({ ...clean, force, rev: crypto.randomUUID() });
      await sendScore(entryKey(entry)).catch(() => {});
      if (!waitingFor(entryKey(entry))) return;
      if (waitingFor(entryKey(entry)).problem) throw new Error("O servidor voltou a não aceitar esta nota.");
    } else if (await deliver({ ...clean, force })) return;
    throw new Error("Sem conexão. Fica guardada neste aparelho.");
  });
  // As notas sem problemas vão juntas, uma linha por avaliação.
  const calm = new Map();
  for (const e of waiting().filter((e) => e.assessment && !e.problem)) calm.set(e.assessment, [...(calm.get(e.assessment) ?? []), e]);
  const scores = [...calm.values()].map((all) => h("li", {}, h("div", { class: "waiting" },
    h("span", { class: "what" }, h("strong", {}, `${all[0].class_name}, ${all[0].subject}, ${all[0].title}`),
      h("small", {}, `Neste aparelho, ${all.map((e) => `${e.name}: ${grade(e.value)}`).join("; ")}.`)))));
  const rows = await Promise.all(waiting().filter((e) => !e.assessment || e.problem).map(async (e) => {
    const title = e.assessment ? `${e.class_name}, ${e.subject}, ${e.title}, ${e.name}`
      : `${e.class_name}, ${e.subject}, ${longDay(e.day)}, ${hour(e.starts_at)}`;
    const button = (text, kind, onclick) => h("button", { class: kind, type: "button", "aria-label": `${text}: ${title}`, onclick }, text);
    const discard = (text) => button(text, "button danger", attempt(async () => drop(entryKey(e))));
    let other = "não foi possível ver";
    if (e.problem === 412) {
      try {
        if (e.assessment) {
          const all = await api("GET", `/workspaces/${e.ws}/courses/${e.course_id}/scores`);
          other = grade(all.find((r) => r.assessment_id === e.assessment && r.student_id === e.student)?.value);
        } else {
          const { items } = await api("GET", `/workspaces/${e.ws}/week?date=${e.day}`);
          const l = items.find((x) => entryKey({ ...x, ws: e.ws }) === entryKey(e));
          other = l?.saved_at ? marksText((await api("GET", `/workspaces/${e.ws}/lessons/${l.lesson_id}/attendance`)).marks, e.names) : "por fazer";
        }
      } catch { /* sem rede escolhe-se na mesma, ou mais tarde */ }
    }
    return h("li", {}, h("div", { class: "waiting" },
      h("span", { class: "what" }, h("strong", {}, title), h("small", {}, `Neste aparelho, ${e.assessment ? grade(e.value) : marksText(e.marks, e.names)}.`),
        e.problem === 412 && h("small", {}, `No outro, ${other}.`),
        e.problem && h("small", { class: "clash" }, e.problem === 412 ? "Foi mudada noutro aparelho. Escolha com qual fica." : (e.assessment ? scoreProblems : problems)[e.problem] ?? "O servidor não aceitou.")),
      h("div", { class: "data-buttons" }, e.problem === 412 ? [button("Ficar com esta", "button primary", again(e, true)), discard("Ficar com a outra")]
        : e.problem && [button("Tentar de novo", "button", again(e)), discard("Apagar deste aparelho")])));
  }));
  fill(list, rows, scores);
}

// watch mostra a faixa no topo e trata dos envios enquanto a página está aberta.
export function watch(bar, reload) {
  // Com internet, quase tudo segue num instante: a faixa só aparece se demorar. A
  // piscar, empurrava a página debaixo do dedo.
  let timer;
  const draw = () => {
    const revs = waiting().map((e) => e.rev);
    if (!bar.hidden || isOffline() || !revs.length || waiting().some((e) => e.problem)) paint();
    else timer ??= setTimeout(() => {
      timer = undefined;
      if (waiting().some((e) => revs.includes(e.rev))) paint();
      else draw();
    }, 1500);
  };
  const paint = () => {
    const all = waiting();
    const stuck = all.filter((e) => e.problem);
    const text = [
      isOffline() && "Sem internet, com o que ficou guardado.",
      stuck.length > 0 ? `${amount(stuck)} ${stuck.length === 1 ? "precisa" : "precisam"} da sua atenção.`
        : all.length > 0 && `${amount(all)} por enviar.`,
    ].filter(Boolean).join(" ");
    bar.hidden = !text;
    bar.classList.toggle("stuck", stuck.length > 0);
    fill(bar, h("span", {}, text), all.length > 0 && h("button", { type: "button", onclick: () => showWaiting(reload) }, "Ver"));
  };
  // Sem nada para enviar, um pedido pequeno diz se a internet voltou.
  const check = async () => {
    if (waiting().some((e) => !e.problem)) await flush();
    if (isOffline()) await api("GET", "/me").catch(() => {});
  };
  for (const event of ["rede", "fila", "storage"]) addEventListener(event, draw);
  addEventListener("online", () => setTimeout(check));
  document.addEventListener("visibilitychange", () => document.hidden || check());
  setInterval(check, 20_000);
  draw();
  check();
}
