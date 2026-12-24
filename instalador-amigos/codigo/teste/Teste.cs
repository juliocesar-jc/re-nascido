using System;using System.Drawing;using System.Drawing.Imaging;using System.IO;using System.Linq;using System.Text;using System.Windows.Forms;using System.Collections.Generic;
class Falso:Mod{public Dictionary<string,string> Notas=new Dictionary<string,string>();public string NomeAberto;protected override string LerAnotado(string n){string v;return Notas.TryGetValue(n,out v)?v:null;}protected override void Gravar(string n,string v){if(v==null)Notas.Remove(n);else Notas[n]=v;}
public string P;public bool SteamOn,JogoOn,NaoFecha;public string Meu="26.9.9.9";public Falso(){Host="26.1.2.3";}public List<string> Log=new List<string>();public Action AoFechar;
protected override string LerSteam(){return P;}protected override bool Aberto(string p){if(p!="steam")NomeAberto=p;return p=="steam"?SteamOn:JogoOn;}
protected override void FecharSteam(string s){Log.Add("fechou");if(NaoFecha)throw new Aviso("A Steam não fechou. Feche pelo menu Steam > Sair e tente de novo.");SteamOn=false;if(AoFechar!=null)AoFechar();}
protected override void AbrirSteam(string s){Log.Add("abriu");SteamOn=true;}protected override IEnumerable<string> MeusIps(){return new[]{Meu};}public EstadoDoHost E;public override EstadoDoHost Olhar(string h){return E??base.Olhar(h);}public string Radmin="26.9.9.9";public override string MeuRadmin(){return Radmin;}}
class FalsoHost:Hospedar{public string Reg,Mesa;public bool Aberto;protected override string LerPasta(){return Reg;}protected override void GravarPasta(string p){Reg=p;}protected override string[] Lugares(){return new[]{Mesa,Mesa+"\\menu"};}protected override bool Rodando(string e){return Aberto;}}
static class T{static int ok,ruim;static Encoding L=Encoding.GetEncoding(28591);
static void C(bool b,string n){if(b)ok++;else{ruim++;Console.WriteLine("FALHOU: "+n);}}
static string Erro(Action a){try{a();return null;}catch(Aviso e){return e.Message;}}
static string raiz;static int n;
static Falso Nova(params string[] vdf){string p=raiz+"\\s"+(n++);Directory.CreateDirectory(p+@"\steamapps\common\Resident Evil ReVerse");File.WriteAllText(p+@"\steamapps\common\Resident Evil ReVerse\re_chunk_000.pak","x");
for(int i=0;i<vdf.Length;i++){Directory.CreateDirectory(p+@"\userdata\"+i+@"\config");File.WriteAllText(p+@"\userdata\"+i+@"\config\localconfig.vdf",vdf[i],L);}return new Falso{P=p.Replace('\\','/')};}
static string V(Falso f,int i){return f.P+"/userdata/"+i+"/config/localconfig.vdf";}static string LV(Falso f,int i){return File.ReadAllText(V(f,i),L);}
static string J(Falso f,string a){return f.P+"/steamapps/common/Resident Evil ReVerse/"+a;}
static string Bl(string apps){return "\"UserLocalConfigStore\"\n{\n\t\"Software\"\n\t{\n\t\t\"Valve\"\n\t\t{\n\t\t\t\"Steam\"\n\t\t\t{\n\t\t\t\t\"apps\"\n\t\t\t\t{\n"+apps+"\t\t\t\t}\n\t\t\t}\n\t\t}\n\t}\n}\n";}
static string App(string id,string o){return "\t\t\t\t\t\""+id+"\"\n\t\t\t\t\t{\n"+(o==null?"":"\t\t\t\t\t\t\"LaunchOptions\"\t\t\""+o+"\"\n")+"\t\t\t\t\t\t\"LastPlayed\"\t\t\"1\"\n\t\t\t\t\t}\n";}
[STAThread]static int Main(string[] a){raiz=a[0];Directory.CreateDirectory(raiz);string real=File.ReadAllText(a[1],L);byte[] pak=File.ReadAllBytes(a[2]);const string O="/Rebe/HjmUriStr:http://26.1.2.3:5080";
{var f=Nova(real);C(!f.Instalado(),"nao instalado");C(!f.PrecisaFecharSteam(true),"steam fechada nao pergunta");f.SteamOn=true;C(f.PrecisaFecharSteam(true),"pergunta");C(LV(f,0)==real,"olhar nao muda");
C(Erro(()=>f.Executar(true,false))!=null&&LV(f,0)==real&&f.Log.Count==0,"sem permissao nao fecha");
f.Executar(true,true);C(string.Join(",",f.Log)=="fechou,abriu","fecha e abre");C(LV(f,0).Contains(O),"opcao");C(File.ReadAllBytes(J(f,Mod.Pacote)).SequenceEqual(pak),"pacote igual");C(File.ReadAllText(V(f,0)+".antes-do-RE-NASCIDO",L)==real,"copia");C(f.Instalado(),"instalado");
C(!f.PrecisaFecharSteam(true),"atualizar nao pede steam");f.Log.Clear();File.WriteAllText(J(f,Mod.Pacote),"velho");f.Executar(true,false);C(f.Log.Count==0&&new FileInfo(J(f,Mod.Pacote)).Length==pak.Length,"atualiza");
C(f.PrecisaFecharSteam(false),"remover pergunta");f.Executar(false,true);C(LV(f,0)==real,"volta igual byte a byte");C(!File.Exists(J(f,Mod.Pacote))&&!File.Exists(J(f,Mod.Marca)),"sem arquivos");C(File.ReadAllText(J(f,"re_chunk_000.pak"))=="x","original");C(!f.Instalado(),"removido");C(Directory.GetFiles(f.P,"*novo*",SearchOption.AllDirectories).Length==0,"sem sobras");}
{var f=Nova(Bl(App("1236300","-novid \\\"x y\\\""))+"");f.Executar(true,false);C(LV(f,0).Contains("\"-novid \\\"x y\\\" "+O+"\""),"guarda opcoes");f.Executar(false,false);C(LV(f,0)==Bl(App("1236300","-novid \\\"x y\\\"")),"volta com opcoes");}
{var f=Nova(Bl(App("1236300","/Rebe/HjmUriStr:http://9.9.9.9:1 -w")));f.Executar(true,false);C(LV(f,0).Contains("\"-w "+O+"\"")&&!LV(f,0).Contains("9.9.9.9"),"troca endereco");}
{var x=Bl(App("10","-a"));var f=Nova(x,Bl(App("1236300",null)));f.Executar(true,false);C(LV(f,0)==x&&LV(f,1).Contains(O),"so conta com jogo");}
{var f=Nova(Bl(""));f.Executar(true,false);C(LV(f,0).Contains(O),"cria bloco");}
{var f=Nova("\"UserLocalConfigStore\"\n{\n");C(Erro(()=>f.Executar(true,false))!=null&&LV(f,0)=="\"UserLocalConfigStore\"\n{\n","arquivo quebrado");}
{var f=Nova();C(Erro(()=>f.PrecisaFecharSteam(true)).Contains("conta"),"sem conta");f.Executar(false,false);}
{var f=Nova(real);f.JogoOn=true;C(Erro(()=>f.Executar(true,true)).Contains("aberto"),"jogo aberto");}
{var f=Nova(real);File.Delete(J(f,"re_chunk_000.pak"));C(Erro(()=>f.Executar(true,true)).Contains("Não achei o Resident"),"sem jogo");}
{var f=Nova(real);File.WriteAllText(J(f,Mod.Pacote),"outro");f.Executar(true,false);C(f.OutroModNoLugar&&File.ReadAllText(J(f,Mod.Pacote))=="outro","outro mod");f.Executar(false,false);C(File.Exists(J(f,Mod.Pacote)),"outro mod fica");}
{var f=Nova(real);f.SteamOn=true;f.NaoFecha=true;C(Erro(()=>f.Executar(true,true)).Contains("não fechou")&&LV(f,0)==real&&!File.Exists(J(f,Mod.Pacote)),"steam nao fecha: nada muda");}
{var f=Nova(real);f.SteamOn=true;f.AoFechar=()=>File.WriteAllText(V(f,0),real+"\n",L);f.Executar(true,true);C(LV(f,0).EndsWith("}\n\n")&&LV(f,0).Contains(O),"usa o arquivo regravado pela steam");}
{var f=Nova(real);File.SetAttributes(V(f,0),FileAttributes.ReadOnly);string e=Erro(()=>f.Executar(true,false));Console.WriteLine("somente leitura: "+(e??"gravou"));C(Directory.GetFiles(f.P,"*novo*",SearchOption.AllDirectories).Length==0,"sem sobras ro");File.SetAttributes(V(f,0),FileAttributes.Normal);}
{var f=Nova(real);string p2=f.P.Replace('/','\\')+"-d2";Directory.CreateDirectory(p2+@"\steamapps\common");Directory.Move(J(f,""),p2+@"\steamapps\common\Resident Evil ReVerse");File.WriteAllText(f.P+"/steamapps/libraryfolders.vdf","\"path\"\t\t\""+p2.Replace("\\","\\\\")+"\"");f.Executar(true,false);C(File.Exists(p2+@"\steamapps\common\Resident Evil ReVerse\"+Mod.Pacote),"outro disco");}
{var f=Nova(real);f.Host="26.9.9.9";f.Executar(true,false);C(LV(f,0).Contains("http://127.0.0.1:5080"),"pc do dono");C(f.HostAtual()=="127.0.0.1","host atual proprio");}
{var f=Nova(real);C(f.HostAtual()=="","sem host");f.Host=" 26.1.2.3 ";f.Executar(true,false);C(f.HostAtual()=="26.1.2.3","host atual");f.Host="26.4.5.6:6000";f.Executar(true,false);C(LV(f,0).Contains("http://26.4.5.6:6000")&&!LV(f,0).Contains("26.1.2.3")&&f.HostAtual()=="26.4.5.6:6000","troca host e porta");f.Host="";f.Executar(false,false);C(LV(f,0)==real,"remove sem ip");}
foreach(var x in new[]{"","26.1.2","26.1.2.256","192.168.0.1","8.8.8.8","26.1.2.3:70000","26.1.2.3 -x","http://26.1.2.3","26.1.2.3\" \"","26.1.2.3:0"}){var f=Nova(real);f.Host=x;C(Mod.HostCerto(x)==null&&Erro(()=>f.Executar(true,false))!=null&&LV(f,0)==real&&!File.Exists(J(f,Mod.Pacote)),"recusa "+x);}
C(Mod.AcharHost("Bora jogar!\n1. ele comeca com 26, ok.\n\n26.1.2.3\n\n4. fim.")=="26.1.2.3","cola convite");C(Mod.AcharHost("x http://26.1.2.3:6000 y")=="26.1.2.3:6000","cola url");C(Mod.AcharHost("IP 26.1.2.3.")=="26.1.2.3","ponto final");C(Mod.HostColado("Meu IP e 26.1.2.3","26.9.9.9")=="26.1.2.3","ip copiado");C(Mod.HostColado("26.9.9.9","26.9.9.9")==null&&Mod.HostColado("127.0.0.1","")==null&&Mod.HostColado("oi","")==null&&Mod.HostColado(null,"")==null,"ip copiado que nao serve");
C(Mod.AcharHost("126.1.2.3")==null&&Mod.AcharHost("26.1.2.3.4")==null,"nao confunde");
// estado do servidor do host, com um servidor de mentira neste PC
{Func<string,Mod.EstadoDoHost> pergunta=resp=>{var l=new System.Net.Sockets.TcpListener(System.Net.IPAddress.Loopback,0);l.Start();int porta=((System.Net.IPEndPoint)l.LocalEndpoint).Port;
var th=new System.Threading.Thread(()=>{using(var c=l.AcceptTcpClient())using(var st=c.GetStream()){var lido=new byte[4096];st.Read(lido,0,lido.Length);var by=Encoding.UTF8.GetBytes(resp);st.Write(by,0,by.Length);}});th.IsBackground=true;th.Start();
try{return new Falso().Olhar("127.0.0.1:"+porta);}finally{th.Join(4000);l.Stop();}};
Func<string,string,string> http=(cod,corpo)=>"HTTP/1.1 "+cod+"\r\nContent-Type: application/json\r\nConnection: close\r\nContent-Length: "+Encoding.UTF8.GetByteCount(corpo)+"\r\n\r\n"+corpo;
var e1=pergunta(http("200 OK","{\"app\":\"RE-NASCIDO\",\"na_sala\":2,\"sala\":\"0042\"}"));C(e1.Aberto&&e1.Sala=="0042","codigo da sala");
e1=pergunta(http("200 OK","{\"app\":\"RE-NASCIDO\",\"sala\":\"\"}"));C(e1.Aberto&&e1.Sala=="","aberto sem sala");e1=pergunta(http("200 OK","{\"sala\":\"<b>clique aqui</b>\"}"));C(e1.Aberto&&e1.Sala=="","so aceita quatro numeros");
e1=pergunta(http("404 Not Found","x"));C(e1.Aberto&&e1.Sala=="","servidor antigo");
var fe=new System.Net.Sockets.TcpListener(System.Net.IPAddress.Loopback,0);fe.Start();int pf=((System.Net.IPEndPoint)fe.LocalEndpoint).Port;fe.Stop();C(!new Falso().Olhar("127.0.0.1:"+pf).Aberto&&!new Falso().Olhar("lixo").Aberto,"fechado");}
{var f=Nova(real);C(!f.Atualizado(),"sem visual nao esta atualizado");f.Executar(true,false);C(f.Atualizado(),"atualizado");File.WriteAllText(J(f,Mod.Marca),"Versão 3.");C(!f.Atualizado(),"visual antigo");File.Delete(J(f,Mod.Marca));C(f.Atualizado(),"mod de outra pessoa nao pede para atualizar");}
// jogo numa pasta escolhida: nada passa pela Steam
{var f=Nova(real);string d=raiz+"\\Jogo é externo";Directory.CreateDirectory(d);byte[] op=Encoding.Unicode.GetBytes("HjmUriStr");
C(Erro(()=>f.UsarPasta(d)).Contains("re_chunk_000.pak")&&f.Externo==null,"externo: pasta errada");File.WriteAllText(d+"\\re_chunk_000.pak","x");File.WriteAllText(d+"\\Acidente.exe","nada");
C(Erro(()=>f.UsarPasta(d)).Contains("nenhum programa")&&f.Externo==null,"externo: sem programa");foreach(var x in new[]{"","abc","\\\\pc\\x"})C(Erro(()=>f.UsarPasta(x))!=null,"externo: caminho ruim "+x);
File.WriteAllBytes(d+"\\Outro.exe",new byte[(1<<20)-5].Concat(op).ToArray());f.UsarPasta(d+"\\");C(f.Externo==d+"\\Outro.exe","externo: acha pelo conteudo");
C(!f.Instalado()&&f.HostAtual()=="","externo: ainda nao instalado");f.SteamOn=true;f.P=null;C(!f.PrecisaFecharSteam(true),"externo: nao precisa da steam");f.Executar(true,false);
C(f.Instalado()&&f.Atualizado()&&f.HostAtual()=="26.1.2.3"&&File.ReadAllBytes(d+"\\"+Mod.Pacote).SequenceEqual(pak)&&f.Log.Count==0,"externo: instala");
var ab=f.Abertura();C(ab.FileName==d+"\\Outro.exe"&&ab.Arguments==O&&ab.WorkingDirectory==d,"externo: abertura");C(f.NomeAberto=="Outro","externo: olha o processo certo");
f.JogoOn=true;C(Erro(()=>f.UsarSteam())!=null&&Erro(()=>f.Executar(false,false))!=null&&f.Externo!=null,"externo: jogo aberto");f.JogoOn=false;
f.Host="26.9.9.9";f.Executar(true,false);C(f.HostAtual()=="127.0.0.1"&&f.Abertura().Arguments.EndsWith("http://127.0.0.1:5080"),"externo: pc do dono");f.Host="26.4.5.6:6000";f.Executar(true,false);C(f.HostAtual()=="26.4.5.6:6000"&&f.Abertura().Arguments.EndsWith("26.4.5.6:6000"),"externo: porta");
f.Host="8.8.8.8";C(Erro(()=>f.PrecisaFecharSteam(true))!=null&&Erro(()=>f.Executar(true,false))!=null&&f.HostAtual()=="26.4.5.6:6000","externo: recusa ip");
f.Executar(false,false);C(!f.Instalado()&&f.Externo!=null&&Directory.GetFiles(d).Length==3,"externo: remove so o nosso");File.Copy(d+"\\Outro.exe",d+"\\Reverse.exe");C(Mod.AcharPrograma(d)==d+"\\Reverse.exe","externo: prefere o nome original");
File.Delete(d+"\\Outro.exe");C(Erro(()=>f.Abertura())!=null&&Erro(()=>f.PrecisaFecharSteam(true)).Contains("pasta"),"externo: jogo sumiu");f.UsarSteam();C(f.Externo==null&&f.Abertura().FileName.StartsWith("steam://"),"externo: volta para a steam");}
{string b=raiz+"\\Pasta é teste";Directory.CreateDirectory(b+"\\mesa\\menu");var h=new FalsoHost{Mesa=b+"\\mesa"};string p=b+"\\RE-Nascido",e=p+"\\RE-Nascido.exe";
C(h.Instalada()==null&&h.Conferir(b)==p&&!Directory.Exists(p),"conferir nao cria");C(Hospedar.Completar("D:\\")=="D:\\RE-Nascido"&&Hospedar.Completar(p)==p,"completar");
foreach(var x in new[]{"","abc","\\\\pc\\x","C:\\a|b"})C(Erro(()=>h.Conferir(x))!=null,"pasta ruim "+x);
var f=Nova(real);f.Host="127.0.0.1";f.AntesDaSteam=()=>h.Instalar(b);f.Executar(true,false);
C(File.ReadAllBytes(e).SequenceEqual(File.ReadAllBytes(a[4])),"servidor igual");C(h.Instalada()==p,"instalada");C(File.Exists(p+"\\config\\templates\\host.json")&&File.Exists(p+"\\LICENCAS.txt"),"modelos e licenca");C(File.Exists(h.Mesa+"\\"+Hospedar.Atalho)&&File.Exists(h.Mesa+"\\menu\\"+Hospedar.Atalho),"atalhos");C(LV(f,0).Contains("127.0.0.1:5080"),"host joga no proprio pc");
File.WriteAllText(p+"\\config\\panel_settings.json","meus");h.Instalar(b);C(File.ReadAllText(p+"\\config\\panel_settings.json")=="meus","atualizar guarda ajustes");
C(Erro(()=>h.Conferir(raiz+"\\outra"))!=null,"nao instala duas vezes");h.Aberto=true;C(Erro(()=>h.Conferir(b))!=null&&Erro(()=>h.Remover())!=null&&File.Exists(e),"aberto nao mexe");h.Aberto=false;
File.WriteAllText(p+"\\minha foto.txt","x");Directory.CreateDirectory(p+"\\logs");File.Copy(h.Mesa+"\\"+Hospedar.Atalho,h.Mesa+"\\RE-Nascido.lnk");h.Remover();C(!File.Exists(e)&&!Directory.Exists(p+"\\config")&&File.Exists(p+"\\minha foto.txt"),"remove so o nosso");C(Directory.GetFiles(h.Mesa,"*",SearchOption.AllDirectories).Length==0,"atalhos removidos");C(h.Instalada()==null,"removido");
C(Erro(()=>h.Conferir(b)).Contains("outras coisas"),"pasta com coisas");File.Delete(p+"\\minha foto.txt");h.Instalar(b);
if(a.Length>5){Console.WriteLine("PASTA "+p);}
else{}
if(a.Length>5){Directory.CreateDirectory(a[5]);foreach(var d in Directory.GetDirectories(p,"*",SearchOption.AllDirectories))Directory.CreateDirectory(d.Replace(p,a[5]));foreach(var y in Directory.GetFiles(p,"*",SearchOption.AllDirectories))File.Copy(y,y.Replace(p,a[5]),true);}
h.Remover();C(!Directory.Exists(p),"pasta vazia some");
h.Instalar(b);Directory.CreateDirectory(p+"\\conta-guardada\\1");File.WriteAllText(p+"\\conta-guardada\\1\\original.bin","x");h.Remover();C(File.Exists(p+"\\conta-guardada\\1\\original.bin")&&Directory.GetFileSystemEntries(p).Length==1,"progresso guardado fica");C(Erro(()=>h.Instalar(b))==null&&File.Exists(p+"\\conta-guardada\\1\\original.bin"),"instala de novo com progresso guardado");h.Remover();Directory.Delete(p,true);
var g=new FalsoHost{Mesa=h.Mesa};string bl=raiz+"\\bloqueada";Directory.CreateDirectory(bl);
// pasta com gravação negada: vale também para administrador, e não encosta nas pastas do Windows
var quem=System.Security.Principal.WindowsIdentity.GetCurrent().User;var nega=new System.Security.AccessControl.FileSystemAccessRule(quem,System.Security.AccessControl.FileSystemRights.Write,System.Security.AccessControl.InheritanceFlags.ContainerInherit|System.Security.AccessControl.InheritanceFlags.ObjectInherit,System.Security.AccessControl.PropagationFlags.None,System.Security.AccessControl.AccessControlType.Deny);
var acl=Directory.GetAccessControl(bl);acl.AddAccessRule(nega);Directory.SetAccessControl(bl,acl);
try{var er=Erro(()=>g.Instalar(bl));C(er!=null&&er.Contains("gravar")&&g.Reg==null&&Directory.GetFileSystemEntries(bl).Length==0,"pasta protegida");}
finally{acl.RemoveAccessRule(nega);Directory.SetAccessControl(bl,acl);}}
Console.WriteLine(ok+" certos, "+ruim+" errados");
Application.EnableVisualStyles();var m=Nova(real);var hh=new FalsoHost{Mesa=raiz+"\\m2"};Directory.CreateDirectory(hh.Mesa+"\\menu");
Action<string,Action<Janela>> foto=(nome,ac)=>{using(var j=new Janela(m,hh)){j.StartPosition=FormStartPosition.Manual;j.Location=new Point(-5000,-5000);j.ShowInTaskbar=false;j.Show();ac(j);for(int i=0;i<30;i++){Application.DoEvents();System.Threading.Thread.Sleep(10);}using(var b=new Bitmap(j.Width,j.Height)){j.DrawToBitmap(b,new Rectangle(0,0,b.Width,b.Height));b.Save(a[3]+"\\"+nome+".png");}
j.Pronto(true);j.Close();}};
foto("1",j=>j.Aba(false));foto("2",j=>j.Aba(true));foto("3",j=>j.PerguntarSteam(true));foto("4",j=>{j.Aba(true);j.Trabalhando(true);});foto("5",j=>{j.Aba(false);j.Pronto(true);});foto("6",j=>{j.Aba(true);j.Pronto(true);});m.Host="26.1.2.3";m.Executar(true,false);m.E=new Mod.EstadoDoHost{Aberto=true,Sala="0042"};foto("7",j=>j.Aba(false));m.E=new Mod.EstadoDoHost();foto("11",j=>j.Aba(false));m.E=new Mod.EstadoDoHost{Aberto=true};foto("12",j=>j.Aba(false));hh.Instalar(raiz+"\\Jogos");foto("8",j=>{});foto("9",j=>j.PerguntarRemover());foto("10",j=>{j.Aba(false);j.Erro(true,new Aviso("A pasta D:\\Jogos\\RE-Nascido já tem outras coisas dentro e eu não vou mexer nela. Escolha outro lugar."));});
{string d=raiz+"\\Jogos\\Uma pasta com nome comprido\\Resident Evil Re-Verse";Directory.CreateDirectory(d);File.WriteAllText(d+"\\re_chunk_000.pak","x");File.WriteAllText(d+"\\Reverse.exe","x");m.UsarPasta(d);m.Host="26.1.2.3";m.Executar(true,false);foto("13",j=>j.Aba(false));foto("14",j=>j.Aba(true));}
{var im=Enumerable.Range(1,14).Select(i=>Image.FromFile(a[3]+"\\"+i+".png")).ToArray();int w=im[0].Width,h=im[0].Height;Console.WriteLine(w+"x"+h);using(var b=new Bitmap(w*2,h*7)){using(var g=Graphics.FromImage(b))for(int i=0;i<14;i++)g.DrawImage(im[i],new Rectangle(i%2*w,i/2*h,w,h));b.Save(a[3]+"\\todas.png");}}
return ruim;}}
