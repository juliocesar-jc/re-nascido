// Monta o mod visual (tela inicial, carregamento, resultado e textos) num pacote "patch", sem tocar no original.
// Uso: node montar.js <re_chunk_000.pak do jogo, só leitura> <logo.png> <pacote de saída> [pasta de conferência]
const fs=require('fs'),path=require('path'),{execFileSync}=require('child_process'),L=require('./lib'),BC=require('./bc');
const [,,PAK,LOGO,OUT,CHECK]=process.argv,W=1024,H=512;
const LW=640,LH=Math.round(LW*1600/5978),CX=269+LW/2,CY=218; // tamanho e centro da logo na imagem
const logo=execFileSync('ffmpeg',['-v','error','-i',LOGO,'-vf',`scale=${LW}:${LH}:flags=lanczos,format=rgba`,'-f','rawvideo','-'],{maxBuffer:1e9});
const X0=Math.round(CX-LW/2),Y0=Math.round(CY-LH/2);
const la=new Float64Array(W*H),col=new Float64Array(W*H*3);
for(let y=0;y<LH;y++)for(let x=0;x<LW;x++){const s=(y*LW+x)*4,d=(y+Y0)*W+x+X0;la[d]=logo[s+3]/255;for(let c=0;c<3;c++)col[d*3+c]=logo[s+c]}
// frase embaixo, centralizada na logo (fonte/frase.png: Bahnschrift negrito, desenhada 4x maior)
const FW=600,FH=80,fr=execFileSync('ffmpeg',['-v','error','-i',path.join(__dirname,'frase.png'),'-vf',`scale=${FW}:${FH}:flags=area,format=rgba`,'-f','rawvideo','-'],{maxBuffer:1e9});
let fx0=FW,fx1=0;for(let y=0;y<FH;y++)for(let x=0;x<FW;x++)if(fr[(y*FW+x)*4+3]>40){fx0=Math.min(fx0,x);fx1=Math.max(fx1,x)}
const FX=Math.round(CX-(fx0+fx1)/2),FY=350-50; // base das letras na linha 350
for(let y=0;y<FH;y++)for(let x=0;x<FW;x++){const a=fr[(y*FW+x)*4+3]/255;if(!a)continue;const X=x+FX,Y=y+FY;if(X<0||X>=W||Y>=H)throw Error('frase fora da imagem');const d=Y*W+X;if(la[d]>.1&&a>.1)throw Error('frase em cima da logo');la[d]=Math.max(la[d],a);for(let c=0;c<3;c++)col[d*3+c]=255}
// sombra suave preta, como na logo original
let sh=Float64Array.from(la);const blur=(a,r)=>{for(const[n,m,sx,sy]of[[H,W,1,W],[W,H,W,1]]){const o=new Float64Array(a.length);for(let j=0;j<n;j++){let s=0;for(let i=-r;i<=r;i++)if(i>=0&&i<m)s+=a[j*sy+i*sx];for(let i=0;i<m;i++){o[j*sy+i*sx]=s/(2*r+1);if(i-r>=0)s-=a[j*sy+(i-r)*sx];if(i+r+1<m)s+=a[j*sy+(i+r+1)*sx]}}a=o}return a};
for(let i=0;i<3;i++)sh=blur(sh,11);
const px=new Uint8Array(W*H*4);
for(let i=0;i<W*H;i++){const a=la[i],s=Math.min(1,sh[i]*0.75),o=a+s*(1-a);if(o<1/255)continue;for(let c=0;c<3;c++)px[i*4+c]=Math.round(col[i*3+c]*a/o);px[i*4+3]=Math.round(o*255)}
const blocks=[];for(let y=0;y<H;y+=4)for(let x=0;x<W;x+=4){const b=new Uint8Array(64);for(let j=0;j<4;j++)for(let i=0;i<4;i++)b.set(px.subarray(((y+j)*W+x+i)*4,((y+j)*W+x+i)*4+4),(j*4+i)*4);blocks.push(BC.bc7(b))}
const data=Buffer.concat(blocks);
const P=L.open(PAK);
const ler=p=>{const e=L.find(P,p);if(!e)throw Error('não achei '+p);return{e,r:L.read(P,e)}},files=[];
for(const k of ['RE','BIO']){const p=`natives/stm/UI/GUI/StartGameUI/Texture/T_StartGameUI_Logo_${k}.tex.31`,{e,r}=ler(p);
if(r.readUInt16LE(8)!==W||r.readUInt16LE(10)!==H||r.readUInt32LE(16)!==99||r.length!==56+data.length)throw Error('formato inesperado em '+p);
files.push({n:'logo_'+k+'.tex',e,d:Buffer.concat([r.subarray(0,56),data])})}

// Carimbo: a logo com a frase e a sombra (o mesmo desenho da tela inicial), posta por cima de outra imagem.
const cx0=230,cy0=100,cw=712,ch=290; // parte do desenho que tem conteúdo
const carimbo=(w)=>{const h=Math.round(ch*w/cw),raw=execFileSync('ffmpeg',['-v','error','-f','rawvideo','-pix_fmt','rgba','-s',W+'x'+H,'-i','-','-vf',`crop=${cw}:${ch}:${cx0}:${cy0},premultiply=inplace=1,scale=${w}:${h}:flags=area`,'-f','rawvideo','-pix_fmt','rgba','-'],{input:px,maxBuffer:1e9});return{w,h,raw}}; // cor já multiplicada pela transparência
const por=(im,IW,c,x,y,luz)=>{for(let j=0;j<c.h;j++)for(let i=0;i<c.w;i++){const s=(j*c.w+i)*4,d=((y+j)*IW+x+i)*4,a=c.raw[s+3]/255;for(let k=0;k<3;k++)im[d+k]=Math.min(255,Math.round(c.raw[s+k]*luz+im[d+k]*(1-a)))}};
// regrava só os blocos tocados; o resto da imagem fica byte a byte igual ao original
const regravar=(r,off,pitch,im,IW,IH,x,y,w,h,enc,bs)=>{for(let by=y>>2;by<=Math.min((IH-1)>>2,(y+h-1)>>2);by++)for(let bx=x>>2;bx<=Math.min((IW-1)>>2,(x+w-1)>>2);bx++){const b=new Uint8Array(64);for(let j=0;j<4;j++)for(let i=0;i<4;i++){const X=Math.min(IW-1,bx*4+i),Y=Math.min(IH-1,by*4+j);b.set(im.subarray((Y*IW+X)*4,(Y*IW+X)*4+4),(j*4+i)*4)}enc(b).copy(r,off+by*pitch+bx*bs)}};

// Telas de carregamento: logo no alto, à direita. Medidas para 1920x1080.
for(const k of ['Tutorial','RPD','BakerHouse','Village']){const p=`natives/stm/UI/GUI/LoadingScreenUI/Texture/T_Loading_${k}.tex.31`,{e,r}=ler(p),w=r.readUInt16LE(8),h=r.readUInt16LE(10);
if(r.readUInt32LE(16)!==72||r.readUInt32LE(48)!==w*2||r.length!==56+w*h/2)throw Error('formato inesperado em '+p);
const f=w/1920,c=carimbo(Math.round(470*f)),x=Math.round(1325*f),y=Math.round(48*f),im=BC.lerBc1(r.subarray(56),w,h);por(im,w,c,x,y,1);const d=Buffer.from(r);regravar(d,56,w*2,im,w,h,x,y,c.w,c.h,BC.bc1,8);files.push({n:`carregando_${k}.tex`,e,d})}

// Fundo da tela de resultado: logo no cenário, um pouco mais escura para combinar com a cena.
for(const [k,x,y,luz] of [['RPD',1130,560,.6],['BH',1130,500,.6],['Village',860,490,.95]]){const p=`natives/stm/UI/BG/T_Result_${k}_ALBMSC.tex.31`,{e,r}=ler(p),mips=r[15]>>4;
if(r.readUInt16LE(8)!==2048||r.readUInt16LE(10)!==2048||r.readUInt32LE(16)!==99)throw Error('formato inesperado em '+p);
let im=new Uint8Array(execFileSync('ffmpeg',['-v','error','-i',path.join(__dirname,`resultado-${k}.png`),'-f','rawvideo','-pix_fmt','rgba','-'],{maxBuffer:1e9})),n=2048;const c=carimbo(560),d=Buffer.from(r);por(im,n,c,x,y,luz);
for(let m=0;m<mips;m++){const g=2**m;regravar(d,Number(r.readBigUInt64LE(40+16*m)),r.readUInt32LE(48+16*m),im,n,n,Math.floor(x/g),Math.floor(y/g),Math.ceil(c.w/g)+1,Math.ceil(c.h/g)+1,BC.bc7,16);
const q=n>>1,o=new Uint8Array(q*q*4);for(let j=0;j<q;j++)for(let i=0;i<q;i++)for(let z=0;z<4;z++)o[(j*q+i)*4+z]=(im[(2*j*n+2*i)*4+z]+im[(2*j*n+2*i+1)*4+z]+im[((2*j+1)*n+2*i)*4+z]+im[((2*j+1)*n+2*i+1)*4+z]+2)>>2;im=o;n=q}
files.push({n:`resultado_${k}.tex`,e,d})}

// Textos em inglês e em português
files.push(...require('./textos').montar(P,L));
if(CHECK)for(const f of files)fs.writeFileSync(path.join(CHECK,f.n),f.d);
const head=Buffer.alloc(16+48*files.length);head.write('KPKA');head.writeUInt8(4,4);head.writeUInt32LE(files.length,8);let off=head.length;
files.forEach((f,i)=>{const o=16+48*i;f.e.copy(head,o,0,8);head.writeBigUInt64LE(BigInt(off),o+8);head.writeBigUInt64LE(BigInt(f.d.length),o+16);head.writeBigUInt64LE(BigInt(f.d.length),o+24);off+=f.d.length});
fs.writeFileSync(OUT,Buffer.concat([head,...files.map(f=>f.d)]));console.log('pacote',OUT,files.length,'arquivos',off,'bytes');
