// Cobrar um mês: a mensagem pronta para enviar, e como o professor recebe.
import { api } from "./api.js";
import { monthOf, parse, shortDay } from "./dates.js";
import { dialog, field, formDialog, input, select } from "./dialog.js";
import { h } from "./dom.js";
import { ascii, brcode, cleanKey, kindName, kinds } from "./pix.js";

const currency = new Intl.NumberFormat("pt-BR", { style: "currency", currency: "BRL" });
export const money = (cents) => currency.format(cents / 100);
export const plural = (n, one, many) => `${n} ${n === 1 ? one : many}`;
const list = new Intl.ListFormat("pt-BR", { type: "conjunction" });

export const owed = (m) => m.total - m.paid;

// daysText: "3 aulas: dias 7, 14 e 28". Duas aulas no mesmo dia contam as duas.
export function daysText(days, each = "") {
  const dates = [...new Set(days)].map((d) => String(Number(d.slice(8))));
  return `${plural(days.length, "aula", "aulas")}${each}: ${dates.length === 1 ? "dia" : "dias"} ${list.format(dates)}`;
}

export const isLate = (m, today) => today > m.due_on;

export function dueText(m, today) {
  const day = shortDay(m.due_on);
  const late = Math.round((parse(today) - parse(m.due_on)) / 86_400_000);
  if (late > 0) return `Venceu em ${day}, há ${plural(late, "dia", "dias")}`;
  if (late === 0) return `Vence hoje, ${day}`;
  return late === -1 ? `Vence amanhã, ${day}` : `Vence em ${day}`;
}

// Quem entrou por e-mail e ainda não disse o nome tem o começo do e-mail.
const nameOf = (me) => (me.name === me.email.split("@")[0] ? "" : me.name.trim());

// messageFor escreve a mensagem. prices são os valores desta matéria, por data.
export function messageFor({ bill, who, prices, settings, me, today }) {
  const month = monthOf(bill.month);
  const due = shortDay(bill.due_on);
  const late = isLate(bill, today);
  const running = bill.month.slice(0, 7) === today.slice(0, 7);
  const about = `das aulas particulares de ${who} em ${month}`;
  let opening = `Olá! Segue a conta ${about}${running ? ", até hoje" : ""}.`;
  if (bill.paid) opening = `Olá! Falta uma parte do pagamento ${about}${late ? `, que venceu em ${due}` : ""}.`;
  else if (late) opening = `Olá! O pagamento ${about} venceu em ${due} e ainda não o recebi.`;
  if (late) opening += " Se já pagou, desconsidere esta mensagem.";

  const groups = new Map(); // se o valor mudou a meio do mês, uma linha para cada
  for (const day of bill.days) {
    const cents = prices.findLast((p) => p.valid_from <= day)?.cents;
    if (cents) groups.set(cents, [...(groups.get(cents) ?? []), day]);
  }
  const until = late ? "" : `, até ${due}`;
  return [
    opening,
    [...[...groups].map(([cents, days]) => `${daysText(days, ` de ${money(cents)}`)}.`),
      bill.paid ? `Total: ${money(bill.total)}. Já recebi ${money(bill.paid)}.\nFalta: ${money(owed(bill))}${until}.` : `Total: ${money(bill.total)}${until}.`].join("\n"),
    `Pix (${kindName(settings.pix_kind)}): ${settings.pix_key}, em nome de ${settings.pix_name}.`,
    `Qualquer dúvida, é só falar. ${nameOf(me).split(/\s+/)[0]}`.trim(),
  ].join("\n\n").replaceAll("\u00a0", " ");
}

// copier copia o que content der e diz se conseguiu. Sem permissão, seleciona.
function copier(props, label, content, onDone, onFail) {
  return h("button", { ...props, type: "button", onclick: async () => {
    try {
      await navigator.clipboard.writeText(content());
      onDone();
    } catch {
      onFail();
    }
  } }, label);
}

export function chargeDialog(order) {
  const { bill, who, settings, today } = order;
  const text = h("textarea", { rows: "11" });
  text.value = messageFor(order);
  const whats = h("a", { class: "button primary", target: "_blank", rel: "noopener noreferrer" }, "Abrir no WhatsApp");
  const link = () => { whats.href = `https://wa.me/?text=${encodeURIComponent(text.value)}`; };
  text.addEventListener("input", link);
  link();
  const hint = h("p", { class: "muted", role: "status" }, "O app não envia nada: você escolhe o contato no WhatsApp e confirma lá.");
  const code = h("input", { readonly: true, "aria-label": "Código Pix copia e cola" });
  code.value = brcode(settings, owed(bill));
  const codeHint = h("p", { class: "muted", role: "status" }, "Envie numa mensagem à parte, para ser fácil de copiar e colar no app do banco.");
  const byHand = (control, where) => () => {
    control.select();
    where.textContent = "Não deu para copiar. O texto está selecionado: copie à mão.";
  };
  const due = dueText(bill, today);
  const month = monthOf(bill.month);
  const el = dialog(`Cobrar ${who}`,
    h("p", { class: "muted" }, `${month[0].toUpperCase()}${month.slice(1)}, ${money(owed(bill))}, ${due[0].toLowerCase()}${due.slice(1)}`),
    field("Mensagem", text),
    h("div", { class: "data-buttons" }, whats,
      copier({ class: "button" }, "Copiar", () => text.value, () => { hint.textContent = "Mensagem copiada."; }, byHand(text, hint))),
    hint,
    h("section", { class: "pix-code", "aria-label": "Pix copia e cola" }, h("h3", {}, `Pix copia e cola, já com ${money(owed(bill))}`),
      h("div", {}, code, copier({ class: "button" }, "Copiar o código", () => code.value,
        () => { codeHint.textContent = "Código copiado. Cole-o no WhatsApp, numa mensagem à parte."; }, byHand(code, codeHint))),
      codeHint));
  el.classList.add("sheet", "charge");
}

// settingsDialog pergunta como se recebe. onSaved corre depois de o painel fechar.
export function settingsDialog({ space, settings, me, charging, onSaved }) {
  const first = !settings.pix_key;
  const kind = select(kinds, settings.pix_kind || "email");
  const key = input({ required: true, autocomplete: "off", maxlength: "100" }, settings.pix_key);
  const name = input({ required: true, autocomplete: "off", maxlength: "100" }, settings.pix_name || nameOf(me));
  const city = input({ required: true, autocomplete: "off", maxlength: "100" }, settings.pix_city);
  const day = input({ type: "number", required: true, min: "1", max: "28", inputmode: "numeric" }, settings.due_day);
  let saved = false;
  const el = formDialog("Pix e vencimento", {
    body: [
      first && h("p", { class: "muted" }, "Antes da primeira cobrança, diga como quer receber."),
      h("div", { class: "short-long" }, field("Tipo de chave", kind), field("Chave Pix", key)),
      h("div", { class: "long-short" }, field("Nome de quem recebe", name), field("Cidade", city)),
      field("Dia do vencimento", day, "Do mês seguinte ao das aulas, para todos os alunos."),
      h("p", { class: "muted" }, h("strong", {}, "No app, só você vê estes dados."), " A chave, o nome e a cidade vão na mensagem e no código Pix que enviar."),
    ],
    action: charging ? "Salvar e cobrar" : "Salvar",
    messages: { 422: "Confira a chave Pix, o nome, a cidade e o dia." },
    send: async () => {
      const pixKey = cleanKey(kind.value, key.value);
      if (!pixKey) throw new Error(`Não parece uma chave do tipo ${kindName(kind.value)}. Confira o tipo e a chave.`);
      if (!ascii(name.value) || !ascii(city.value)) throw new Error("Escreva o nome e a cidade com letras.");
      await api("PUT", `${space}/billing/settings`, { pix_kind: kind.value, pix_key: pixKey, pix_name: name.value, pix_city: city.value, due_day: Number(day.value) });
      saved = true;
    },
  });
  el.classList.add("sheet");
  el.addEventListener("close", () => saved && onSaved());
}
