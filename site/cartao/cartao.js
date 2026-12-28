// O cartão-resposta: onde está cada coisa, em milímetros a contar do canto de cima à
// esquerda. Quem imprime e quem lê usam este mesmo ficheiro.
export const size = { width: 180, height: 128 };
export const marker = 9; // lado das marcas dos cantos
export const corners = [[7, 7], [173, 7], [173, 121], [7, 121]]; // centros, no sentido dos ponteiros
export const radius = 2.75; // de cada círculo
export const most = 30; // questões num cartão

const [columns, rows, pitch] = [3, 10, 8];
const cell = { width: 2.9, height: 4.5, top: 26 };
const guard = [1, 0, 0, 1]; // dois quadrados em cada ponta do código, sempre iguais

// O código é o número do cartão (32 bits) e a conta que o confirma (16 bits).
function check(number) {
  let crc = 0xffff;
  for (let i = 31; i >= 0; i--) {
    const bit = (crc >>> 15) ^ ((number >>> i) & 1);
    crc = ((crc << 1) & 0xffff) ^ (bit ? 0x1021 : 0);
  }
  return crc;
}

export function encode(number) {
  const bits = (value, n) => Array.from({ length: n }, (_, i) => (value >>> (n - 1 - i)) & 1);
  return [...guard.slice(0, 2), ...bits(number, 32), ...bits(check(number), 16), ...guard.slice(2)];
}

// decode devolve o número, ou null se os quadrados não formarem um código certo.
export function decode(cells) {
  const value = (list) => list.reduce((n, bit) => ((n << 1) | bit) >>> 0, 0);
  const number = value(cells.slice(2, 34));
  return cells.length === 52 && encode(number).every((bit, i) => bit === cells[i]) ? number : null;
}

export const codeCells = Array.from({ length: 52 }, (_, i) => ({ x: (size.width - 52 * cell.width) / 2 + i * cell.width, y: cell.top, width: cell.width, height: cell.height }));

// place diz onde ficam os círculos. questions são as letras de cada questão: ["ABCDE", "VF"].
export const place = (questions) => questions.slice(0, most).map((letters, i) => {
  const [column, row] = [Math.floor(i / rows), i % rows];
  const x = 14 + column * 53;
  const y = 40 + row * pitch;
  return { column, row, x, y, options: [...letters].map((letter, j) => ({ letter, x: x + 11 + j * pitch, y })) };
});
export { columns };

const escape = (text) => String(text).replace(/[&<>"]/g, (c) => `&#${c.charCodeAt(0)};`);

// draw devolve o cartão em SVG, à medida do papel.
export function draw({ number, questions, title, hint = "Encha bem o círculo. Uma resposta em cada linha." }) {
  const rect = (x, y, width, height, fill = "#000") => `<rect x="${x.toFixed(3)}" y="${y.toFixed(3)}" width="${width.toFixed(3)}" height="${height.toFixed(3)}" fill="${fill}"/>`;
  const text = (x, y, size_, words, more = "") => `<text x="${x}" y="${y}" font-size="${size_}" ${more}>${escape(words)}</text>`;
  const m = marker;
  return `<svg xmlns="http://www.w3.org/2000/svg" width="${size.width}mm" height="${size.height}mm" viewBox="0 0 ${size.width} ${size.height}" font-family="Arial, Liberation Sans, sans-serif">
${rect(0, 0, size.width, size.height, "#fff")}
<rect x=".1" y=".1" width="${size.width - 0.2}" height="${size.height - 0.2}" fill="none" stroke="#999" stroke-width=".2" stroke-dasharray="2 2"/>
${corners.map(([x, y]) => rect(x - m / 2, y - m / 2, m, m) + rect(x - m * 5 / 14, y - m * 5 / 14, m * 5 / 7, m * 5 / 7, "#fff") + rect(x - m * 3 / 14, y - m * 3 / 14, m * 3 / 7, m * 3 / 7)).join("")}
${text(18, 9, 4.4, title, 'font-weight="700"')}${text(162, 9, 3.4, `Cartão ${number}`, 'text-anchor="end"')}
${text(18, 19, 3.4, "Nome")}<path d="M29 19.6h90M133 19.6h29" stroke="#000" stroke-width=".25"/>${text(122, 19, 3.4, "Turma")}
${encode(number).map((bit, i) => (bit ? rect(codeCells[i].x, cell.top, cell.width + 0.02, cell.height) : "")).join("")}
${place(questions).map((q, i) => text(q.x + 6, q.y + 1.3, 3.6, i + 1, 'text-anchor="end" font-weight="700"')
    + q.options.map((o) => `<circle cx="${o.x}" cy="${o.y}" r="${radius}" fill="none" stroke="#000" stroke-width=".3"/>${text(o.x, o.y + 1.1, 3, o.letter, 'text-anchor="middle" fill="#8a8a8a"')}`).join("")).join("\n")}
${text(90, 122, 3.2, hint, 'text-anchor="middle"')}
</svg>`;
}
