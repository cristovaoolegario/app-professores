import { h, icon } from "./dom.js";

// dialog abre um painel por cima da tela; ao fechar, desaparece.
export function dialog(title, ...children) {
  const close = h("button", { class: "close", type: "button", "aria-label": "Fechar", onclick: () => el.close() }, icon("close"));
  const el = h("dialog", { "aria-label": title }, h("header", {}, h("h2", {}, title), close), children);
  el.addEventListener("close", () => el.remove());
  document.body.append(el);
  el.showModal();
  return el;
}

let fields = 0;

// field junta o rótulo, o campo e a ajuda. O valor entra depois, em control.value.
export function field(label, control, help) {
  const id = `campo-${++fields}`;
  control.id = id;
  if (help) control.setAttribute("aria-describedby", `${id}-ajuda`);
  return h("div", { class: "field" }, h("label", { for: id }, label), control,
    help && h("p", { class: "muted", id: `${id}-ajuda` }, help));
}

export function input(props, value) {
  const el = h("input", props);
  el.value = value ?? "";
  return el;
}

export function select(options, value) {
  const el = h("select", {}, options.map(([v, text]) => h("option", { value: v }, text)));
  if (value !== undefined) el.value = value;
  return el;
}

// formDialog abre um formulário. send faz os pedidos; se falhar, o painel fica
// aberto com o erro, e messages troca o texto de alguns estados HTTP.
export function formDialog(title, { body, action, send, messages = {}, extra = () => [] }) {
  const error = h("p", { class: "alert", role: "alert" });
  const run = async (work, texts = messages) => {
    error.textContent = "";
    const buttons = [...el.querySelectorAll("form button")];
    buttons.forEach((b) => { b.disabled = true; });
    try {
      await work();
      el.close();
    } catch (e) {
      error.textContent = texts[e.status] ?? e.message;
    }
    buttons.forEach((b) => { b.disabled = false; });
  };
  const form = h("form", { onsubmit: (event) => {
    event.preventDefault();
    run(send);
  } }, body, error, h("button", { class: "button primary" }, action), extra(run));
  const el = dialog(title, form);
  [...form.querySelectorAll("input, select, textarea")].find((c) => c.checkVisibility())?.focus();
  return el;
}
