// Transforma um .ico em um .syso (objeto COFF amd64 só com .rsrc), que o "go build" embute no .exe.
// Uso: node gerar-icone.js entrada.ico saida_windows_amd64.syso
const fs = require('fs');
const [, , entrada, saida] = process.argv;
const ico = fs.readFileSync(entrada);
if (ico.readUInt16LE(0) !== 0 || ico.readUInt16LE(2) !== 1) throw new Error('não é um .ico');
const n = ico.readUInt16LE(4), imgs = [], grupo = Buffer.alloc(6 + 14 * n);
ico.copy(grupo, 0, 0, 6);
for (let i = 0; i < n; i++) {
  const e = 6 + 16 * i, tam = ico.readUInt32LE(e + 8), off = ico.readUInt32LE(e + 12);
  if (off + tam > ico.length) throw new Error('.ico truncado');
  imgs.push(ico.subarray(off, off + tam));
  ico.copy(grupo, 6 + 14 * i, e, e + 12);
  grupo.writeUInt16LE(i + 1, 6 + 14 * i + 12);
  console.log(`${ico[e] || 256}x${ico[e + 1] || 256}, ${tam} bytes`);
}
// Árvore de recursos: tipo, id, idioma (3 = ICON, 14 = GROUP_ICON).
const tipos = [[3, imgs.map((d, i) => [i + 1, d])], [14, [[1, grupo]]]];
const total = n + 1, dir = k => 16 + 8 * k, al = x => (x + 7) & ~7;
let pos = dir(2); const posTipo = tipos.map(([, l]) => { const p = pos; pos += dir(l.length); return p; });
const posLang = pos; pos += dir(1) * total;
const posEnt = pos; pos = al(pos + 16 * total);
const blocos = []; for (const [, l] of tipos) for (const [, d] of l) { blocos.push([pos, d]); pos = al(pos + d.length); }
const r = Buffer.alloc(pos);
const poeDir = (p, itens) => { r.writeUInt16LE(itens.length, p + 14); itens.forEach(([id, v], i) => { r.writeUInt32LE(id, p + 16 + 8 * i); r.writeUInt32LE(v >>> 0, p + 20 + 8 * i); }); };
const SUB = 0x80000000;
poeDir(0, tipos.map(([t], i) => [t, SUB + posTipo[i]]));
let k = 0;
tipos.forEach(([, l], i) => poeDir(posTipo[i], l.map(([id]) => {
  const pl = posLang + dir(1) * k, pe = posEnt + 16 * k, [pd, d] = blocos[k++];
  poeDir(pl, [[1033, pe]]); r.writeUInt32LE(pd, pe); r.writeUInt32LE(d.length, pe + 4); d.copy(r, pd);
  return [id, SUB + pl];
})));
const reloc = Buffer.alloc(10 * total);
for (let i = 0; i < total; i++) { reloc.writeUInt32LE(posEnt + 16 * i, 10 * i); reloc.writeUInt16LE(3, 10 * i + 8); } // ADDR32NB
const cab = Buffer.alloc(60), fimR = 60 + r.length;
cab.writeUInt16LE(0x8664, 0); cab.writeUInt16LE(1, 2); cab.writeUInt32LE(fimR + reloc.length, 8); cab.writeUInt32LE(1, 12);
cab.write('.rsrc', 20); cab.writeUInt32LE(r.length, 36); cab.writeUInt32LE(60, 40); cab.writeUInt32LE(fimR, 44);
cab.writeUInt16LE(total, 52); cab.writeUInt32LE(0x40000040, 56);
const sim = Buffer.alloc(22); sim.write('.rsrc', 0); sim.writeUInt16LE(1, 12); sim[16] = 3; sim.writeUInt32LE(4, 18);
fs.writeFileSync(saida, Buffer.concat([cab, r, reloc, sim]));
