import { api } from "./api.js";
import { clashGuard, lessonClashes } from "./choque.js";
import { isoDate } from "./dates.js";
import { field, formDialog, input, select } from "./dialog.js";
import { h } from "./dom.js";

const taken = "Esta matéria já tem uma aula nesse dia e hora.";

// editLesson marca uma aula fora do horário, numa das matérias de choices, ou
// muda lesson, que é da matéria choices[0]. Recebe de volta o dia e a hora.
export function editLesson({ me, choices, day, lesson, onSaved, onDeleted }) {
  // Com várias turmas, nenhuma vem escolhida: era fácil marcar na errada.
  const which = select([...(choices.length > 1 ? [["", "Escolha a turma"]] : []), ...choices.map((c, i) => [String(i), c.label])]);
  which.required = true;
  const date = input({ type: "date", required: true, max: lesson?.attendance_taken_at ? isoDate(new Date()) : undefined }, lesson?.held_on ?? day);
  const from = input({ type: "time", required: true }, lesson?.starts_at.slice(0, 5));
  const periods = input({ type: "number", min: "1", max: "10", required: true, inputmode: "numeric" }, lesson?.periods ?? 1);
  const topic = input({ maxlength: "100", autocomplete: "off" }, lesson?.topic);
  let sure = false;
  const guard = clashGuard();

  const el = formDialog(lesson ? "Editar aula extra" : "Marcar aula extra", {
    body: [!lesson && h("p", { class: "muted" }, "Para reposições e trocas. O horário de todas as semanas não muda."),
      !lesson && field("Turma", which),
      h("div", { class: "two" }, field("Dia", date), field("Começa", from)),
      field("Horas-aula", periods, "Quantas faltas conta para quem não vier."),
      field("Assunto", topic, "Pode ficar vazio.")],
    action: lesson ? "Salvar" : "Marcar",
    messages: { 409: taken },
    send: async () => {
      const { space, course } = choices[lesson ? 0 : which.value];
      const data = { held_on: date.value, starts_at: from.value, periods: Number(periods.value), topic: topic.value.trim() || null };
      // Na hora de uma aula do horário o servidor aceitava, e ficava uma aula só.
      const { items } = await api("GET", `${space}/week?date=${data.held_on}`);
      if (items.some((l) => l.course_id === course.id && l.day === data.held_on && l.starts_at.startsWith(data.starts_at)
        && (!lesson || l.lesson_id !== lesson.id))) throw new Error(taken);
      const moved = !lesson || lesson.held_on !== data.held_on || lesson.starts_at.slice(0, 5) !== data.starts_at || lesson.periods < data.periods;
      if (moved) await guard(el, () => lessonClashes(me, { teacher: course.teacher_id, space, lesson: data, skip: lesson?.id }));
      if (lesson) await api("PATCH", `${space}/lessons/${lesson.id}`, data);
      else await api("POST", `${space}/courses/${course.id}/lessons`, data);
      await onSaved(data.held_on, data.starts_at);
    },
    extra: (run) => [lesson && h("button", { class: "button danger", type: "button", onclick: (event) => {
      if (lesson.attendance_taken_at && !sure) {
        sure = true; // as faltas não voltam: pede um segundo toque
        event.target.textContent = "Apagar mesmo, com a chamada já feita";
        return;
      }
      run(async () => {
        await api("DELETE", `${choices[0].space}/lessons/${lesson.id}`);
        onDeleted();
      });
    } }, "Apagar aula")],
  });
}

// cancelLesson pergunta o motivo e marca que a aula não aconteceu. mark faz o pedido.
export function cancelLesson({ future, taken, mark }) {
  const reason = input({ maxlength: "100", autocomplete: "off" });
  formDialog(future ? "Não vai haver esta aula" : "Não houve esta aula", {
    body: [h("p", { class: "muted" }, "A aula deixa de pedir chamada e não conta faltas. O horário das outras semanas não muda."),
      taken && h("p", {}, h("strong", {}, "A chamada que já fez desta aula é apagada.")),
      field("Motivo", reason, "Pode ficar vazio.")],
    action: taken ? "Apagar a chamada e marcar" : "Marcar sem aula",
    send: () => mark(reason.value.trim() || null),
  });
}
