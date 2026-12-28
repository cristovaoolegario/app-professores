// A chave Pix e o código "copia e cola", no formato do Banco Central (BR Code).

export const kinds = [["email", "E-mail"], ["phone", "Celular"], ["cpf", "CPF"], ["cnpj", "CNPJ"], ["random", "Chave aleatória"]];
export const kindName = (kind) => {
  const name = kinds.find(([k]) => k === kind)?.[1] ?? "";
  return /^C[PN]/.test(name) ? name : name.toLowerCase();
};

// O CPF e o CNPJ acabam em dois dígitos que se calculam dos anteriores. O CNPJ
// pode ter letras, que valem o código delas menos 48. top é o peso mais alto.
function checks(id, top) {
  const digit = (body) => {
    const sum = [...body].reverse().reduce((n, c, i) => n + (c.charCodeAt(0) - 48) * (2 + (i % (top - 1))), 0);
    return sum % 11 < 2 ? 0 : 11 - (sum % 11);
  };
  const body = id.slice(0, -2);
  const first = digit(body);
  return !/^(.)\1*$/.test(id) && id.endsWith(`${first}${digit(body + first)}`);
}

// cleanKey devolve a chave como o Pix a quer, ou "" se não puder ser desse tipo.
export function cleanKey(kind, text) {
  const key = text.trim();
  const digits = key.replace(/\D/g, "");
  if (kind === "email") return /^[a-z0-9.!#$%&'*+/=?^_`{|}~-]+@[a-z0-9-]+(\.[a-z0-9-]+)+$/i.test(key) && key.length <= 77 ? key.toLowerCase() : "";
  if (kind === "phone") {
    const local = digits.length > 11 ? digits.replace(/^55/, "") : digits;
    return /^[1-9]\d{9,10}$/.test(local) ? `+55${local}` : "";
  }
  if (kind === "cpf") return /^[\d.\-\s]+$/.test(key) && digits.length === 11 && checks(digits, 11) ? digits : "";
  if (kind === "cnpj") {
    const id = key.replace(/[.\-/\s]/g, "").toUpperCase();
    return /^[0-9A-Z]{12}\d{2}$/.test(id) && checks(id, 9) ? id : "";
  }
  return /^[0-9a-f]{8}(-[0-9a-f]{4}){3}-[0-9a-f]{12}$/i.test(key) ? key.toLowerCase() : "";
}

// ascii tira os acentos e o que não cabe no código.
export const ascii = (text) => text.normalize("NFD").replace(/[^ -~]/g, "").trim().toUpperCase();

const tag = (id, value) => id + String(value.length).padStart(2, "0") + value;

// brcode junta os campos e, no fim, o CRC de tudo o que vem antes.
export function brcode({ pix_key: key, pix_name: name, pix_city: city }, cents) {
  const text = tag("00", "01") + tag("26", tag("00", "br.gov.bcb.pix") + tag("01", key)) + tag("52", "0000") + tag("53", "986")
    + tag("54", (cents / 100).toFixed(2)) + tag("58", "BR") + tag("59", ascii(name).slice(0, 25).trim()) + tag("60", ascii(city).slice(0, 15).trim())
    + tag("62", tag("05", "***")) + "6304";
  let crc = 0xffff;
  for (const c of text) {
    crc ^= c.charCodeAt(0) << 8;
    for (let i = 0; i < 8; i++) crc = (crc & 0x8000 ? (crc << 1) ^ 0x1021 : crc << 1) & 0xffff;
  }
  return text + crc.toString(16).toUpperCase().padStart(4, "0");
}
