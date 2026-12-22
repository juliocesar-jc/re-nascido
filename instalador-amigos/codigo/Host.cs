// RE:NASCIDO - a parte de hospedar: guarda o programa do servidor numa pasta que a pessoa escolhe e cria os atalhos.
// Não pede administrador, não abre portas e não liga o servidor. Quem liga é a pessoa, dentro do RE:NASCIDO.
using System;
using System.Diagnostics;
using System.IO;
using System.IO.Compression;
using System.Linq;
using System.Reflection;
using Microsoft.Win32;

class Hospedar
{
    // São dois programas feitos do mesmo código. Só o "Hospedar RE-NASCIDO" leva o servidor dentro.
    public static readonly bool Disponivel = Assembly.GetExecutingAssembly().GetManifestResourceInfo("servidor.gz") != null;
    public const string Programa = "RE-Nascido.exe", Atalho = "Hospedar RE-Nascido.lnk", NomePasta = "RE-Nascido";
    const string Marca = "instalado-pelo-RE-NASCIDO.txt";     // mostra que a pasta é deste instalador
    // Tudo o que o programa cria na pasta dele. Ao remover, só isto é apagado.
    static readonly string[] Arquivos = { Programa, "LICENCAS.txt", Marca }, Pastas = { "config", "data", "logs" };
    const string Progresso = "conta-guardada";                // o save que a pessoa guardou com "Conta no máximo": nunca é apagado
    static readonly string[] Modelos = { "host.json", "bot-hosts.json" };

    // Onde a pessoa instalou da última vez. É o único dado que o instalador guarda no registro do Windows.
    const string Chave = @"Software\RE-NASCIDO";
    protected virtual string LerPasta()
    {
        using (RegistryKey k = Registry.CurrentUser.OpenSubKey(Chave)) return k == null ? null : k.GetValue("PastaDoHost") as string;
    }
    protected virtual void GravarPasta(string pasta)
    {
        if (pasta == null) { Registry.CurrentUser.DeleteSubKeyTree(Chave, false); return; }
        using (RegistryKey k = Registry.CurrentUser.CreateSubKey(Chave)) k.SetValue("PastaDoHost", pasta);
    }

    // A pasta onde o servidor está instalado, ou nulo.
    public string Instalada()
    {
        try
        {
            string p = LerPasta();
            return !string.IsNullOrEmpty(p) && File.Exists(Path.Combine(p, Marca)) ? p : null;
        }
        catch { return null; }
    }
    public static string Sugestao()
    {
        return Path.Combine(Environment.GetFolderPath(Environment.SpecialFolder.LocalApplicationData), "Programs", NomePasta);
    }
    // A pessoa escolhe "D:\Jogos" e o servidor vai para "D:\Jogos\RE-Nascido", sem se misturar com outras coisas.
    public static string Completar(string escolhida)
    {
        string p = escolhida.Trim().TrimEnd('\\');
        return Path.GetFileName(p).Equals(NomePasta, StringComparison.OrdinalIgnoreCase) ? p : p + "\\" + NomePasta;
    }

    // Confere a pasta antes de mudar qualquer coisa. Devolve o caminho completo.
    public string Conferir(string pasta)
    {
        string p;
        try
        {
            p = Path.GetFullPath(pasta.Trim());
            if (!Path.IsPathRooted(pasta.Trim()) || p.StartsWith(@"\\")) throw new ArgumentException();
        }
        catch (Exception) { throw new Aviso("Esse caminho não serve. Clique em Escolher e aponte uma pasta deste PC."); }
        p = Completar(p);
        // Quem removeu e quer instalar de novo pode ter o progresso guardado do jogo ainda ali: isso não atrapalha.
        if (Directory.Exists(p) && Directory.EnumerateFileSystemEntries(p).Any(x => Path.GetFileName(x) != Progresso) && !File.Exists(Path.Combine(p, Marca)))
            throw new Aviso("A pasta " + p + " já tem outras coisas dentro e eu não vou mexer nela. Escolha outro lugar.");
        string outra = Instalada();
        if (outra != null && !outra.Equals(p, StringComparison.OrdinalIgnoreCase))
            throw new Aviso("O servidor já está em " + outra + ". Para mudar de pasta, remova primeiro.");
        Fechado(p);
        return p;
    }
    protected virtual bool Rodando(string exe)
    {
        foreach (Process x in Process.GetProcessesByName(Path.GetFileNameWithoutExtension(exe)))
            try { if (x.MainModule.FileName.Equals(exe, StringComparison.OrdinalIgnoreCase)) return true; } catch { }
        return false;
    }
    void Fechado(string pasta)
    {
        if (Rodando(Path.Combine(pasta, Programa))) throw new Aviso("O RE:NASCIDO está aberto. Feche a janela dele e tente de novo.");
    }

    static void Tirar(string recurso, string destino)
    {
        using (Stream s = Assembly.GetExecutingAssembly().GetManifestResourceStream(recurso))
        using (Stream de = recurso.EndsWith(".gz") ? new GZipStream(s, CompressionMode.Decompress) : s)
        using (Stream para = File.Create(destino)) de.CopyTo(para);
    }
    // Instala ou atualiza. A lista de jogadores e os ajustes de quem já usava ficam como estão.
    public void Instalar(string pasta)
    {
        string p = Conferir(pasta), exe = Path.Combine(p, Programa), modelos = Path.Combine(p, "config", "templates");
        try
        {
            Directory.CreateDirectory(p);
            File.WriteAllText(Path.Combine(p, Marca), "Esta pasta foi criada pelo instalador do RE:NASCIDO. Para remover, use o instalador.\r\n", System.Text.Encoding.UTF8);
            GravarPasta(p);
            Directory.CreateDirectory(modelos);               // com esta pasta ao lado, o programa guarda tudo aqui
            foreach (string m in Modelos) Tirar(m, Path.Combine(modelos, m));
            Tirar("LICENCAS.txt", Path.Combine(p, "LICENCAS.txt"));
            try { Tirar("servidor.gz", exe + ".novo"); File.Delete(exe); File.Move(exe + ".novo", exe); }
            finally { File.Delete(exe + ".novo"); }
        }
        catch (UnauthorizedAccessException) { throw new Aviso("O Windows não deixa gravar em " + p + ". Escolha outra pasta."); }
        foreach (string l in Atalhos()) CriarAtalho(l, exe);
    }

    // ---------- Atalhos ----------
    protected virtual string[] Lugares()
    {
        return new[] { Environment.GetFolderPath(Environment.SpecialFolder.DesktopDirectory), Environment.GetFolderPath(Environment.SpecialFolder.Programs) };
    }
    string[] Atalhos() { return Lugares().Select(d => Path.Combine(d, Atalho)).ToArray(); }
    static object Abrir(string lnk)                           // usa o próprio Windows (WScript.Shell) para ler e criar atalhos
    {
        Type t = Type.GetTypeFromProgID("WScript.Shell");
        return t.InvokeMember("CreateShortcut", BindingFlags.InvokeMethod, null, Activator.CreateInstance(t), new object[] { lnk });
    }
    static void Por(object o, string nome, object valor) { o.GetType().InvokeMember(nome, BindingFlags.SetProperty, null, o, new[] { valor }); }
    static void CriarAtalho(string lnk, string exe)
    {
        object a = Abrir(lnk);
        Por(a, "TargetPath", exe);
        Por(a, "WorkingDirectory", Path.GetDirectoryName(exe));
        Por(a, "IconLocation", exe + ",0");
        Por(a, "Description", "Abre o RE:NASCIDO para hospedar partidas");
        Por(a, "WindowStyle", 7);                             // a janela preta do servidor começa minimizada
        a.GetType().InvokeMember("Save", BindingFlags.InvokeMethod, null, a, null);
    }
    static bool ApontaPara(string lnk, string exe)
    {
        object a = Abrir(lnk);
        return exe.Equals(a.GetType().InvokeMember("TargetPath", BindingFlags.GetProperty, null, a, null) as string, StringComparison.OrdinalIgnoreCase);
    }

    // ---------- Remover ----------
    public void Remover()
    {
        string p = Instalada();
        if (p == null) return;
        Fechado(p);
        string exe = Path.Combine(p, Programa);
        // Também o "RE-Nascido.lnk", que o próprio painel pode ter criado. Atalho que aponta para outro lugar fica.
        foreach (string d in Lugares())
            foreach (string n in new[] { Atalho, "RE-Nascido.lnk" })
            {
                string l = Path.Combine(d, n);
                if (File.Exists(l) && ApontaPara(l, exe)) File.Delete(l);
            }
        foreach (string x in Pastas) if (Directory.Exists(Path.Combine(p, x))) Directory.Delete(Path.Combine(p, x), true);
        foreach (string x in Arquivos) File.Delete(Path.Combine(p, x));
        if (!Directory.EnumerateFileSystemEntries(p).Any()) Directory.Delete(p); // sobrou algo da pessoa: a pasta fica
        GravarPasta(null);
    }
    public void AbrirPrograma()
    {
        string p = Instalada();
        if (p != null) Process.Start(new ProcessStartInfo(Path.Combine(p, Programa)) { WorkingDirectory = p, WindowStyle = ProcessWindowStyle.Minimized });
    }
}
