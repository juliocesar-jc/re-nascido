// Gera as peças do visual que vão dentro do programa. Tudo aqui sai só da logo do RE:NASCIDO: nenhum arquivo do jogo
// é lido. O resto do visual é montado no PC de cada pessoa, a partir do jogo dela (codigo/internal/setup/look.go).
// Uso: node pecas.js <../../logo/RE-NASCIDO-logo-branca.png> <../../codigo/internal/setup/marca.bin.gz>
// Precisa do ffmpeg no PATH.
const fs=require('fs'),zlib=require('zlib'),{execFileSync}=require('child_process'),BC=require('./bc');
const [,,LOGO,OUT]=process.argv,W=1024,H=512;
const LW=640,LH=Math.round(LW*1600/5978),CX=269+LW/2,CY=218; // tamanho e centro da logo na imagem
const logo=execFileSync('ffmpeg',['-v','error','-i',LOGO,'-vf',`scale=${LW}:${LH}:flags=lanczos,format=rgba`,'-f','rawvideo','-'],{maxBuffer:1e9});
const X0=Math.round(CX-LW/2),Y0=Math.round(CY-LH/2);
const la=new Float64Array(W*H),col=new Float64Array(W*H*3);
for(let y=0;y<LH;y++)for(let x=0;x<LW;x++){const s=(y*LW+x)*4,d=(y+Y0)*W+x+X0;la[d]=logo[s+3]/255;for(let c=0;c<3;c++)col[d*3+c]=logo[s+c]}
// sombra suave preta, como na logo original
let sh=Float64Array.from(la);const blur=(a,r)=>{for(const[n,m,sx,sy]of[[H,W,1,W],[W,H,W,1]]){const o=new Float64Array(a.length);for(let j=0;j<n;j++){let s=0;for(let i=-r;i<=r;i++)if(i>=0&&i<m)s+=a[j*sy+i*sx];for(let i=0;i<m;i++){o[j*sy+i*sx]=s/(2*r+1);if(i-r>=0)s-=a[j*sy+(i-r)*sx];if(i+r+1<m)s+=a[j*sy+(i+r+1)*sx]}}a=o}return a};
for(let i=0;i<3;i++)sh=blur(sh,11);
const px=new Uint8Array(W*H*4);
for(let i=0;i<W*H;i++){const a=la[i],s=Math.min(1,sh[i]*0.75),o=a+s*(1-a);if(o<1/255)continue;for(let c=0;c<3;c++)px[i*4+c]=Math.round(col[i*3+c]*a/o);px[i*4+3]=Math.round(o*255)}
// 1. A logo da tela inicial, já no formato do jogo (BC7), sem o cabeçalho.
const blocks=[];for(let y=0;y<H;y+=4)for(let x=0;x<W;x+=4){const b=new Uint8Array(64);for(let j=0;j<4;j++)for(let i=0;i<4;i++)b.set(px.subarray(((y+j)*W+x+i)*4,((y+j)*W+x+i)*4+4),(j*4+i)*4);blocks.push(BC.bc7(b))}
// 2. Os carimbos: a logo com a sombra, com a cor já multiplicada pela transparência, nas larguras usadas.
const cx0=230,cy0=100,cw=712,ch=290; // parte do desenho que tem conteúdo
const carimbo=w=>{const h=Math.round(ch*w/cw),raw=execFileSync('ffmpeg',['-v','error','-f','rawvideo','-pix_fmt','rgba','-s',W+'x'+H,'-i','-','-vf',`crop=${cw}:${ch}:${cx0}:${cy0},premultiply=inplace=1,scale=${w}:${h}:flags=area`,'-f','rawvideo','-pix_fmt','rgba','-'],{input:px,maxBuffer:1e9});
if(raw.length!==w*h*4)throw Error('carimbo com tamanho inesperado');const t=Buffer.alloc(4);t.writeUInt16LE(w,0);t.writeUInt16LE(h,2);return Buffer.concat([t,raw])};
// 470: carregamento em 1920x1080. 580: carregamento em 2368x1332. 560: tela de resultado.
const tudo=Buffer.concat([Buffer.from('RNV1'),...blocks,...[470,580,560].map(carimbo)]);
fs.writeFileSync(OUT,zlib.gzipSync(tudo,{level:9}));console.log('peças',OUT,tudo.length,'bytes antes de compactar');
