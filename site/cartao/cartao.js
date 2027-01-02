// O cartão-resposta: onde está cada coisa, em milímetros a contar do canto de cima à
// esquerda. Quem imprime e quem lê usam este mesmo ficheiro.
export const marker = 9; // lado das marcas dos cantos
export const radius = 2.75; // de cada círculo
export const font = 'font-family="Arial, Liberation Sans, sans-serif"';
export const most = 30; // questões num cartão

const pitch = 8;
export const cell = { width: 2.9, height: 4.5 }; // cada quadrado do código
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

// form faz um formato: codeTops são as linhas do código, first a primeira questão.
function form(name, width, height, { codeTops, rows, first, write }) {
  const each = 52 / codeTops.length;
  return {
    name,
    size: { width, height },
    corners: [[7, 7], [width - 7, 7], [width - 7, height - 7], [7, height - 7]], // centros, no sentido dos ponteiros
    codeCells: Array.from({ length: 52 }, (_, i) => ({ x: (width - each * cell.width) / 2 + (i % each) * cell.width, y: codeTops[Math.floor(i / each)], ...cell })),
    // place diz onde ficam os círculos. questions são as letras de cada questão: ["ABCDE", "VF"].
    place: (questions) => questions.slice(0, most).map((letters, i) => {
      const [column, row] = [Math.floor(i / rows), i % rows];
      const x = first.x + column * 53;
      const y = first.y + row * pitch;
      return { column, row, x, y, options: [...letters].map((letter, j) => ({ letter, x: x + 11 + j * pitch, y })) };
    }),
    write,
  };
}

// Em pé, o código não cabe numa linha: vai em duas, com os quadrados do mesmo tamanho.
export const forms = {
  tall: form("Em pé", 128, 180, { codeTops: [25, 33], rows: 15, first: { x: 13, y: 48 }, write: { left: 16, right: 112, name: [27, 78], group: [82, 93] } }),
  wide: form("Deitado", 180, 128, { codeTops: [26], rows: 10, first: { x: 14, y: 40 }, write: { left: 18, right: 162, name: [29, 119], group: [122, 133] } }),
};

const escape = (text) => String(text).replace(/[&<>"]/g, (c) => `&#${c.charCodeAt(0)};`);

// As peças do desenho, em SVG. São as mesmas no cartão e na prova.
export const rect = (x, y, width, height, fill = "#000") => `<rect x="${x.toFixed(3)}" y="${y.toFixed(3)}" width="${width.toFixed(3)}" height="${height.toFixed(3)}" fill="${fill}"/>`;
export const text = (x, y, size, words, more = "") => `<text x="${x}" y="${y}" font-size="${size}" ${more}>${escape(words)}</text>`;
export const corner = ([x, y], m = marker) => rect(x - m / 2, y - m / 2, m, m) + rect(x - m * 5 / 14, y - m * 5 / 14, m * 5 / 7, m * 5 / 7, "#fff") + rect(x - m * 3 / 14, y - m * 3 / 14, m * 3 / 7, m * 3 / 7);
export const strip = (number, cells) => encode(number).map((bit, i) => (bit ? rect(cells[i].x, cells[i].y, cell.width + 0.02, cell.height) : "")).join("");
export const ring = ({ x, y, letter }) => `<circle cx="${x}" cy="${y}" r="${radius}" fill="#fff" stroke="#000" stroke-width=".3"/>${text(x, y + (letter.length > 1 ? 0.9 : 1.1), letter.length > 1 ? 2.5 : 3, letter, 'text-anchor="middle" fill="#8a8a8a"')}`;

// draw devolve o cartão em SVG, à medida do papel.
export function draw({ form: { size, corners, codeCells, place, write }, number, questions, title, hint = "Encha bem o círculo. Uma resposta em cada linha." }) {
  return `<svg xmlns="http://www.w3.org/2000/svg" width="${size.width}mm" height="${size.height}mm" viewBox="0 0 ${size.width} ${size.height}" ${font}>
${rect(0, 0, size.width, size.height, "#fff")}
<rect x=".1" y=".1" width="${size.width - 0.2}" height="${size.height - 0.2}" fill="none" stroke="#999" stroke-width=".2" stroke-dasharray="2 2"/>
${corners.map((c) => corner(c)).join("")}
${text(write.left, 9, 4.4, title, 'font-weight="700"')}${text(write.right, 9, 3.4, `Cartão ${number}`, 'text-anchor="end"')}
${text(write.left, 19, 3.4, "Nome")}<path d="M${write.name[0]} 19.6H${write.name[1]}M${write.group[1]} 19.6H${write.right}" stroke="#000" stroke-width=".25"/>${text(write.group[0], 19, 3.4, "Turma")}
${strip(number, codeCells)}
${place(questions).map((q, i) => text(q.x + 6, q.y + 1.3, 3.6, i + 1, 'text-anchor="end" font-weight="700"')
    + q.options.map(ring).join("")).join("\n")}
${text(size.width / 2, size.height - 6, 3.2, hint, 'text-anchor="middle"')}
</svg>`;
}
