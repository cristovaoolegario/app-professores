import { api } from "./api.js";
import { field, formDialog, input, select } from "./dialog.js";
import { h } from "./dom.js";
import { plain, read } from "./notas.js";

export const spaceName = (workspace) => (workspace.kind === "personal" ? "Aulas particulares" : workspace.name);

export const repeated = "Já tem uma escola com esse nome.";

export const createSchool = async (name) => (await api("POST", "/workspaces", { name })).id;

// addSchool cria uma escola que não usa o app; onSaved corre no fim.
export function addSchool(onSaved) {
  const name = input({ required: true, maxlength: "100", autocomplete: "off" });
  formDialog("Adicionar escola", {
    body: [h("p", { class: "muted" }, "Para escolas que não usam este app. Só você vê as turmas dela. Se a escola usa o app, espere o convite."),
      field("Nome da escola", name)],
    action: "Adicionar",
    messages: { 409: repeated },
    send: async () => {
      await createSchool(name.value);
      await onSaved();
    },
  });
}

// editRules muda as regras de um espaço. As médias e os avisos recalculam-se logo.
export function editRules({ workspace, settings, onSaved }) {
  const path = `/workspaces/${workspace.id}`;
  const school = workspace.kind !== "personal";
  const percent = (value) => input({ type: "number", min: "1", max: "100", required: true, inputmode: "numeric" }, value);
  const name = input({ required: true, maxlength: "100", autocomplete: "off" }, settings.name);
  const pass = input({ required: true, inputmode: "decimal", maxlength: "5", autocomplete: "off" }, plain(settings.pass_mark));
  const recovery = select([["replace_if_higher", "Fica a maior das duas notas"], ["mean_with_term", "Faz média com a nota do período"]], settings.recovery);
  const limit = percent(settings.absence_limit_percent);
  const warn = percent(settings.absence_warn_percent);
  const justified = input({ type: "checkbox" });
  justified.checked = settings.justified_counts;
  formDialog(`Regras: ${spaceName(workspace)}`, {
    body: [school && field("Nome da escola", name),
      field("Média para passar", pass),
      field("Recuperação", recovery),
      field("Limite de faltas, em % das aulas", limit, "O mais comum é 25: a lei pede presença em 75%."),
      field("Avisar quando chegar a esta % do limite", warn),
      h("label", { class: "check" }, justified, "Falta justificada também conta"),
      h("p", { class: "muted" }, "As médias e os avisos já existentes são recalculados. Bimestres e dias sem aula mudam-se em Turmas.")],
    action: "Salvar regras",
    send: async () => {
      const mark = read(pass.value, 1000);
      if (mark === undefined || mark === null) throw new Error("A média é um número de 0 a 10, como 6 ou 6,5.");
      await api("PATCH", path, {
        ...(school ? { name: name.value } : {}), pass_mark: mark, recovery: recovery.value, justified_counts: justified.checked,
        absence_limit_percent: Number(limit.value), absence_warn_percent: Number(warn.value),
      });
      await onSaved();
    },
    extra: (run) => [workspace.kind === "own_school" && h("button", { class: "button danger", type: "button", onclick: () => run(async () => {
      await api("DELETE", path);
      await onSaved();
    }, { 409: "Só dá para apagar uma escola sem turmas, nem arquivadas." }) }, "Apagar escola")],
  });
}

// rulesText resume as regras numa linha.
export const rulesText = (s) => `Média ${plain(s.pass_mark)}, até ${s.absence_limit_percent}% de faltas`;
