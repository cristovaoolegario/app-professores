import { api } from "./api.js";
import { h } from "./dom.js";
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
  const schools = me.workspaces.filter((w) => w.kind === "school");
  main.replaceChildren(h("div", { class: "page" },
    h("h1", {}, "Ajustes"),
    inviteNotices(me.invites),
    h("form", { onsubmit: save },
      h("label", { for: "name" }, "O seu nome"),
      h("input", { id: "name", name: "name", value: me.name, required: true, maxlength: 100, autocomplete: "name" }),
      h("button", { class: "button primary" }, "Salvar"), status),
    h("p", {}, "Entrou como ", h("strong", {}, me.email), "."),
    schools.length > 0 && h("section", {}, h("h2", {}, "Escolas"),
      h("ul", {}, schools.map((w) => h("li", {}, `${w.name}: ${roles[w.role].toLowerCase()}`)))),
    installSection(),
    h("form", { method: "post", action: "/auth/logout" }, h("button", { class: "button" }, "Sair"))));
}
