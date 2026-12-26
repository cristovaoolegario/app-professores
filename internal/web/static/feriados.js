import { addDays, isoDate } from "./dates.js";

// O domingo de Páscoa, pelo cálculo de Meeus para o calendário gregoriano.
function easter(year) {
  const a = year % 19;
  const b = Math.floor(year / 100);
  const c = year % 100;
  const d = (19 * a + b - Math.floor(b / 4) - Math.floor((b - Math.floor((b + 8) / 25) + 1) / 3) + 15) % 30;
  const e = (32 + 2 * (b % 4) + 2 * Math.floor(c / 4) - d - (c % 4)) % 7;
  const m = Math.floor((a + 11 * d + 22 * e) / 451);
  const n = d + e - 7 * m + 114;
  return new Date(year, Math.floor(n / 31) - 1, (n % 31) + 1);
}

// holidays traz os feriados nacionais do Brasil. Os facultativos não são
// feriado por lei: cada escola decide.
export function holidays(year) {
  const sunday = easter(year);
  const around = (from, to = from) => ({ starts_on: isoDate(addDays(sunday, from)), ends_on: isoDate(addDays(sunday, to)) });
  const fixed = (day) => ({ starts_on: `${year}-${day}`, ends_on: `${year}-${day}` });
  return [
    { name: "Confraternização Universal", ...fixed("01-01") },
    { name: "Carnaval", optional: true, ...around(-48, -47) },
    { name: "Sexta-feira Santa", ...around(-2) },
    { name: "Tiradentes", ...fixed("04-21") },
    { name: "Dia do Trabalho", ...fixed("05-01") },
    { name: "Corpus Christi", optional: true, ...around(60) },
    { name: "Independência", ...fixed("09-07") },
    { name: "Nossa Senhora Aparecida", ...fixed("10-12") },
    { name: "Finados", ...fixed("11-02") },
    { name: "Proclamação da República", ...fixed("11-15") },
    { name: "Consciência Negra", ...fixed("11-20") },
    { name: "Natal", ...fixed("12-25") },
  ].sort((a, b) => a.starts_on.localeCompare(b.starts_on));
}
