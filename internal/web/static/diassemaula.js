import { api } from "./api.js";
import { shortDay, weekday } from "./dates.js";
import { dialog, field, formDialog, input } from "./dialog.js";
import { h } from "./dom.js";
import { holidays } from "./feriados.js";

// span é "terça, 07/09", ou "05/07 a 23/07".
export const span = (d) => (d.starts_on === d.ends_on ? `${weekday(d.starts_on)}, ${shortDay(d.starts_on)}`
  : `${shortDay(d.starts_on)} a ${shortDay(d.ends_on)}`);

const messages = { 422: "Confira as datas: o último dia não pode vir antes do primeiro." };

// editDaysOff lista os dias sem aula de um ano num espaço, para os mudar.
export function editDaysOff({ workspace, year, days, onSaved }) {
  const path = `/workspaces/${workspace.id}/days-off`;
  const go = (work) => () => {
    el.close();
    work();
  };

  const edit = (d) => {
    const name = input({ required: true, maxlength: "100", autocomplete: "off" }, d?.name);
    const from = input({ type: "date", required: true }, d?.starts_on);
    const to = input({ type: "date" }, d && d.ends_on !== d.starts_on ? d.ends_on : "");
    formDialog(d ? "Editar dia sem aula" : "Adicionar dia sem aula", {
      body: [field("Motivo", name, "Feriado, recesso, reunião pedagógica."),
        h("div", { class: "two" }, field("Dia", from), field("Até", to, "Se for mais de um dia."))],
      action: d ? "Salvar" : "Adicionar",
      messages,
      send: async () => {
        const data = { name: name.value.trim(), starts_on: from.value, ends_on: to.value || null };
        if (d) await api("PUT", `${path}/${d.id}`, data);
        else await api("POST", path, [data]);
        await onSaved();
      },
      extra: (run) => [d && h("button", { class: "button danger", type: "button", onclick: () => run(async () => {
        await api("DELETE", `${path}/${d.id}`);
        await onSaved();
      }) }, "Apagar")],
    });
  };

  // Os que já estão marcados, mesmo com outro nome, não aparecem outra vez.
  const left = holidays(year).filter((f) => !days.some((d) => d.starts_on <= f.starts_on && d.ends_on >= f.ends_on));
  const addHolidays = () => {
    const boxes = left.map((f) => {
      const box = input({ type: "checkbox" });
      box.checked = !f.optional;
      return { f, box };
    });
    formDialog(`Feriados de ${year}`, {
      body: [h("p", { class: "muted" }, "São os nacionais. Os do seu estado e da sua cidade adicionam-se à parte."),
        h("div", { class: "checks" }, boxes.map(({ f, box }) => h("label", { class: "check" }, box,
          h("span", {}, `${f.name}, ${span(f)}${f.optional ? " (facultativo)" : ""}`))))],
      action: "Marcar feriados",
      send: async () => {
        const list = boxes.filter(({ box }) => box.checked).map(({ f }) => ({ name: f.name, starts_on: f.starts_on, ends_on: f.ends_on }));
        if (!list.length) throw new Error("Escolha pelo menos um feriado.");
        await api("POST", path, list);
        await onSaved();
      },
    });
  };

  const el = dialog(`Dias sem aula de ${year}`,
    h("p", { class: "muted" }, "Nestes dias as aulas do horário não pedem chamada."),
    days.length > 0 && h("ul", { class: "people" }, days.map((d) => h("li", {},
      h("button", { type: "button", "aria-label": `Editar ${d.name}`, onclick: go(() => edit(d)) },
        h("span", { class: "what" }, h("strong", {}, d.name), h("small", {}, span(d))), h("span", { class: "go" }, "Editar"))))),
    h("div", { class: "choices" },
      left.length > 0 && h("button", { class: days.length ? "button" : "button primary", type: "button", onclick: go(addHolidays) }, "Marcar feriados nacionais"),
      h("button", { class: "button", type: "button", onclick: go(() => edit()) }, "Adicionar outro dia")));
}
