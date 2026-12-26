import { api } from "./api.js";
import { dataSection } from "./dados.js";
import { fill, h } from "./dom.js";
import { flush } from "./envio.js";
import { addSchool, editRules, rulesText, spaceName } from "./escolas.js";
import { forget, waiting } from "./guardado.js";
import { installSection } from "./instalar.js";
import { inviteNotices, roles } from "./invites.js";

export async function show(main, me, _setBadge, reload) {
  const status = h("p", { role: "status" });
  const save = async (event) => {
    event.preventDefault();
    const button = event.target.querySelector("button");
    button.disabled = true;
    status.textContent = "";
    try {
      await api("PATCH", "/me", { name: event.target.elements.name.value });
      await reload();
      main.querySelector("[role=status]").textContent = "Nome salvo.";
    } catch (e) {
      status.textContent = e.message;
      button.disabled = false;
    }
  };
  // Ao sair, o que está guardado no aparelho apaga-se. Primeiro envia o que falta.
  const exit = h("p", { class: "alert", role: "alert" });
  let sure = false;
  const leave = async (event) => {
    event.preventDefault();
    const button = event.target.querySelector("button");
    button.disabled = true;
    exit.textContent = "";
    if (!sure) await flush();
    const left = waiting().length;
    if (left && !sure) {
      sure = true;
      exit.textContent = `${left === 1 ? "Há 1 chamada" : `Há ${left} chamadas`} por enviar. Se sair agora, perde-se.`;
      button.textContent = "Sair mesmo assim";
    } else {
      try {
        if (!(await fetch("/auth/logout", { method: "POST" })).ok) throw new Error();
        await forget();
        location.replace("/entrar");
        return;
      } catch {
        exit.textContent = "Para sair é preciso internet.";
      }
    }
    button.disabled = false;
  };
  // As particulares no fim, depois das escolas. Só o admin muda as regras.
  const spaces = [...me.workspaces].sort((a, b) => (a.kind === "personal") - (b.kind === "personal") || a.name.localeCompare(b.name, "pt-BR"));
  const settings = await Promise.all(spaces.map((w) => api("GET", `/workspaces/${w.id}`)));
  const row = (w, i) => h("li", {}, h("div", { class: "person-row" },
    h("span", { class: "what" }, h("strong", {}, spaceName(w)), h("small", {}, w.kind === "school" ? `${roles[w.role]}. ${rulesText(settings[i])}` : rulesText(settings[i]))),
    h("span", { class: "data-buttons" }, w.kind === "school" && h("a", { class: "button", href: `/espacos/${w.id}/equipe`, "aria-label": `Equipe: ${w.name}` }, "Equipe"),
      w.role === "admin" && h("button", { class: "button", type: "button", "aria-label": `Mudar regras: ${spaceName(w)}`,
      onclick: () => editRules({ workspace: w, settings: settings[i], onSaved: reload }) }, "Regras"))));
  fill(main, h("div", { class: "page" },
    h("h1", {}, "Ajustes"),
    inviteNotices(me.invites),
    h("form", { onsubmit: save },
      h("label", { for: "name" }, "O seu nome"),
      h("input", { id: "name", name: "name", value: me.name, required: true, maxlength: 100, autocomplete: "name" }),
      h("button", { class: "button primary" }, "Salvar"), status),
    h("p", {}, "Entrou como ", h("strong", {}, me.email), "."),
    h("section", { class: "spaces", "aria-label": "Escolas e regras" }, h("h2", {}, "Escolas e regras"),
      h("ul", { class: "people" }, spaces.map(row)),
      h("button", { class: "button", type: "button", onclick: () => addSchool(reload) }, "Adicionar escola")),
    installSection(),
    dataSection(me),
    h("form", { method: "post", action: "/auth/logout", onsubmit: leave }, h("button", { class: "button" }, "Sair"), exit)));
}
