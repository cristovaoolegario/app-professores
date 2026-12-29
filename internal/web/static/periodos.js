import { api } from "./api.js";
import { field, formDialog, input, select } from "./dialog.js";
import { h } from "./dom.js";

const words = { 2: "semestre", 3: "trimestre", 4: "bimestre" };

// termWord é o nome dos períodos, pelo número deles no ano.
export const termWord = (terms) => words[terms.length] ?? "período";

export const manages = (workspace) => workspace.role !== "teacher";

// Datas habituais, só como ponto de partida: cada escola tem as suas.
const usual = {
  2: [["02-02", "07-03"], ["07-27", "12-11"]],
  3: [["02-02", "05-08"], ["05-11", "08-28"], ["08-31", "12-11"]],
  4: [["02-02", "04-17"], ["04-22", "07-03"], ["07-27", "09-25"], ["09-28", "12-11"]],
};

// editTerms define os períodos do ano num espaço e chama onSaved no fim.
export async function editTerms({ workspace, year, onSaved }) {
  const terms = (await api("GET", `/workspaces/${workspace.id}/terms`)).filter((t) => t.school_year === year);
  const count = select([["4", "4 bimestres"], ["3", "3 trimestres"], ["2", "2 semestres"]], String(words[terms.length] ? terms.length : 4));
  const rows = h("div", { class: "periods" });
  let dates = [];
  const draw = () => {
    const n = Number(count.value);
    const values = terms.length === n ? terms.map((t) => [t.starts_on, t.ends_on])
      : usual[n].map((pair) => pair.map((d) => `${year}-${d}`));
    dates = values.map(([from, to]) => [input({ type: "date", required: true }, from), input({ type: "date", required: true }, to)]);
    rows.replaceChildren(...dates.map(([from, to], i) => h("fieldset", {},
      h("legend", {}, `${i + 1}º ${words[n]}`), field("Começa", from), field("Acaba", to))));
  };
  count.addEventListener("change", draw);
  draw();
  formDialog(`Bimestres de ${year}`, {
    body: [field("Como o ano se divide", count), h("p", { class: "muted" }, "Confira as datas no calendário da escola."), rows],
    action: "Salvar",
    messages: {
      409: "Já há avaliações ou pareceres num período que ia desaparecer.",
      422: "Confira as datas: cada período começa depois de o anterior acabar.",
    },
    send: async () => {
      await api("PUT", `/workspaces/${workspace.id}/terms/${year}`,
        dates.map(([from, to]) => ({ starts_on: from.value, ends_on: to.value })));
      onSaved();
    },
  });
}
