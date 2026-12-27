// Lê um CSV com a lista de alunos. Tudo no navegador: o arquivo, que pode trazer
// outros dados, nunca vai para o servidor; só os nomes que a pessoa confirmar.

const largest = 1 << 20;

// decode devolve o texto do arquivo. O Excel em português grava muitas vezes em
// Windows-1252, onde UTF-8 daria erro nos acentos.
function decode(bytes) {
  if (bytes[0] === 0xff && bytes[1] === 0xfe) return new TextDecoder("utf-16le").decode(bytes);
  try {
    return new TextDecoder("utf-8", { fatal: true }).decode(bytes);
  } catch {
    return new TextDecoder("windows-1252").decode(bytes);
  }
}

// cells separa o texto em linhas e colunas. Entre aspas pode haver separadores,
// quebras de linha e aspas repetidas.
function cells(text, separator) {
  const rows = [[""]];
  let quoted = false;
  for (let i = 0; i < text.length; i++) {
    const c = text[i];
    const row = rows.at(-1);
    if (quoted) {
      if (c !== '"') row[row.length - 1] += c;
      else if (text[i + 1] === '"') row[row.length - 1] += text[++i];
      else quoted = false;
    } else if (c === '"' && !row.at(-1).trim()) {
      row[row.length - 1] = "";
      quoted = true;
    } else if (c === separator) row.push("");
    else if (c === "\n") rows.push([""]);
    else if (c !== "\r") row[row.length - 1] += c;
  }
  return rows.map((r) => r.map((x) => x.replace(/\s+/g, " ").trim())).filter((r) => r.some(Boolean));
}

// O separador certo é o que dá mais linhas com o mesmo número de colunas, e mais do que uma.
function split(text) {
  const declared = text.match(/^sep=(.)\r?\n/i); // o Excel escreve isto às vezes
  if (declared) return cells(text.slice(declared[0].length), declared[1]);
  let best = { score: 0 };
  for (const separator of [";", "\t", ","]) {
    const rows = cells(text, separator);
    const count = new Map();
    for (const r of rows) if (r.length > 1) count.set(r.length, (count.get(r.length) ?? 0) + 1);
    const score = Math.max(0, ...count.values());
    if (score > best.score) best = { score, rows };
  }
  return best.rows ?? cells(text); // uma só coluna
}

const simple = (text) => text.normalize("NFD").replace(/\p{M}/gu, "").toLowerCase();

// title diz quanto um título parece ser o da coluna dos nomes; 0 = não é.
function title(text) {
  const t = simple(text).replace(/[^a-z ]/g, " ").replace(/\s+/g, " ").trim();
  if (/^nome( completo)?( do| da| dos| das)?( \(?a\)?)? ?(aluno|aluna|alunos|estudante|estudantes)( a)?$/.test(t)) return 3;
  if (/^(nome|nomes|nome completo)$/.test(t)) return 2;
  return /^(aluno|aluna|alunos|estudante|estudantes)( a| as)?$/.test(t) ? 1 : 0;
}

// people conta as células que parecem nomes de pessoas: duas palavras, sem algarismos.
const people = (rows, i) => rows.filter((r) => /^\D+ \D+$/.test(r[i] ?? "") && !/[@/]/.test(r[i])).length;

// readTable devolve as colunas do texto e qual parece ser a dos nomes. As linhas
// antes dos títulos, como o nome da escola, não contam.
export function readTable(text) {
  const all = split(text.replace(/^\uFEFF/, ""));
  const head = all.slice(0, 20).findIndex((r) => r.some(title));
  const rows = all.slice(head + 1);
  const width = Math.max(0, ...rows.map((r) => r.length));
  const columns = Array.from({ length: width }, (_, i) => ({
    title: (head >= 0 && all[head][i]) || `Coluna ${i + 1}`,
    values: rows.map((r) => r[i] ?? "").filter(Boolean),
    score: head >= 0 ? title(all[head][i] ?? "") : people(rows, i),
  })).filter((c) => c.values.length);
  const best = columns.reduce((b, c, i) => (c.score > (columns[b]?.score ?? -1) ? i : b), 0);
  return { columns, best };
}

export async function readFile(file) {
  if (file.size > largest) throw new Error("O arquivo é grande demais para uma lista de alunos.");
  const bytes = new Uint8Array(await file.arrayBuffer());
  // xlsx e ods são zip; o xls antigo começa por D0 CF.
  if ((bytes[0] === 0x50 && bytes[1] === 0x4b) || (bytes[0] === 0xd0 && bytes[1] === 0xcf)) {
    throw new Error("Este arquivo não é CSV. Na planilha, use Salvar como e escolha CSV, ou copie a coluna dos nomes e cole aqui.");
  }
  const table = readTable(decode(bytes));
  if (!table.columns.length) throw new Error("O arquivo não tem nenhum nome.");
  return table;
}

export const sameName = (a, b) => simple(a) === simple(b);
