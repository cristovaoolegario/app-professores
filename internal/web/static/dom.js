// h cria um elemento. Os textos entram sempre como texto, nunca como HTML.
export function h(tag, props, ...children) {
  const el = document.createElement(tag);
  for (const [name, value] of Object.entries(props ?? {})) {
    if (value === undefined || value === null || value === false) continue;
    if (name.startsWith("on")) el.addEventListener(name.slice(2), value);
    else if (name === "background") el.style.background = value; // a CSP recusa style="…"
    else if (name === "tint") el.style.setProperty("--tint", value);
    else if (name === "css") for (const [property, v] of Object.entries(value)) el.style.setProperty(property, v);
    else el.setAttribute(name, value === true ? "" : value);
  }
  return fill(el, ...children);
}

// fill troca o conteúdo de um elemento. Ignora o que não é para mostrar, como `teste && h(…)`.
export function fill(el, ...children) {
  el.replaceChildren(...children.flat(Infinity).filter((c) => c !== undefined && c !== null && c !== false));
  return el;
}

// Uma cor por turma. A ordem dos IDs não muda, por isso a turma mantém a cor.
const palette = ["#c9d7ff", "#b9e6da", "#efc8e4", "#ffd9a3", "#d9cdf7", "#cfe3a6", "#f7c9bf", "#bfe3f2"];

export function classColors(courses) {
  const ids = [...new Set(courses.map((c) => c.class_id))].sort();
  return new Map(ids.map((id, i) => [id, palette[i % palette.length]]));
}

export function tile(name, color) {
  return h("span", { class: name.length > 5 ? "tile long" : "tile", background: color ?? palette[0] }, name);
}

export function initials(name) {
  const words = name.trim().split(/\s+/);
  const letters = words.length > 1 ? [words[0], words.at(-1)] : words;
  return letters.map((w) => [...w][0] ?? "").join("").toUpperCase();
}
