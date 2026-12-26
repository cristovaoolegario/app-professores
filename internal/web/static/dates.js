// Datas e horas do horário são as do relógio do aparelho, sem fuso.
const pad = (n) => String(n).padStart(2, "0");

export const isoDate = (d) => `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}`;

export const addDays = (d, n) => new Date(d.getFullYear(), d.getMonth(), d.getDate() + n);

export const parse = (iso) => {
  const [y, m, d] = iso.split("-").map(Number);
  return new Date(y, m - 1, d);
};

const capital = (s) => s[0].toUpperCase() + s.slice(1);

// "2027-06-08" → "Terça, 8 de junho"
export function longDay(iso) {
  const text = new Intl.DateTimeFormat("pt-BR", { weekday: "long", day: "numeric", month: "long" }).format(parse(iso));
  return capital(text.replace("-feira", ""));
}

export function weekday(iso) {
  return new Intl.DateTimeFormat("pt-BR", { weekday: "long" }).format(parse(iso)).replace("-feira", "");
}

export const shortDay = (iso) => `${iso.slice(8, 10)}/${iso.slice(5, 7)}`;

// "07:30:00" → "7:30"
export const hour = (time) => time.slice(0, 5).replace(/^0/, "");

export const minutes = (time) => Number(time.slice(0, 2)) * 60 + Number(time.slice(3, 5));

export const nowMinutes = (d) => d.getHours() * 60 + d.getMinutes();

export function greeting(d) {
  if (d.getHours() < 12) return "Bom dia";
  return d.getHours() < 18 ? "Boa tarde" : "Boa noite";
}
