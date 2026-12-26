// Troca textos do jogo em inglês (1) e português (10). Os outros idiomas ficam como estão.
const V=t=>`<COLOR E0263C>${t}</COLOR>`;
const FRASES=[ // entram no fim das dicas de carregamento; uma linha cada, porque o jogo só tem lugar para 4 linhas acima de "Mudar Dica"
['Thanks for playing RE:NASCIDO!','Obrigado por jogar o RE:NASCIDO!'],
['RE:NASCIDO brought RE:VERSE back.','O RE:NASCIDO trouxe o RE:VERSE de volta.'],
['Good to have you here. Welcome to RE:NASCIDO.','Que bom ter você aqui. Boas-vindas ao RE:NASCIDO.'],
['RE:NASCIDO lives because you keep playing.','O RE:NASCIDO vive porque você continua jogando.'],
['A fan project, not an official product.','Projeto de fã, não é um produto oficial.']];
const TROCAS={
'b42d2493_e7d62d36':{Msg_Loading_Animation:['Reviving...','Renascendo...']},
'89b5d3c7_26ba56da':{Msg_Lobby_Exit_Dialog:[V('Thanks for playing RE:NASCIDO!')+'\r\nQuit the game?',V('Obrigado por jogar o RE:NASCIDO!')+'\r\nSair do jogo?']},
'81142d64_b0b7835':{Msg_UpdateInfo_Title:['Welcome to RE:NASCIDO','Boas-vindas ao RE:NASCIDO']},
'5eea254_b7c2f2d6':Object.fromEntries(['Msg_UpdateInfo_TU3','Msg_UpdateInfo_TU3_A'].map(k=>[k,[
'The game is back, on a server made by fans.\r\nPlay with friends or against bots.\r\nThank you for playing!',
'O jogo voltou, num servidor feito por fãs.\r\nJogue com amigos ou contra bots.\r\nObrigado por jogar!']]))};
const K=[0xCF,0xCE,0xFB,0xF8,0xEC,0x0A,0x33,0x66,0x93,0xA9,0x1D,0x93,0x50,0x39,0x5F,0x09];
const abrir=r=>{const b=Buffer.from(r),D=Number(b.readBigUInt64LE(32));let p=0;for(let i=D;i<b.length;i++){const c=b[i];b[i]=c^p^K[(i-D)&15];p=c}return{b,D}};
const fechar=(b,D)=>{let p=0;for(let i=D;i<b.length;i++){p=b[i]^p^K[(i-D)&15];b[i]=p}return b};
const texto=(b,o)=>{let e=o;while(b.readUInt16LE(e))e+=2;return b.toString('utf16le',o,e)};
exports.ler=r=>{const{b}=abrir(r),n=b.readUInt32LE(16),L=b.readUInt32LE(24),o={};for(let i=0;i<n;i++){const e=Number(b.readBigUInt64LE(72+i*8));o[texto(b,Number(b.readBigUInt64LE(e+24)))]=[...Array(L)].map((_,k)=>texto(b,Number(b.readBigUInt64LE(e+40+k*8))))}return o};
exports.montar=(P,L)=>Object.entries(TROCAS).map(([k,T])=>{const e=P.m.get(k.split('_').map(x=>parseInt(x,16)).join('_'));if(!e)throw Error('não achei o texto '+k);
const{b,D}=abrir(L.read(P,e));if(b.toString('latin1',4,8)!=='GMSG'||b.readUInt32LE(0)!==17)throw Error('formato de texto inesperado '+k);
const n=b.readUInt32LE(16),lo=Number(b.readBigUInt64LE(48)),fim=[];let tam=b.length,dica=0,feitas=new Set;
for(let i=0;i<n;i++){const o=Number(b.readBigUInt64LE(72+i*8)),nome=texto(b,Number(b.readBigUInt64LE(o+24)));let novo=T[nome];const at=[1,10].map(l=>{if(b.readUInt32LE(lo+l*4)!==l)throw Error('idioma fora do lugar');return texto(b,Number(b.readBigUInt64LE(o+40+l*8)))});
if(novo)feitas.add(nome);else if(/^Msg_LoadingTip_(DeathMatch|General|Tutorial)_/.test(nome)&&!/Rejected/.test(at[0])){const f=FRASES[dica++%FRASES.length];novo=at.map((t,j)=>{const n=t.split('\n').length;return n>3?null:t+(n>2?'\r\n':'\r\n\r\n')+V(f[j])})}
if(novo)novo.forEach((t,j)=>{if(t===null)return;const s=Buffer.from(t+'\0','utf16le');b.writeBigUInt64LE(BigInt(tam),o+40+[1,10][j]*8);fim.push(s);tam+=s.length})}
for(const t in T)if(!feitas.has(t))throw Error('não achei '+t);
return{n:'texto_'+k+'.msg',e,d:fechar(Buffer.concat([b,...fim]),D)}});
