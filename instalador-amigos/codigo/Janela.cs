// RE:NASCIDO - a janela do instalador. Aqui só tem aparência e botões; o que muda no PC está em Mod.cs.
using System;
using System.Drawing;
using System.Drawing.Drawing2D;
using System.Drawing.Imaging;
using System.Drawing.Text;
using System.Reflection;
using System.Runtime.InteropServices;
using System.Threading;
using System.Windows.Forms;

#if HOSPEDAR
[assembly: AssemblyTitle("Hospedar RE-NASCIDO")]
#else
[assembly: AssemblyTitle("Instalar Mod RE-NASCIDO")]
#endif
[assembly: AssemblyProduct("RE:NASCIDO")]
[assembly: AssemblyDescription("Mod de fã para Resident Evil Re:Verse. Sem ligação com a Capcom.")]
[assembly: AssemblyCompany("Projeto de fã RE:NASCIDO")]
[assembly: AssemblyVersion("8.0.0.0")]

// Campo de texto que aceita colar o convite inteiro: ele fica só com o IP.
class CampoIp : TextBox
{
    public bool SoIp = true;                                  // na aba Hospedar o campo guarda uma pasta
    protected override void WndProc(ref Message m)
    {
        if (m.Msg == 0x302 && SoIp)                                   // colar
        {
            string achado = null;
            try { achado = Mod.AcharHost(Clipboard.GetText()); } catch { }
            if (achado != null) { Text = achado; SelectionStart = achado.Length; return; }
        }
        base.WndProc(ref m);
    }
}

class Janela : Form
{
    static readonly Color Fundo = Color.FromArgb(11, 10, 10), Texto = Color.FromArgb(236, 232, 228),
        Fraco = Color.FromArgb(168, 160, 154), Linha = Color.FromArgb(81, 72, 69),
        Alerta = Color.FromArgb(233, 182, 90),
        Marca = Color.FromArgb(198, 0, 43), MarcaClara = Color.FromArgb(224, 4, 52);

    readonly Mod mod;
    readonly float escala;
    readonly Label titulo = new Label(), texto = new Label(), rodape = new Label(), rotulo = new Label(), dica = new Label();
    readonly CampoIp campo = new CampoIp();
    readonly LinkLabel meuIp = new LinkLabel();                // o IP desta pessoa, que o host precisa colocar na lista
    readonly Panel moldura = new Panel();
    readonly Button principal = new Button(), segundo = new Button(), escolher = new Button(), abaJogar = new Button(), abaHost = new Button();
    readonly Label rotuloOrigem = new Label(), ondeJogo = new Label();
    readonly Button daSteam = new Button(), externo = new Button(); // de onde vem o jogo
    readonly Hospedar host;
    bool querHospedar;
    string ip = "", pastaEscolhida = Hospedar.Sugestao();
    readonly Panel barra = new Panel();
    readonly System.Windows.Forms.Timer relogio = new System.Windows.Forms.Timer();
    Action aoPrincipal, aoSegundo;
    float andar;
    bool trabalhando;
    readonly System.Windows.Forms.Timer vigia = new System.Windows.Forms.Timer(); // na tela de jogar, olha o servidor do host
    Mod.EstadoDoHost estado;                                  // nulo enquanto não respondeu
    bool telaJogar, perguntando, abriu, tecla;
    IntPtr antes;                                             // a janela que estava na frente: o jogo

    int E(float v) { return (int)Math.Round(v * escala); }

    public Janela(Mod m, Hospedar h)
    {
        mod = m;
        host = h;
        using (Graphics g = CreateGraphics()) escala = g.DpiX / 96f;
        AutoScaleMode = AutoScaleMode.None;
        Text = Hospedar.Disponivel ? "Hospedar RE:NASCIDO" : "Instalar Mod RE:NASCIDO";
        FormBorderStyle = FormBorderStyle.FixedSingle;
        MaximizeBox = false;
        StartPosition = FormStartPosition.CenterScreen;
        ClientSize = new Size(E(640), E(572));
        BackColor = Fundo;
        ForeColor = Texto;
        DoubleBuffered = true;
        Icon = new Icon(Recurso("icone.ico"));
        BackgroundImage = PintarFundo();

        Rotulo(titulo, 39, 212, 552, 40, Fonte("Bahnschrift SemiBold Condensed", 20f), Texto);
        Rotulo(texto, 41, 252, 560, 84, Fonte("Segoe UI", 11f), Color.FromArgb(205, 199, 194));
        Rotulo(rodape, 41, 540, 552, 20, Fonte("Segoe UI", 8.5f), Fraco);
        rodape.Text = "Projeto de fã, sem ligação com a Capcom.";

        Rotulo(rotulo, 41, 312, 200, 20, Fonte("Segoe UI", 10f), Texto);
        rotulo.BringToFront();                                // o texto de cima é mais alto e o cobria
        moldura.SetBounds(E(44), E(336), E(250), E(40));
        moldura.BackColor = Color.FromArgb(28, 25, 25);
        moldura.Paint += delegate(object o, PaintEventArgs a)
        {
            using (var p = new Pen(campo.Focused ? Texto : Linha)) a.Graphics.DrawRectangle(p, 0, 0, moldura.Width - 1, moldura.Height - 1);
        };
        campo.BorderStyle = BorderStyle.None;
        campo.BackColor = moldura.BackColor;
        campo.ForeColor = Texto;
        campo.Font = Fonte("Segoe UI", 13f);
        campo.SetBounds(E(12), (moldura.Height - campo.PreferredHeight) / 2, moldura.Width - E(24), campo.PreferredHeight);
        campo.GotFocus += delegate { moldura.Invalidate(); };
        campo.LostFocus += delegate { moldura.Invalidate(); };
        campo.TextChanged += delegate { Dica(null); if (telaJogar) { estado = null; Jogar(); } };
        moldura.Click += delegate { campo.Focus(); };
        moldura.Controls.Add(campo);
        Controls.Add(moldura);
        Rotulo(dica, 307, 338, 296, 40, Fonte("Segoe UI", 9.5f), Fraco);
        dica.TextAlign = ContentAlignment.MiddleLeft;
        Rotulo(meuIp, 41, 380, 556, 22, Fonte("Segoe UI", 9.5f), Texto);
        meuIp.LinkColor = Texto;
        meuIp.ActiveLinkColor = MarcaClara;
        meuIp.LinkClicked += delegate
        {
            try { Clipboard.SetText(mod.MeuRadmin()); MeuIp("Copiado. Agora mande para o host."); } catch { }
        };

        vigia.Interval = 4000;
        vigia.Tick += delegate { Perguntar(); };

        barra.SetBounds(E(44), E(366), E(552), E(4));
        barra.BackColor = Color.FromArgb(45, 40, 38);
        barra.Visible = false;
        barra.Paint += delegate(object o, PaintEventArgs a)
        {
            float w = barra.Width * 0.3f, x = (barra.Width + w) * andar - w;
            using (var b = new SolidBrush(Marca)) a.Graphics.FillRectangle(b, x, 0, w, barra.Height);
        };
        Controls.Add(barra);
        relogio.Interval = 16;
        relogio.Tick += delegate { andar = (andar + 0.011f) % 1f; barra.Invalidate(); };

        Botao(principal, true);
        Botao(segundo, false);
        principal.Click += delegate { aoPrincipal(); };
        segundo.Click += delegate { aoSegundo(); };
        FormClosing += delegate(object o, FormClosingEventArgs a)
        {
            if (trabalhando && a.CloseReason == CloseReason.UserClosing) a.Cancel = true; // não parar no meio
        };
        Botao(escolher, false);
        escolher.Text = "Escolher";
        escolher.SetBounds(E(488), E(336), E(108), E(40));
        escolher.Click += delegate { EscolherPasta(); };
        foreach (Button b in new[] { abaJogar, abaHost })
        {
            bool hospedar = b == abaHost;
            Botao(b, false);
            b.Text = hospedar ? "HOSPEDAR" : "JOGAR";
            b.Font = Fonte("Bahnschrift SemiBold Condensed", 14f);
            b.FlatAppearance.BorderSize = 0;
            b.AccessibleRole = AccessibleRole.PageTab;
            b.SetBounds(E(hospedar ? 174 : 44), E(148), E(130), E(40));
            b.Click += delegate { Aba(hospedar); };
        }

        Rotulo(rotuloOrigem, 41, 492, 110, 20, Fonte("Segoe UI", 10f), Texto);
        rotuloOrigem.Text = "Origem do jogo";
        Rotulo(ondeJogo, 332, 484, 266, 36, Fonte("Segoe UI", 9f), Fraco);
        ondeJogo.TextAlign = ContentAlignment.MiddleLeft;
        ondeJogo.AutoEllipsis = true;                         // o caminho inteiro aparece ao passar o mouse
        foreach (Button b in new[] { daSteam, externo })
        {
            bool fora = b == externo;
            Botao(b, false);
            b.Text = fora ? "Externo" : "Steam";
            b.Font = Fonte("Segoe UI", 10f);
            b.AccessibleName = "Origem do jogo: " + b.Text;
            b.SetBounds(E(fora ? 240 : 152), E(486), E(82), E(32));
            b.Click += delegate { Origem(fora); };
        }

        ip = mod.HostAtual();
        bool servidor = host.Instalada() != null;
        querHospedar = Hospedar.Disponivel;
        if (servidor && ip == "127.0.0.1") ip = "";
        // Quem acabou de copiar o convite não precisa colar: o IP já aparece no campo, para a pessoa conferir.
        if (ip == "") try { ip = Mod.HostColado(Clipboard.GetText(), mod.MeuRadmin()) ?? ""; } catch { }
        Inicio();
    }

    // ---------- As telas ----------
    public void Inicio()
    {
        string pasta = host.Instalada();
        if (querHospedar && pasta != null)
            Tela("O servidor já está neste PC", "Atualizar mantém a sua lista de jogadores e os seus ajustes.\nRemover tira só o servidor. O mod do jogo fica.",
                "ATUALIZAR SERVIDOR", delegate { Comecar(true); }, "Remover servidor", PerguntarRemover);
        else if (querHospedar)
            Tela("Hospedar as partidas", "Instala o RE:NASCIDO, que abre o servidor no seu PC, e o mod no jogo.\nO pessoal entra pela mesma rede do Radmin VPN, usando o seu IP.",
                "INSTALAR SERVIDOR", delegate { Comecar(true); }, "Sair", Close);
        else if (mod.Instalado())
            Tela("Pronto para jogar", "", "JOGAR", delegate { }, "Remover mod", delegate { Comecar(false); });
        else
            Tela("Jogar no servidor de alguém", "Coloca o visual do RE:NASCIDO no Re:Verse e liga o jogo no servidor do host.\nNas próximas vezes, abra este programa e clique em JOGAR.",
                "INSTALAR MOD", delegate { Comecar(true); }, "Sair", Close);
        abaJogar.Visible = abaHost.Visible = Hospedar.Disponivel;
        rotulo.Visible = moldura.Visible = dica.Visible = true;
        escolher.Visible = querHospedar && pasta == null;
        PintarAbas();
        PintarOrigem();
        rotulo.Text = !querHospedar ? "IP do host" : pasta != null ? "Pasta onde o servidor está" : "Pasta onde o servidor vai ficar";
        campo.AccessibleName = rotulo.Text;
        campo.SoIp = !querHospedar;
        campo.MaxLength = querHospedar ? 200 : 22;
        campo.ReadOnly = querHospedar && pasta != null;
        rotulo.Width = E(400);
        moldura.Width = E(querHospedar ? (pasta != null ? 552 : 436) : 250);
        campo.Width = moldura.Width - E(24);
        campo.Text = querHospedar ? pasta ?? pastaEscolhida : ip;
        Dica(null);
        if (querHospedar) return;
        MeuIp(null);
        if (!mod.Instalado()) { ActiveControl = campo; campo.SelectAll(); return; }
        telaJogar = true;
        estado = null;
        Jogar();
        ActiveControl = principal;
        Perguntar();
        vigia.Start();
    }
    // A tela de quem já tem o mod: um botão para jogar e, em cima dele, como está o servidor do host.
    void Jogar()
    {
        string certo = Mod.HostCerto(campo.Text);
        bool igual = certo != null && certo == mod.HostAtual(), pronto = igual && mod.Atualizado();
        principal.Text = pronto ? "JOGAR" : "ATUALIZAR MOD";
        aoPrincipal = pronto ? (Action)AbrirJogo : delegate { Comecar(true); };
        titulo.Text = estado != null && estado.Sala != "" ? "Código da sala: " + estado.Sala : abriu && pronto ? "Abrindo o jogo" : "Pronto para jogar";
        string linha = certo == null ? "Coloque o IP do host e clique em ATUALIZAR MOD."
            : !igual ? "O host mudou. Clique em ATUALIZAR MOD para o jogo usar este IP."
            : !pronto ? "Falta colocar o visual do RE:NASCIDO no jogo. Clique em ATUALIZAR MOD."
            : estado == null ? "Procurando o servidor do host."
            : !estado.Aberto ? "O servidor do host não respondeu. Ele ainda não abriu, ou o seu IP não está na lista dele."
            : estado.Sala != "" ? "O servidor está aberto. No jogo, entre na sala privada com este código."
            : "O servidor do host está aberto. Quando ele criar a sala, o código aparece aqui.";
        texto.Text = linha;
        if (tecla) dica.Text = "Com o jogo aberto, F8 mostra esta janela por cima dele. F8 de novo volta ao jogo.";
    }
    void Perguntar()
    {
        Tecla(mod.JogoAberto());
        if (perguntando || !telaJogar) return;
        string host = campo.Text;
        if (Mod.HostCerto(host) == null) return;
        perguntando = true;
        ThreadPool.QueueUserWorkItem(delegate
        {
            Mod.EstadoDoHost e = mod.Olhar(host);
            try
            {
                BeginInvoke((Action)delegate
                {
                    perguntando = false;
                    if (telaJogar && campo.Text == host) { estado = e; Jogar(); }
                });
            }
            catch (InvalidOperationException) { perguntando = false; } // a janela ainda não abriu, ou já fechou
        });
    }

    // ---------- F8: esta janela por cima do jogo ----------
    // O Windows avisa quando a tecla é apertada. Ela só é nossa com o jogo aberto, e nada entra no processo do jogo.
    const int IdTecla = 1, AvisoTecla = 0x312, F8 = 0x77;
    [DllImport("user32.dll")] static extern bool RegisterHotKey(IntPtr h, int id, uint juntas, uint tecla);
    [DllImport("user32.dll")] static extern bool UnregisterHotKey(IntPtr h, int id);
    [DllImport("user32.dll")] static extern IntPtr GetForegroundWindow();
    [DllImport("user32.dll")] static extern bool SetForegroundWindow(IntPtr h);
    void Tecla(bool querer)
    {
        if (querer == tecla) return;
        if (querer) tecla = RegisterHotKey(Handle, IdTecla, 0x4000, F8);  // se outro programa já usa, fica sem
        else { UnregisterHotKey(Handle, IdTecla); tecla = TopMost = abriu = false; }
        if (telaJogar) Jogar();
    }
    protected override void WndProc(ref Message m)
    {
        if (m.Msg == AvisoTecla && m.WParam.ToInt32() == IdTecla)
        {
            IntPtr frente = GetForegroundWindow();
            if (frente == Handle)
            {
                TopMost = false;
                SendToBack();
                if (antes != IntPtr.Zero) SetForegroundWindow(antes);
            }
            else
            {
                antes = frente;
                if (WindowState == FormWindowState.Minimized) WindowState = FormWindowState.Normal;
                TopMost = true;
                Activate();
                SetForegroundWindow(Handle);
            }
            return;
        }
        base.WndProc(ref m);
    }
    public void Aba(bool hospedar)
    {
        Guardar();
        querHospedar = hospedar;
        Inicio();
    }
    void Guardar()                                            // lembra o que foi digitado ao trocar de aba ou de tela
    {
        if (!moldura.Visible) return;
        if (!querHospedar) ip = campo.Text;
        else if (!campo.ReadOnly) pastaEscolhida = campo.Text;
    }
    void Dica(string erro)
    {
        dica.ForeColor = erro != null ? Alerta : Fraco;
        dica.SetBounds(E(querHospedar ? 41 : 307), E(querHospedar ? 380 : 338), E(querHospedar ? 556 : 296), E(querHospedar ? 20 : 40));
        dica.Text = erro ?? (querHospedar ? (campo.ReadOnly ? "" : "Pode ser qualquer pasta deste PC. Não precisa ser a pasta do jogo.") : "É o IP do Radmin de quem abre o servidor. Quem te convidou manda para você.");
    }
    void MeuIp(string aviso)
    {
        string meu = mod.MeuRadmin();
        meuIp.Text = aviso ?? (meu == "" ? "O Radmin VPN não está ligado neste PC. Ligue e entre na rede do host." : "Seu IP: " + meu + "  (clique para copiar e mande para o host)");
        meuIp.ForeColor = meu == "" ? Alerta : Fraco;
        meuIp.LinkArea = aviso != null || meu == "" ? new LinkArea(0, 0) : new LinkArea(8, meu.Length);
        meuIp.Visible = true;
    }
    void EscolherPasta()
    {
        using (var d = new FolderBrowserDialog())
        {
            d.Description = "Escolha onde o servidor vai ficar. Pode ser qualquer lugar deste PC, não precisa ser a pasta do jogo. Uma pasta RE-Nascido é criada ali.";
            if (d.ShowDialog(this) == DialogResult.OK) campo.Text = Hospedar.Completar(d.SelectedPath);
        }
    }
    // Troca a origem do jogo. Clicar de novo em Externo escolhe outra pasta. Nada é instalado nem removido aqui.
    void Origem(bool fora)
    {
        Guardar();
        try
        {
            if (!fora) mod.UsarSteam();
            else using (var d = new FolderBrowserDialog())
            {
                d.Description = "Escolha a pasta do Resident Evil Re:Verse. É a que tem o arquivo re_chunk_000.pak.";
                d.ShowNewFolderButton = false;
                if (mod.Externo != null) d.SelectedPath = System.IO.Path.GetDirectoryName(mod.Externo);
                if (d.ShowDialog(this) != DialogResult.OK) return;
                mod.UsarPasta(d.SelectedPath);
            }
            string salvo = mod.HostAtual();
            if (salvo != "" && salvo != "127.0.0.1") ip = salvo;
            Inicio();
        }
        catch (Exception e) { Tela("Não deu para trocar a origem", Explicar(e), fora ? "ESCOLHER OUTRA PASTA" : "TENTAR DE NOVO", delegate { Origem(fora); }, "Voltar", Inicio); }
    }
    void PintarOrigem()
    {
        string jogo = mod.Externo;
        rotuloOrigem.Visible = ondeJogo.Visible = daSteam.Visible = externo.Visible = true;
        ondeJogo.Text = jogo ?? "O jogo instalado pela Steam.";
        foreach (Button b in new[] { daSteam, externo })
        {
            bool ativa = (b == externo) == (jogo != null);
            b.BackColor = ativa ? Color.FromArgb(120, 0, 28) : Fundo;
            b.FlatAppearance.BorderColor = ativa ? MarcaClara : Linha;
        }
    }
    void Comecar(bool instalar)
    {
        Guardar();
        if (instalar && !querHospedar && Mod.HostCerto(ip) == null)
        {
            Inicio();
            Dica("Confira o IP. São quatro números separados por ponto, começando com 26.");
            return;
        }
        mod.Host = querHospedar ? "127.0.0.1" : ip;           // quem hospeda joga no servidor do próprio PC
        mod.AntesDaSteam = null;
        try
        {
            if (instalar && querHospedar)
            {
                string pasta = host.Conferir(host.Instalada() ?? pastaEscolhida);
                mod.AntesDaSteam = delegate { mod.Passo("Guardando o servidor na pasta escolhida"); host.Instalar(pasta); };
            }
            if (mod.PrecisaFecharSteam(instalar)) PerguntarSteam(instalar);
            else Trabalhar(instalar, false);
        }
        catch (Exception e) { Erro(instalar, e); }
    }
    public void PerguntarSteam(bool instalar)
    {
        Tela("Posso fechar a Steam?", "Ela precisa estar fechada para " + (instalar ? "guardar" : "tirar") + " o endereço do servidor.\nDownloads param por um instante. No final, a Steam abre de novo sozinha.",
            instalar ? "FECHAR E INSTALAR" : "FECHAR E REMOVER", delegate { Trabalhar(instalar, true); }, "Agora não", Inicio);
    }
    public void PerguntarRemover()
    {
        Tela("Remover o servidor?", "A lista de jogadores e os ajustes do servidor também são apagados.\nO mod continua no jogo. Para tirar o mod, use a aba Jogar.",
            "REMOVER SERVIDOR", delegate
            {
                try { host.Remover(); pastaEscolhida = Hospedar.Sugestao(); Tela("Servidor removido", "O programa, os ajustes e os atalhos foram apagados.", "FECHAR", Close, null, null); }
                catch (Exception e) { Tela("Não deu para remover", Explicar(e), "TENTAR DE NOVO", PerguntarRemover, "Voltar", Inicio); }
            }, "Voltar", Inicio);
    }
    public void Trabalhando(bool instalar)
    {
        Tela(instalar ? "Instalando" : "Removendo", "Começando", null, null, null, null);
        trabalhando = barra.Visible = true;
        relogio.Start();
    }
    void Trabalhar(bool instalar, bool podeFechar)
    {
        Trabalhando(instalar);
        mod.Passo = delegate(string s) { BeginInvoke((Action)delegate { if (trabalhando) texto.Text = s; }); };
        var t = new Thread(delegate()
        {
            Exception erro = null;
            try { mod.Executar(instalar, podeFechar); } catch (Exception e) { erro = e; }
            BeginInvoke((Action)delegate { if (erro == null) Pronto(instalar); else Erro(instalar, erro); });
        });
        t.IsBackground = false;
        t.Start();
    }
    public void Pronto(bool instalar)
    {
        if (!instalar)
            Tela("Mod removido", "O jogo voltou ao visual original e não procura mais o servidor do host.", "FECHAR", Close, null, null);
        else if (querHospedar)
            Tela("Servidor instalado", "Para hospedar, abra o atalho Hospedar RE-Nascido, na área de trabalho.\nO seu IP, para mandar ao pessoal, fica na aba Jogadores." +
                (mod.OutroModNoLugar ? " Já existia outro mod visual no jogo, então o nosso visual ficou de fora." : ""),
                "ABRIR O RE:NASCIDO", delegate { try { host.AbrirPrograma(); Close(); } catch (Exception e) { Erro(true, e); } }, "Fechar", Close);
        else if (mod.OutroModNoLugar)
            Tela("Servidor ligado, visual não", "Já existe outro mod visual no jogo e eu não mexi nele.\nO servidor já está gravado. Clique em JOGAR para abrir o jogo.", "JOGAR", AbrirJogo, "Fechar", Close);
        else
            Tela("Mod instalado", "Deixe o Radmin VPN ligado, na mesma rede do host, e clique em JOGAR.\nDepois esta janela mostra o código da sala.", "JOGAR", AbrirJogo, "Fechar", Close);
    }
    // A janela continua aberta: ela mostra o código da sala e, com o jogo aberto, aparece com F8.
    void AbrirJogo() { try { mod.AbrirJogo(); abriu = true; Inicio(); } catch (Exception e) { Erro(true, e); } }
    static string Explicar(Exception e) { return e is Aviso ? e.Message : "Aconteceu um erro que eu não esperava: " + e.Message; }
    public void Erro(bool instalar, Exception e)
    {
        Tela(instalar ? "Não deu para instalar" : "Não deu para remover", Explicar(e),
            "TENTAR DE NOVO", delegate { Comecar(instalar); }, "Voltar", Inicio);
    }

    void Tela(string t, string d, string p, Action ap, string s, Action sg)
    {
        telaJogar = false;
        vigia.Stop();
        trabalhando = barra.Visible = rotulo.Visible = moldura.Visible = dica.Visible = meuIp.Visible = escolher.Visible = abaJogar.Visible = abaHost.Visible = false;
        rotuloOrigem.Visible = ondeJogo.Visible = daSteam.Visible = externo.Visible = false;
        relogio.Stop();
        titulo.Text = t;
        texto.Text = d;
        principal.Visible = p != null;
        segundo.Visible = s != null;
        principal.Text = p ?? "";
        segundo.Text = s ?? "";
        aoPrincipal = ap;
        aoSegundo = sg;
        if (p != null) { AcceptButton = principal; ActiveControl = principal; }
    }

    // ---------- Aparência ----------
    static System.IO.Stream Recurso(string nome) { return Assembly.GetExecutingAssembly().GetManifestResourceStream(nome); }
    static Font Fonte(string nome, float pt)
    {
        var f = new Font(nome, pt);
        return f.Name == nome ? f : new Font("Segoe UI Semibold", pt * 0.9f); // se faltar no Windows da pessoa
    }
    void Rotulo(Label l, int x, int y, int w, int h, Font f, Color c)
    {
        l.SetBounds(E(x), E(y), E(w), E(h));
        l.Font = f;
        l.ForeColor = c;
        l.BackColor = Color.Transparent;
        l.UseMnemonic = false;
        Controls.Add(l);
    }
    void PintarAbas()
    {
        foreach (Button b in new[] { abaJogar, abaHost })
        {
            bool ativa = (b == abaHost) == querHospedar;
            b.BackColor = ativa ? Marca : Color.FromArgb(30, 16, 18);
            b.FlatAppearance.MouseOverBackColor = ativa ? Marca : Color.FromArgb(56, 24, 30);
            b.ForeColor = ativa ? Color.White : Color.FromArgb(205, 199, 194);
        }
    }
    void Botao(Button b, bool cheio)
    {
        b.FlatStyle = FlatStyle.Flat;
        b.UseVisualStyleBackColor = false;
        b.Cursor = Cursors.Hand;
        b.ForeColor = cheio ? Color.White : Texto;
        b.BackColor = cheio ? Marca : Fundo;
        b.FlatAppearance.BorderColor = cheio ? Marca : Linha;
        b.FlatAppearance.MouseOverBackColor = cheio ? MarcaClara : Color.FromArgb(34, 30, 29);
        b.FlatAppearance.MouseDownBackColor = cheio ? Color.FromArgb(160, 0, 35) : Color.FromArgb(45, 40, 38);
        b.Font = cheio ? Fonte("Bahnschrift SemiBold Condensed", 17f) : Fonte("Segoe UI", 10.5f);
        b.SetBounds(E(cheio ? 44 : 310), E(410), E(cheio ? 250 : 150), E(54));
        Controls.Add(b);
    }
    Bitmap PintarFundo()
    {
        var bmp = new Bitmap(ClientSize.Width, ClientSize.Height, PixelFormat.Format32bppPArgb);
        using (Graphics g = Graphics.FromImage(bmp))
        {
            g.Clear(Fundo);
            using (var topo = new LinearGradientBrush(new Rectangle(0, 0, bmp.Width, E(188)), Color.FromArgb(52, 6, 14), Color.FromArgb(20, 14, 14), 0f))
                g.FillRectangle(topo, 0, 0, bmp.Width, E(188));
            var acaso = new Random(7);                        // grão leve, igual ao do painel
            using (var grao = new SolidBrush(Color.FromArgb(9, 255, 240, 230)))
                for (int i = 0; i < 5200; i++) g.FillRectangle(grao, acaso.Next(bmp.Width), acaso.Next(E(188)), E(1), E(1));
            using (var b = new SolidBrush(Marca)) g.FillRectangle(b, 0, E(188), bmp.Width, E(3));
            g.InterpolationMode = InterpolationMode.HighQualityBicubic;
            g.PixelOffsetMode = PixelOffsetMode.HighQuality;
            using (Image logo = Image.FromStream(Recurso("logo.png")))
                g.DrawImage(logo, new Rectangle(E(44), E(26), E(366), E(366f * logo.Height / logo.Width)));
        }
        return bmp;
    }

    [DllImport("dwmapi.dll")] static extern int DwmSetWindowAttribute(IntPtr h, int atributo, ref int valor, int tamanho);
    protected override void OnHandleCreated(EventArgs e)
    {
        base.OnHandleCreated(e);
        int sim = 1;
        try { DwmSetWindowAttribute(Handle, 20, ref sim, 4); } catch { } // barra de título escura
    }

    [STAThread]
    static void Main()
    {
        Application.EnableVisualStyles();
        Application.SetCompatibleTextRenderingDefault(false);
        Application.Run(new Janela(new Mod(), new Hospedar()));
    }
}
