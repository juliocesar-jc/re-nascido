// BC7, modo 6: dois extremos RGBA (7 bits + 1) e 16 níveis
const WT=[0,4,9,13,17,21,26,30,34,38,43,47,51,55,60,64];
function quant(e){let best;for(const p of[0,1]){const q=e.map(v=>Math.max(0,Math.min(127,Math.round((v-p)/2))));const f=q.map(v=>v*2+p);const er=f.reduce((s,v,i)=>s+(v-e[i])**2,0);if(!best||er<best.er)best={q,p,f,er}}return best}
function fit(b,e0,e1){const A=quant(e0),B=quant(e1),pal=WT.map(w=>A.f.map((v,c)=>((64-w)*v+w*B.f[c]+32)>>6));let er=0;const ix=[];for(let i=0;i<16;i++){let m=1e18,k=0;for(let j=0;j<16;j++){let d=0;for(let c=0;c<4;c++)d+=(pal[j][c]-b[i*4+c])**2;if(d<m){m=d;k=j}}ix.push(k);er+=m}return{A,B,ix,er}}
function block(b){const mean=[0,0,0,0];for(let i=0;i<64;i++)mean[i&3]+=b[i]/16;const C=[...Array(4)].map(()=>[0,0,0,0]);for(let i=0;i<16;i++)for(let r=0;r<4;r++)for(let c=0;c<4;c++)C[r][c]+=(b[i*4+r]-mean[r])*(b[i*4+c]-mean[c]);
let v=[1,.9,.8,1.1];for(let k=0;k<12;k++){const n=C.map(r=>r.reduce((s,x,i)=>s+x*v[i],0)),l=Math.hypot(...n);if(l<1e-9)break;v=n.map(x=>x/l)}const l=Math.hypot(...v);v=v.map(x=>x/l);
let lo=1e9,hi=-1e9;for(let i=0;i<16;i++){let t=0;for(let c=0;c<4;c++)t+=(b[i*4+c]-mean[c])*v[c];lo=Math.min(lo,t);hi=Math.max(hi,t)}
let R=fit(b,mean.map((m,c)=>m+v[c]*lo),mean.map((m,c)=>m+v[c]*hi));
for(let it=0;it<4;it++){let aa=0,ab=0,bb=0;const x=[0,0,0,0],y=[0,0,0,0];for(let i=0;i<16;i++){const w=WT[R.ix[i]]/64,u=1-w;aa+=u*u;ab+=u*w;bb+=w*w;for(let c=0;c<4;c++){x[c]+=u*b[i*4+c];y[c]+=w*b[i*4+c]}}const d=aa*bb-ab*ab;if(Math.abs(d)<1e-9)break;const cl=z=>Math.max(0,Math.min(255,z));const N=fit(b,x.map((q,c)=>cl((q*bb-y[c]*ab)/d)),y.map((q,c)=>cl((q*aa-x[c]*ab)/d)));if(N.er>=R.er)break;R=N}
let{A,B,ix}=R;if(ix[0]>7){[A,B]=[B,A];ix=ix.map(i=>15-i)}let n=0n,s=0n;const put=(x,k)=>{n|=BigInt(x)<<s;s+=BigInt(k)};put(64,7);for(let c=0;c<4;c++){put(A.q[c],7);put(B.q[c],7)}put(A.p,1);put(B.p,1);ix.forEach((x,i)=>put(x,i?4:3));const o=Buffer.alloc(16);o.writeBigUInt64LE(n&0xffffffffffffffffn,0);o.writeBigUInt64LE(n>>64n,8);return o}
exports.bc7=block;
// BC1 opaco (sempre 4 cores): recebe 16 pixels RGBA
const to565=c=>{const q=[Math.round(c[0]*31/255),Math.round(c[1]*63/255),Math.round(c[2]*31/255)].map((v,i)=>Math.max(0,Math.min(i===1?63:31,v)));return q[0]<<11|q[1]<<5|q[2]};
const de565=v=>{const r=v>>11,g=v>>5&63,b=v&31;return[r<<3|r>>2,g<<2|g>>4,b<<3|b>>2]};
const pal1=(c0,c1)=>{const a=de565(c0),b=de565(c1);return c0>c1?[a,b,a.map((v,i)=>(2*v+b[i])/3),a.map((v,i)=>(v+2*b[i])/3)]:[a,b,a.map((v,i)=>(v+b[i])/2),[0,0,0]]};
function fit1(b,e0,e1){let c0=to565(e0),c1=to565(e1);if(c0<c1)[c0,c1]=[c1,c0];const p=pal1(c0,c1),n=c0===c1?1:4;let er=0;const ix=[];for(let i=0;i<16;i++){let m=1e18,k=0;for(let j=0;j<n;j++){let d=0;for(let c=0;c<3;c++)d+=(p[j][c]-b[i*4+c])**2;if(d<m){m=d;k=j}}ix.push(k);er+=m}return{c0,c1,ix,er}}
exports.bc1=b=>{const mean=[0,0,0];for(let i=0;i<16;i++)for(let c=0;c<3;c++)mean[c]+=b[i*4+c]/16;const C=[0,1,2].map(()=>[0,0,0]);for(let i=0;i<16;i++)for(let r=0;r<3;r++)for(let c=0;c<3;c++)C[r][c]+=(b[i*4+r]-mean[r])*(b[i*4+c]-mean[c]);
let v=[1,.9,.8];for(let k=0;k<12;k++){const n=C.map(r=>r.reduce((s,x,i)=>s+x*v[i],0)),l=Math.hypot(...n);if(l<1e-9)break;v=n.map(x=>x/l)}const l=Math.hypot(...v);v=v.map(x=>x/l);let lo=1e9,hi=-1e9;for(let i=0;i<16;i++){let t=0;for(let c=0;c<3;c++)t+=(b[i*4+c]-mean[c])*v[c];lo=Math.min(lo,t);hi=Math.max(hi,t)}
let R=fit1(b,mean.map((m,c)=>m+v[c]*hi),mean.map((m,c)=>m+v[c]*lo));const W=[0,1,1/3,2/3];
for(let it=0;it<4;it++){let aa=0,ab=0,bb=0;const x=[0,0,0],y=[0,0,0];for(let i=0;i<16;i++){const w=W[R.ix[i]],u=1-w;aa+=u*u;ab+=u*w;bb+=w*w;for(let c=0;c<3;c++){x[c]+=u*b[i*4+c];y[c]+=w*b[i*4+c]}}const d=aa*bb-ab*ab;if(Math.abs(d)<1e-9)break;const N=fit1(b,x.map((q,c)=>(q*bb-y[c]*ab)/d),y.map((q,c)=>(q*aa-x[c]*ab)/d));if(N.er>=R.er)break;R=N}
const o=Buffer.alloc(8);o.writeUInt16LE(R.c0,0);o.writeUInt16LE(R.c1,2);let n=0;R.ix.forEach((x,i)=>n+=x*4**i);o.writeUInt32LE(n,4);return o};
exports.lerBc1=(d,W,H)=>{const px=new Uint8Array(W*H*4);for(let y=0,k=0;y<H;y+=4)for(let x=0;x<W;x+=4,k+=8){const p=pal1(d.readUInt16LE(k),d.readUInt16LE(k+2)),n=d.readUInt32LE(k+4);for(let i=0;i<16;i++){const q=p[(n>>>(2*i))&3],X=x+(i&3),Y=y+(i>>2);if(X<W&&Y<H){for(let c=0;c<3;c++)px[(Y*W+X)*4+c]=Math.round(q[c]);px[(Y*W+X)*4+3]=255}}}return px};
