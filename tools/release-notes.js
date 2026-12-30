// Writes the notes of a release: Portuguese first, English inside a block that opens with a click.
// The Portuguese comes from the "Nota:" line at the end of each commit; the English, from CHANGELOG.md.
// Use: node tools/release-notes.js <version> <commits, like v1.0.1..HEAD> [changelog file]
const { execFileSync } = require('node:child_process');
const fs = require('node:fs');

const [, , version, range, changelog = 'CHANGELOG.md'] = process.argv;
if (!/^\d+\.\d+\.\d+$/.test(version || '') || !range || range.startsWith('-')) {
  console.error('Use: node tools/release-notes.js 1.0.2 v1.0.1..HEAD [CHANGELOG.md]');
  process.exit(2);
}

const sections = { feat: 'Adicionado', perf: 'Alterado', revert: 'Alterado', fix: 'Corrigido' };
const log = execFileSync('git', ['log', '--reverse', '--no-merges',
  '--format=%s%x1f%(trailers:key=Nota,valueonly,unfold,separator=%x1e)%x1d', range], { encoding: 'utf8' });

const items = { Adicionado: [], Alterado: [], Corrigido: [] };
let missing = 0;
for (const commit of log.split('\x1d')) {
  const [subject, notes = ''] = commit.trim().split('\x1f');
  const m = /^(\w+)(?:\([^)]*\))?!?: (.+)$/.exec(subject);
  if (!m) continue;
  const said = notes.split('\x1e').map(n => n.trim()).filter(Boolean);
  const section = sections[m[1]];
  if (said.length) items[section || 'Alterado'].push(...said);
  else if (section) { items[section].push(`${m[2]} (em inglês)`); missing++; }
}
const portuguese = Object.entries(items).filter(([, l]) => l.length)
  .map(([title, l]) => `### ${title}\n${l.map(i => `- ${i}`).join('\n')}`).join('\n\n');

// The part of the changelog about this version, without its title.
const lines = fs.readFileSync(changelog, 'utf8').split('\n');
const isTitle = l => /^##? \[?\d/.test(l);
const from = lines.findIndex(l => isTitle(l) && l.replace(/^#+ \[?/, '').split(/[\]\s(]/)[0] === version);
if (from < 0) { console.error(`${changelog} says nothing about ${version}`); process.exit(1); }
const rest = lines.slice(from + 1);
const to = rest.findIndex(isTitle);
const english = rest.slice(0, to < 0 ? undefined : to).join('\n').trim();

if (missing) console.error(`${missing} change(s) without a "Nota:" line: they are in English in the Portuguese part`);
process.stdout.write(`${portuguese || 'Ajustes internos.'}

---

**Como instalar:** baixe o \`RE-NASCIDO.exe\` abaixo e abra. Se o Windows mostrar "O Windows protegeu o computador", clique em **Mais informações** e depois em **Executar assim mesmo**. O aviso aparece porque o arquivo não tem assinatura digital.

**Já usa uma versão anterior?** O programa oferece a ${version} sozinho.

Resident Evil e Re:Verse são marcas da Capcom. Este é um projeto de fã não oficial, sem ligação com a Capcom nem apoio dela. O jogo não vem aqui: você precisa ter o seu.

<details>
<summary><b>In English</b></summary>

${english}

---

**How to install:** download \`RE-NASCIDO.exe\` below and open it. If Windows shows "Windows protected your PC", click **More info** and then **Run anyway**. The notice appears because the file is not digitally signed.

**Already on an earlier version?** The program offers ${version} by itself.

Resident Evil and Re:Verse are trademarks of Capcom. This is an unofficial fan project, not affiliated with or endorsed by Capcom. The game is not included: you need to have your own.

</details>
`);
