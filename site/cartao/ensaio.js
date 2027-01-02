// Os cartões do ensaio. O que se tem de marcar em cada um sai do número dele: assim
// a medição sabe a resposta certa sem ninguém a escrever.
export const questions = [...Array(10).fill("ABCDE"), ...Array(10).fill("ABCD"), ...Array(10).fill("VF")];
export const total = 40; // cartões diferentes

export const ways = ["Caneta azul, círculo cheio", "Caneta preta, círculo cheio", "Lápis, círculo cheio", "Caneta, com um X", "Lápis, a marcar de leve"];

export function dice(seed) {
  let s = (seed * 7919 + 13) % 2147483647;
  return () => {
    s = (s * 48271) % 2147483647;
    return s / 2147483647;
  };
}

// truth diz o que está pedido no cartão: por questão, as letras a marcar, e a que se apaga.
export function truth(number) {
  const random = dice(number);
  for (let i = 0; i < 5; i++) random();
  const pick = (letters) => letters[Math.floor(random() * letters.length)];
  const list = questions.map((letters) => ({ marks: pick(letters) }));
  const special = [];
  while (special.length < 5) {
    const q = Math.floor(random() * questions.length);
    if (!special.includes(q)) special.push(q);
  }
  const other = (q) => pick([...questions[q]].filter((l) => l !== list[q].marks));
  list[special[0]].marks = "";
  list[special[1]].marks = "";
  list[special[2]].marks = [list[special[2]].marks, other(special[2])].sort((a, b) => questions[special[2]].indexOf(a) - questions[special[2]].indexOf(b)).join("");
  list[special[3]].erased = other(special[3]);
  list[special[4]].erased = other(special[4]);
  return { way: ways[(number - 1) % ways.length], list };
}

// find diz ao leitor onde está tudo num cartão do ensaio.
export const find = (number, form) => (form.place && number >= 1 && number <= total ? { corners: form.corners, groups: form.place(questions) } : null);

// check conta o que o leitor disse contra o que estava pedido. Um erro é dizer
// com certeza uma coisa que não é; uma dúvida fica para o professor. Nas questões em
// que se mandou apagar ou riscar, perguntar é o que se espera: contam à parte.
export function check(list, answers) {
  const out = { right: 0, doubt: 0, fixed: 0, wrong: [] };
  answers.forEach((a, i) => {
    const many = list[i].erased && a.state === "many" && a.marks.includes(list[i].marks);
    if (a.state === "doubt" || many) out[list[i].erased ? "fixed" : "doubt"]++;
    else if (a.marks === list[i].marks) out.right++;
    else out.wrong.push({ question: list[i].label ?? i + 1, asked: list[i].marks, read: a.marks });
  });
  return out;
}

export const compare = (card) => check(truth(card.number).list, card.answers);
