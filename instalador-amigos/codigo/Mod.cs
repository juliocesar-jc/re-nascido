// RE:NASCIDO - o que o instalador faz de verdade. A parte da janela está em Janela.cs.
// São duas coisas: põe o visual do RE:NASCIDO na pasta do jogo (dois arquivos novos) e escreve o endereço
// do host, que a pessoa digita, na opção de inicialização do jogo na Steam. Nenhum IP vem dentro do programa.
// Se a pessoa apontar a pasta do jogo (origem Externo), a Steam não é usada: o endereço fica guardado no registro do
// Windows e vai junto quando o jogo é aberto por aqui.
// Não pede administrador e não altera nenhum arquivo original do jogo. A única conversa pela rede é com o servidor
// do host, para saber se ele está aberto e qual é o código da sala.
using System;
using System.Collections.Generic;
using System.Diagnostics;
using System.IO;
using System.IO.Compression;
using System.Linq;
using System.Net;
using System.Net.NetworkInformation;
using System.Reflection;
using System.Text;
using System.Text.RegularExpressions;
using System.Threading;
using Microsoft.Win32;

// Problema explicado em português para quem está instalando.
class Aviso : Exception { public Aviso(string texto) : base(texto) { } }

class Mod
{
    public const string Versao = "7";                         // versão do visual: só muda quando o logo.pak.gz muda
    const string Jogo = "1236300";                            // número do Re:Verse na Steam
    const string Opcao = "/Rebe/HjmUriStr:";                  // opção do próprio jogo que diz qual servidor usar
    public const string Pacote = "re_chunk_000.pak.patch_001.pak"; // imagens e textos novos, com o nome que o jogo procura
    public const string Marca = "RE-NASCIDO-visual.txt";      // mostra que o visual foi posto por este mod
    static readonly Encoding Latin1 = Encoding.GetEncoding(28591); // lê e grava o arquivo da Steam sem mudar nenhum outro byte

    public Action<string> Passo = delegate { };               // avisa a janela do que está acontecendo
    public bool OutroModNoLugar;                              // já havia um mod de outra pessoa: o visual ficou de fora

    // ---------- 1. Achar a Steam e o jogo ----------
    protected virtual string LerSteam()
    {
        return Registry.GetValue(@"HKEY_CURRENT_USER\Software\Valve\Steam", "SteamPath", null) as string;
    }
    string Steam()
    {
        string p = LerSteam();
        if (string.IsNullOrEmpty(p)) throw new Aviso("Não achei a Steam neste PC.");
        return p.Replace('/', '\\').TrimEnd('\\');
    }
    // ---------- A origem do jogo: Steam ou uma pasta escolhida ----------
    const string Pak = "re_chunk_000.pak", NaSteam = "Reverse.exe";
    // Guarda um valor em HKEY_CURRENT_USER\Software\RE-NASCIDO. Nulo apaga, e a chave some quando fica vazia.
    const string Chave = @"Software\RE-NASCIDO";
    public static string LerNota(string nome)
    {
        using (RegistryKey k = Registry.CurrentUser.OpenSubKey(Chave)) return k == null ? null : k.GetValue(nome) as string;
    }
    public static void Anotar(string nome, string valor)
    {
        bool vazia;
        using (RegistryKey k = Registry.CurrentUser.CreateSubKey(Chave))
        {
            if (valor == null) k.DeleteValue(nome, false); else k.SetValue(nome, valor);
            vazia = k.ValueCount == 0 && k.SubKeyCount == 0;
        }
        if (vazia) Registry.CurrentUser.DeleteSubKey(Chave, false);
    }
    // "JogoExterno" é o programa do jogo na pasta escolhida (o painel também lê); "HostExterno" é o endereço do host.
    protected virtual string LerAnotado(string nome) { return LerNota(nome); }
    protected virtual void Gravar(string nome, string valor) { Anotar(nome, valor); }

    // O programa do jogo na pasta escolhida, ou nulo quando o jogo é o da Steam.
    public string Externo { get { string p = LerAnotado("JogoExterno"); return string.IsNullOrEmpty(p) ? null : p; } }
    public void UsarSteam() { Fechado(); Gravar("JogoExterno", null); }
    public void UsarPasta(string pasta) { Fechado(); Gravar("JogoExterno", AcharPrograma(pasta)); }

    // Reconhece o programa do jogo: Reverse.exe, ou o que tem dentro a opção de servidor do jogo. O nome pode ser qualquer um.
    public static string AcharPrograma(string pasta)
    {
        string p;
        try
        {
            p = Path.GetFullPath(pasta.Trim());
            if (!Path.IsPathRooted(pasta.Trim()) || p.StartsWith(@"\\")) throw new ArgumentException();
        }
        catch (Exception) { throw new Aviso("Escolha uma pasta deste PC."); }
        if (!File.Exists(Path.Combine(p, Pak))) throw new Aviso("Esta não é a pasta do jogo: falta o arquivo " + Pak + ".\nEscolha a pasta onde ele está.");
        string certo = Path.Combine(p, NaSteam);
        if (File.Exists(certo)) return certo;
        certo = Directory.GetFiles(p, "*.exe").OrderBy(x => x, StringComparer.OrdinalIgnoreCase).FirstOrDefault(TemOpcao);
        if (certo == null) throw new Aviso("Achei os arquivos do Re:Verse, mas nenhum programa que abra o jogo nesta pasta.");
        return certo;
    }
    static bool TemOpcao(string arquivo)
    {
        string procurado = Latin1.GetString(Encoding.Unicode.GetBytes("HjmUriStr")), resto = "";
        try
        {
            using (Stream s = File.OpenRead(arquivo))
            {
                var b = new byte[1 << 20];
                for (int n; (n = s.Read(b, 0, b.Length)) > 0;)
                {
                    string t = resto + Latin1.GetString(b, 0, n);
                    if (t.IndexOf(procurado, StringComparison.Ordinal) >= 0) return true;
                    resto = t.Substring(Math.Max(0, t.Length - procurado.Length + 1)); // pode estar partido entre duas leituras
                }
            }
        }
        catch (IOException) { }
        catch (UnauthorizedAccessException) { }
        return false;
    }
    // A pasta do jogo na origem escolhida, ou nulo.
    string Pasta()
    {
        string e = Externo;
        return e == null ? AcharJogo(Steam()) : File.Exists(e) ? Path.GetDirectoryName(e) : null;
    }
    void Fechado() { if (JogoAberto()) throw new Aviso("O jogo está aberto. Feche o jogo e tente de novo."); }

    static string AcharJogo(string steam)
    {
        var discos = new List<string> { steam };
        string lista = steam + @"\steamapps\libraryfolders.vdf";
        if (File.Exists(lista))
            foreach (Match m in Regex.Matches(File.ReadAllText(lista), "\"path\"\\s+\"([^\"]+)\""))
                discos.Add(m.Groups[1].Value.Replace(@"\\", @"\"));
        return discos.Select(d => d.TrimEnd('\\') + @"\steamapps\common\Resident Evil ReVerse")
                     .FirstOrDefault(p => File.Exists(p + @"\re_chunk_000.pak"));
    }
    protected virtual bool Aberto(string programa) { return Process.GetProcessesByName(programa).Length > 0; }

    // ---------- 2. O visual ----------
    protected virtual Stream AbrirPacote()                    // o pacote vai compactado dentro deste programa
    {
        return new GZipStream(Assembly.GetExecutingAssembly().GetManifestResourceStream("visual.gz"), CompressionMode.Decompress);
    }
    void PorVisual(string pasta)
    {
        string destino = pasta + "\\" + Pacote, marca = pasta + "\\" + Marca, novo = destino + ".novo";
        OutroModNoLugar = File.Exists(destino) && !File.Exists(marca);
        if (OutroModNoLugar) return;
        Passo("Colocando o visual do RE:NASCIDO no jogo");
        try
        {
            using (Stream de = AbrirPacote())
            using (Stream para = File.Create(novo)) de.CopyTo(para);
            File.WriteAllText(marca, "Visual do RE:NASCIDO instalado aqui. Versão " + Versao + ".\r\n", Encoding.UTF8);
            if (File.Exists(destino)) File.Delete(destino);
            File.Move(novo, destino);
        }
        finally { if (File.Exists(novo)) File.Delete(novo); }
    }
    void TirarVisual(string pasta)
    {
        if (!File.Exists(pasta + "\\" + Marca)) return;       // só apaga o que este mod colocou
        Passo("Tirando o visual do RE:NASCIDO");
        File.Delete(pasta + "\\" + Pacote);
        File.Delete(pasta + "\\" + Marca);
    }

    // ---------- 3. A opção de inicialização na Steam ----------
    class Lido { public int Apps = -1, Bloco = -1, Inicio, Fim, ValorInicio; public string Valor; }

    // Percorre o arquivo da Steam e diz onde está o bloco do jogo e a opção dele.
    static Lido Ler(string texto)
    {
        const string apps = "userlocalconfigstore/software/valve/steam/apps";
        const string estranho = "O arquivo da Steam está num formato que não conheço. Não mexi nele.";
        var r = new Lido();
        var caminho = new List<string>();
        string chave = null;
        int inicio = 0;
        foreach (Match m in Regex.Matches(texto, "\"((?:\\\\.|[^\"\\\\])*)\"|[{}]"))
        {
            if (m.Value == "{")
            {
                if (chave == null) throw new Aviso(estranho);
                caminho.Add(chave);
                chave = null;
                string aqui = string.Join("/", caminho).ToLowerInvariant();
                if (aqui == apps) r.Apps = m.Index + 1;
                if (aqui == apps + "/" + Jogo) r.Bloco = m.Index + 1;
            }
            else if (m.Value == "}")
            {
                if (caminho.Count == 0) throw new Aviso(estranho);
                caminho.RemoveAt(caminho.Count - 1);
                chave = null;
            }
            else if (chave == null) { chave = m.Groups[1].Value; inicio = m.Index; }
            else
            {
                if (chave.Equals("LaunchOptions", StringComparison.OrdinalIgnoreCase) &&
                    string.Join("/", caminho).ToLowerInvariant() == apps + "/" + Jogo)
                {
                    r.Inicio = inicio;
                    r.Fim = m.Index + m.Length;
                    r.ValorInicio = m.Groups[1].Index;
                    r.Valor = m.Groups[1].Value;
                }
                chave = null;
            }
        }
        if (caminho.Count != 0) throw new Aviso("O arquivo da Steam parece incompleto. Não mexi nele.");
        return r;
    }

    // Devolve o texto do arquivo com a opção nova. Com servidor nulo, só tira a nossa.
    static string Trocar(string texto, string servidor)
    {
        Lido b = Ler(texto);
        if (b.Valor != null)
        {
            // Tira só a nossa parte e guarda qualquer outra opção que a pessoa já usava.
            string resto = Regex.Replace(b.Valor, @"\s*" + Regex.Escape(Opcao) + @"\S*", "").Trim();
            string novo = servidor == null ? resto : (resto + " " + Opcao + servidor).Trim();
            if (novo == b.Valor) return texto;
            if (novo != "") return texto.Remove(b.ValorInicio, b.Valor.Length).Insert(b.ValorInicio, novo);
            int de = texto.LastIndexOf('\n', b.Inicio);       // ficou vazia: apaga a linha
            if (de < 0) de = b.Inicio;
            return texto.Remove(de, b.Fim - de);
        }
        if (servidor == null) return texto;
        string linha = "\n\t\t\t\t\t\t\"LaunchOptions\"\t\t\"" + Opcao + servidor + "\"";
        if (b.Bloco >= 0) return texto.Insert(b.Bloco, linha);
        if (b.Apps < 0) throw new Aviso("Não achei a lista de jogos no arquivo da Steam. Abra o jogo uma vez pela Steam e tente de novo.");
        const string t5 = "\n\t\t\t\t\t";
        return texto.Insert(b.Apps, t5 + "\"" + Jogo + "\"" + t5 + "{" + linha + t5 + "}");
    }

    // Uma pasta por conta que já entrou neste PC, a mais recente primeiro.
    static List<FileInfo> Contas(string steam)
    {
        var contas = new List<FileInfo>();
        if (Directory.Exists(steam + @"\userdata"))
            foreach (string d in Directory.GetDirectories(steam + @"\userdata"))
            {
                var f = new FileInfo(d + @"\config\localconfig.vdf");
                if (f.Exists) contas.Add(f);
            }
        return contas.OrderByDescending(c => c.LastWriteTimeUtc).ToList();
    }
    // Muda só nas contas que têm o jogo. Devolve cada arquivo com o texto novo.
    static Dictionary<string, string> Mudancas(string steam, string servidor)
    {
        List<FileInfo> contas = Contas(steam);
        if (contas.Count == 0)
        {
            if (servidor == null) return new Dictionary<string, string>();
            throw new Aviso("Não achei nenhuma conta da Steam neste PC. Entre na Steam uma vez e tente de novo.");
        }
        var textos = contas.ToDictionary(c => c.FullName, c => File.ReadAllText(c.FullName, Latin1));
        var alvo = contas.Where(c => Ler(textos[c.FullName]).Bloco >= 0).ToList();
        if (alvo.Count == 0 && servidor != null) alvo.Add(contas[0]);
        var r = new Dictionary<string, string>();
        foreach (FileInfo c in alvo)
        {
            string depois = Trocar(textos[c.FullName], servidor);
            if (depois != textos[c.FullName]) r[c.FullName] = depois;
        }
        return r;
    }
    void GravarOpcao(string steam, string servidor)
    {
        Passo(servidor == null ? "Tirando o servidor das opções do jogo" : "Ligando o jogo no servidor do host");
        foreach (var x in Mudancas(steam, servidor))
        {
            // Confere antes de gravar: relê o resultado e vê se a opção ficou como devia.
            string lida = Ler(x.Value).Valor ?? "";
            if (servidor == null ? lida.Contains(Opcao) : !(" " + lida + " ").Contains(" " + Opcao + servidor + " "))
                throw new Aviso("A conferência falhou. Não mexi no arquivo da Steam.");
            string novo = x.Key + ".novo-RE-NASCIDO";
            try
            {
                File.WriteAllText(novo, x.Value, Latin1);
                File.Replace(novo, x.Key, x.Key + ".antes-do-RE-NASCIDO"); // troca de uma vez só e guarda a cópia
            }
            finally { if (File.Exists(novo)) File.Delete(novo); }
        }
    }

    // ---------- 4. O endereço do servidor ----------
    public Action AntesDaSteam;                               // passo extra de quem hospeda: guardar o servidor na pasta
    public string Host = "";                                  // o que a pessoa escreveu no campo "IP do host"
    const string PortaPadrao = "5080";
    const string FormaIp = @"(26(?:\.\d{1,3}){3}|127\.0\.0\.1)(?::(\d{1,5}))?"; // só a rede do Radmin ou o próprio PC

    // Devolve "ip" ou "ip:porta", ou nulo se não for um endereço que o mod aceita.
    static string Conferir(Match m)
    {
        if (!m.Success || m.Groups[1].Value.Split('.').Any(n => int.Parse(n) > 255)) return null;
        string porta = m.Groups[2].Success ? m.Groups[2].Value : PortaPadrao;
        if (int.Parse(porta) < 1 || int.Parse(porta) > 65535) return null;
        return m.Groups[1].Value + (porta == PortaPadrao ? "" : ":" + porta);
    }
    public static string HostCerto(string texto) { return Conferir(Regex.Match(texto.Trim(), "^" + FormaIp + "$")); }
    // Acha o IP no meio de um texto colado, como o convite inteiro.
    public static string AcharHost(string texto) { return Conferir(Regex.Match(texto, @"(?<![\d.])" + FormaIp + @"(?![\d.]*\d)")); }

    // O mesmo, para o que a pessoa já tinha copiado. O IP dela não serve: é o que ela copiou para mandar ao host.
    public static string HostColado(string texto, string meu)
    {
        string achado = AcharHost(texto ?? "");
        return achado == null || achado.StartsWith("127.") || achado.Split(':')[0] == meu ? null : achado;
    }

    string Servidor() { return Servidor(Host); }
    string Servidor(string texto)
    {
        string host = HostCerto(texto);
        if (host == null) throw new Aviso("Confira o IP do host. Ele tem quatro números e começa com 26.");
        string[] p = host.Split(':');
        // No PC de quem hospeda, o jogo conversa com o servidor por dentro do próprio PC.
        if (MeusIps().Contains(p[0])) p[0] = "127.0.0.1";
        return "http://" + p[0] + ":" + (p.Length > 1 ? p[1] : PortaPadrao);
    }
    protected virtual IEnumerable<string> MeusIps()
    {
        try { return Dns.GetHostAddresses(Dns.GetHostName()).Select(a => a.ToString()).ToList(); } catch { return new string[0]; }
    }
    // O IP deste PC na rede do Radmin, para a janela mostrar. Vazio se o Radmin não estiver ligado. Só olha.
    public virtual string MeuRadmin()
    {
        try
        {
            foreach (NetworkInterface i in NetworkInterface.GetAllNetworkInterfaces())
                if (i.OperationalStatus == OperationalStatus.Up && (i.Name + i.Description).IndexOf("radmin", StringComparison.OrdinalIgnoreCase) >= 0)
                    foreach (UnicastIPAddressInformation a in i.GetIPProperties().UnicastAddresses)
                        if (HostCerto(a.Address.ToString()) != null) return a.Address.ToString();
        }
        catch { }
        return "";
    }
    // O host que já está gravado na Steam, para a janela mostrar. Vazio se não houver. Só olha.
    public string HostAtual()
    {
        try
        {
            if (Externo != null) return HostCerto(LerAnotado("HostExterno") ?? "") ?? "";
            foreach (FileInfo c in Contas(Steam()))
            {
                Match m = Regex.Match(Ler(File.ReadAllText(c.FullName, Latin1)).Valor ?? "", Regex.Escape(Opcao) + @"http://(\S+)");
                if (m.Success) return HostCerto(m.Groups[1].Value.TrimEnd('/')) ?? "";
            }
        }
        catch { }
        return "";
    }

    // ---------- O servidor do host está aberto? ----------
    public class EstadoDoHost { public bool Aberto; public string Sala = ""; }
    // Pergunta ao servidor do host. Só aceita dele um código de quatro números; o resto da resposta é ignorado.
    public virtual EstadoDoHost Olhar(string host)
    {
        var r = new EstadoDoHost();
        try
        {
            var p = (HttpWebRequest)WebRequest.Create(Servidor(host) + "/re-nascido");
            p.Proxy = null;
            p.AllowAutoRedirect = false;
            p.KeepAlive = false;
            p.Timeout = p.ReadWriteTimeout = 3000;
            using (WebResponse w = p.GetResponse())
            using (var s = new StreamReader(w.GetResponseStream(), Encoding.UTF8))
            {
                var b = new char[2048];
                int n = s.ReadBlock(b, 0, b.Length);
                r.Aberto = true;
                Match m = Regex.Match(new string(b, 0, n), "\"sala\"\\s*:\\s*\"(\\d{4})\"");
                if (m.Success) r.Sala = m.Groups[1].Value;
            }
        }
        catch (WebException e) { r.Aberto = e.Response != null; if (e.Response != null) e.Response.Close(); }
        catch (Exception) { }                                 // IP errado ou rede desligada: conta como fechado
        return r;
    }

    // ---------- 5. Fechar e abrir a Steam ----------
    // A Steam regrava esse arquivo quando fecha, então ela precisa estar fechada na hora da mudança.
    protected virtual void FecharSteam(string steam)
    {
        object jogo = Registry.GetValue(@"HKEY_CURRENT_USER\Software\Valve\Steam", "RunningAppID", 0);
        if (jogo is int && (int)jogo != 0) throw new Aviso("Tem um jogo da Steam aberto. Feche o jogo e tente de novo.");
        Passo("Fechando a Steam");
        Process.Start(steam + @"\steam.exe", "-shutdown");    // o mesmo que Steam > Sair
        for (int i = 0; i < 60; i++)
        {
            Thread.Sleep(1000);
            if (!Aberto("steam")) { Thread.Sleep(2000); return; }
        }
        throw new Aviso("A Steam não fechou. Feche pelo menu Steam > Sair e tente de novo.");
    }
    protected virtual void AbrirSteam(string steam)
    {
        Passo("Abrindo a Steam de novo");
        try { Process.Start(steam + @"\steam.exe"); } catch { }
    }

    // ---------- O que a janela usa ----------
    public void AbrirJogo() { Process.Start(Abertura()); }
    public ProcessStartInfo Abertura()
    {
        string e = Externo;
        if (e == null) return new ProcessStartInfo("steam://rungameid/" + Jogo); // o mesmo que clicar em Jogar
        if (!File.Exists(e)) throw new Aviso("O jogo não está mais em " + e + ".\nEscolha a pasta de novo.");
        return new ProcessStartInfo(e, Opcao + Servidor(HostAtual())) { WorkingDirectory = Path.GetDirectoryName(e) };
    }
    // Diz se alguma parte do mod já está neste PC. Só olha, não muda nada.
    public bool Instalado()
    {
        try
        {
            string pasta = Pasta();
            if (Externo != null) return LerAnotado("HostExterno") != null || (pasta != null && File.Exists(pasta + "\\" + Marca));
            string steam = Steam();
            return (pasta != null && File.Exists(pasta + "\\" + Marca)) || Mudancas(steam, null).Count > 0;
        }
        catch { return false; }
    }

    // O visual instalado é o deste programa? Se há outro mod no lugar, não há o que atualizar.
    public bool Atualizado()
    {
        try
        {
            string pasta = Pasta(), marca = pasta + "\\" + Marca;
            if (pasta == null) return false;
            return File.Exists(marca) ? File.ReadAllText(marca).Contains("Versão " + Versao + ".") : File.Exists(pasta + "\\" + Pacote);
        }
        catch { return false; }
    }
    public bool JogoAberto() { return Aberto(Path.GetFileNameWithoutExtension(Externo ?? NaSteam)); }

    // Diz se vai ser preciso fechar a Steam, para a janela perguntar antes. Também só olha.
    public bool PrecisaFecharSteam(bool instalar)
    {
        string steam = Preparar(instalar);
        if (steam == null) { if (instalar) Servidor(); return false; }
        return Mudancas(steam, instalar ? Servidor() : null).Count > 0 && Aberto("steam");
    }
    // Confere tudo antes de mudar qualquer coisa. Devolve a pasta da Steam, ou nulo quando ela não é usada.
    string Preparar(bool instalar)
    {
        if (Externo != null)
        {
            Fechado();
            if (instalar && Pasta() == null) throw new Aviso("O jogo não está mais na pasta escolhida. Em Origem do jogo, escolha a pasta de novo.");
            return null;
        }
        string steam = Steam();
        Fechado();
        if (instalar && AcharJogo(steam) == null) throw new Aviso("Não achei o Resident Evil Re:Verse. Instale o jogo pela Steam e tente de novo.");
        return steam;
    }

    public void Executar(bool instalar, bool podeFecharSteam)
    {
        try
        {
            string steam = Preparar(instalar), pasta = Pasta(), servidor = instalar ? Servidor() : null;
            if (AntesDaSteam != null) AntesDaSteam();
            if (steam == null)
            {
                if (pasta != null) { if (instalar) PorVisual(pasta); else TirarVisual(pasta); }
                Gravar("HostExterno", instalar ? servidor.Substring("http://".Length) : null);
                return;
            }
            bool mudar = Mudancas(steam, servidor).Count > 0, reabrir = false;
            try
            {
                if (mudar && Aberto("steam"))
                {
                    if (!podeFecharSteam) throw new Aviso("A Steam abriu agora há pouco. Tente de novo.");
                    reabrir = true;
                    FecharSteam(steam);
                }
                if (pasta != null) { if (instalar) PorVisual(pasta); else TirarVisual(pasta); }
                if (mudar) GravarOpcao(steam, servidor);
            }
            finally { if (reabrir && !Aberto("steam")) AbrirSteam(steam); }
        }
        catch (UnauthorizedAccessException) { throw new Aviso("O Windows não deixou gravar na pasta " + (Externo == null ? "da Steam" : "do jogo") + ". Confira se o antivírus bloqueou o instalador e tente de novo."); }
        catch (IOException e) { throw new Aviso("Não consegui gravar um arquivo. " + e.Message); }
    }
}
