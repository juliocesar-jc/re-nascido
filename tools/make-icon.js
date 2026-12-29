// Makes the .syso (an amd64 COFF object with only .rsrc) that "go build" puts in the .exe: the icon, the information
// of the file (name, version and description, what Windows shows in Properties > Details) and the manifest.
// Use: node make-icon.js in.ico out_windows_amd64.syso [version, like 1.0.0.6]
const fs = require('fs');
const [, , entrada, saida, versao = '1.0.0.0'] = process.argv;
const ico = fs.readFileSync(entrada);
if (ico.readUInt16LE(0) !== 0 || ico.readUInt16LE(2) !== 1) throw new Error('not an .ico');
const n = ico.readUInt16LE(4), imgs = [], grupo = Buffer.alloc(6 + 14 * n);
ico.copy(grupo, 0, 0, 6);
for (let i = 0; i < n; i++) {
  const e = 6 + 16 * i, tam = ico.readUInt32LE(e + 8), off = ico.readUInt32LE(e + 12);
  if (off + tam > ico.length) throw new Error('cut .ico');
  imgs.push(ico.subarray(off, off + tam));
  ico.copy(grupo, 6 + 14 * i, e, e + 12);
  grupo.writeUInt16LE(i + 1, 6 + 14 * i + 12);
  console.log(`${ico[e] || 256}x${ico[e + 1] || 256}, ${tam} bytes`);
}

// The file's information (VS_VERSIONINFO). Each block: size, size of the value, type (1 = text), name, value, children.
const v = versao.split('.').map(Number);
if (v.length !== 4 || v.some(x => !(x >= 0 && x < 65536))) throw new Error('invalid version: ' + versao);
const u16 = s => Buffer.from(s + '\0', 'utf16le'), pad = b => Buffer.concat([b, Buffer.alloc((4 - b.length % 4) % 4)]);
const bloco = (nome, valor, texto, filhos = []) => {
  const partes = [pad(Buffer.concat([Buffer.alloc(6), u16(nome)]))];
  if (filhos.length) partes.push(pad(valor), ...filhos.map((f, i) => i < filhos.length - 1 ? pad(f) : f)); else partes.push(valor);
  const r = Buffer.concat(partes);
  r.writeUInt16LE(r.length, 0); r.writeUInt16LE(texto ? valor.length / 2 : valor.length, 2); r.writeUInt16LE(texto ? 1 : 0, 4);
  return r;
};
const fixo = Buffer.alloc(52);
fixo.writeUInt32LE(0xfeef04bd, 0); fixo.writeUInt32LE(0x10000, 4);
for (const o of [8, 16]) { fixo.writeUInt32LE((v[0] << 16) | v[1], o); fixo.writeUInt32LE((v[2] << 16) | v[3], o + 4); }
fixo.writeUInt32LE(0x3f, 24); fixo.writeUInt32LE(0x40004, 32); fixo.writeUInt32LE(1, 36); // Windows, application
const textos = {
  CompanyName: 'RE:NASCIDO', ProductName: 'RE:NASCIDO', FileDescription: 'RE:NASCIDO',
  FileVersion: versao, ProductVersion: versao, InternalName: 'RE-NASCIDO', OriginalFilename: 'RE-NASCIDO.exe',
  LegalCopyright: 'MIT licence. Open source at github.com/juliocesar-jc/re-nascido',
};
const tabela = bloco('041604b0', Buffer.alloc(0), true, Object.entries(textos).map(([k, t]) => bloco(k, u16(t), true)));
const traducao = Buffer.alloc(4); traducao.writeUInt16LE(0x0416, 0); traducao.writeUInt16LE(0x04b0, 2); // Portuguese, Unicode
const info = bloco('VS_VERSION_INFO', fixo, false, [
  bloco('StringFileInfo', Buffer.alloc(0), true, [tabela]),
  bloco('VarFileInfo', Buffer.alloc(0), true, [bloco('Translation', traducao, false)]),
]);

// Manifest: tells Windows that the program runs as whoever opened it, without asking for administrator.
const manifesto = Buffer.from(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<assembly xmlns="urn:schemas-microsoft-com:asm.v1" manifestVersion="1.0">
  <assemblyIdentity type="win32" name="RE-NASCIDO" version="${versao}" processorArchitecture="amd64"/>
  <description>RE:NASCIDO</description>
  <trustInfo xmlns="urn:schemas-microsoft-com:asm.v3">
    <security><requestedPrivileges><requestedExecutionLevel level="asInvoker" uiAccess="false"/></requestedPrivileges></security>
  </trustInfo>
</assembly>
`);

// Tree of resources: type, id, language (3 = ICON, 14 = GROUP_ICON, 16 = VERSION, 24 = MANIFEST), in order of type.
const tipos = [[3, imgs.map((d, i) => [i + 1, d])], [14, [[1, grupo]]], [16, [[1, info]]], [24, [[1, manifesto]]]];
const total = tipos.reduce((s, [, l]) => s + l.length, 0), dir = k => 16 + 8 * k, al = x => (x + 7) & ~7;
let pos = dir(tipos.length); const posTipo = tipos.map(([, l]) => { const p = pos; pos += dir(l.length); return p; });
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
