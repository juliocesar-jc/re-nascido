# RE:NASCIDO: contexto do projeto

Este arquivo reúne o contexto para quem nunca viu o projeto. O histórico completo está em `ANOTACOES.md`; onde os dois diferem, vale este.

## O projeto
O servidor oficial do Resident Evil Re:Verse (Steam 1236300, build 11027038) foi desligado. O RE:NASCIDO é um servidor local com painel, mais um mod visual e dois instaladores, para jogar contra bots ou com amigos pelo Radmin VPN. É um projeto de fã, mantido pela equipe do RE:NASCIDO, feito a partir do reverse-offline de Ryan6795. O crédito a ele fica em destaque no README, no `readme.txt`, no painel e em cada release.

Responda em português do Brasil, em linguagem simples.

## Como funciona
- O jogo aceita outro servidor pela opção de inicialização da Steam: `/Rebe/HjmUriStr:http://<ip>:5080`. Nenhum arquivo original do jogo muda, e ele abre pela Steam normalmente.
- Origem do jogo: Steam ou Externo (a pessoa aponta a pasta). No Externo, o programa é aberto direto, com a mesma opção. Ele é reconhecido pelo `re_chunk_000.pak` ao lado e pelo texto `HjmUriStr` dentro do exe, porque o nome pode ser outro. Ver `internal/setup/source.go` e `AcharPrograma` em `Mod.cs`: a regra é a mesma nos dois, mantenha assim.
- `RE-Nascido.exe` é o launcher, uma janela nativa do Windows, com o servidor dentro (TCP 5080 e UDP 5070). Fechar o launcher fecha o servidor. Não existe página web: a porta 5090 só serve para uma segunda abertura trazer a janela que já está aberta para a frente.
- Modo bots: escuta só em 127.0.0.1. Modo amigos: escuta também no IP do Radmin, só para os IPs da lista, com regras temporárias no Firewall do Windows (pede administrador uma vez; o próprio programa cria e tira as regras, sem PowerShell).
- Mod visual: um arquivo novo, `re_chunk_000.pak.patch_001.pak`, ao lado do original.

## Onde está cada coisa
- `terceiros/reverse-offline`: servidor e painel, em Go. Base: https://github.com/Ryan6795/reverse-offline, commit 675d4a0, MIT. O primeiro commit deste repositório é essa base (sem a DLL pronta); o segundo traz as nossas mudanças, então `git diff` entre os dois mostra o que é nosso.
  - `internal/launcher`: a interface inteira, desenhada com Direct2D e DirectWrite, no estilo dos menus do Resident Evil Requiem. `title_windows.go`: menu e estado do servidor. `options_windows.go`: as opções. `actions_windows.go`: os botões e as perguntas. `words.go`: textos em português, inglês e espanhol. `fonts_windows.go` e `fonts/`: as fontes livres embutidas no exe, com as licenças. `lang.go`: tradução do que o `internal/panel` responde (texto novo lá precisa entrar aqui).
  - `internal/art`: lê os fundos do jogo instalado, na hora de abrir, e desenha as pinceladas e riscos. Nenhuma imagem do jogo vai no exe nem no repositório; sem o jogo, o fundo fica liso. `internal/pak`: leitor do `re_chunk_000.pak`. `internal/win`: chamadas COM.
  - `internal/panel`: o que o launcher faz. `panel.go`: ações. `online.go` e `elevate_windows.go`: modo amigos e firewall. `conta.go`: "Conta no máximo", nas duas origens (no Externo, o save é procurado na pasta escolhida ou, com a emulação Goldberg, em `%APPDATA%\GSE Saves`; ver `internal/setup/extsave.go`). `check.go`: botão "Testar tudo". `overlay.go`: o que o overlay mostra e pode fazer.
  - `internal/overlay`: a janela por cima do jogo (F8) e os avisos rápidos. Win32 puro, sem tocar no processo do jogo. A tecla usa um gancho de teclado (`WH_KEYBOARD_LL`), porque o jogo não deixa a tecla registrada passar, e só vale com o jogo na frente.
  - `internal/server`: liga e desliga o servidor. `internal/httpapi`: login e API, com controle de acesso (`access.go`), o endereço `/re-nascido` (servidor aberto e código da sala, para o programa dos amigos) e registro sem segredos (`privacy.go`). `internal/lobby`: salas. `internal/signaling`: UDP/DTLS. `internal/bots` e `internal/brain`: bots. `internal/save`: formato do save.
  - `docs/`: protocolo e engenharia reversa, do autor original.
- `instalador-amigos/codigo`: `Mod.cs` (o que muda no PC), `Host.cs` (hospedar), `Janela.cs` (aparência, tela de jogar e F8 dos amigos), `montar.ps1`, `teste/`. `logo.pak.gz` é o mod visual pronto, compactado com gzip.
- `mod-visual/fonte/montar.js`: refaz o `logo.pak` (depois compacte em `logo.pak.gz`): `node montar.js <re_chunk_000.pak do jogo> <../../logo/RE-NASCIDO-logo-branca.png> <saida.pak>`. Só lê o arquivo do jogo.
- `ferramentas/gerar-marca.ps1`: refaz todos os ícones a partir da logo do jogo, `logo/RE-NASCIDO-logo-branca.png`. É a única logo do projeto; não crie outra versão dela.
- `ferramentas/gerar-icone.js <ico> <syso>`: refaz `cmd/reverse-offline/icone_windows_amd64.syso`.
- `banner/`: a equipe ainda não escolheu entre o `verde` e o `vermelho`. Os outros dois são uma versão desenhada anterior.

## Compilar e testar
- Tudo de uma vez: `powershell -ExecutionPolicy Bypass -File montar-tudo.ps1` (precisa do Go, ver `README.md`). Resultado em `prontos/`.
- Só o servidor, no Git Bash: `. ferramentas/go-env.sh; cd terceiros/reverse-offline; go vet ./... && go test -count=1 ./internal/... && go build -trimpath -ldflags '-H windowsgui' -o RE-Nascido.exe ./cmd/reverse-offline`
- Testar o painel sem mexer no que a pessoa usa: copie o exe e `config/templates` para uma pasta vazia e rode `RE-Nascido.exe --port 5191`. Com `--no-window` ele roda sem janela.
- Conferir os fundos: `RENASCIDO_JOGO=<pasta do jogo> go test ./internal/art`.
- Teste opcional com um save de verdade: use uma cópia e a variável `RENASCIDO_SAVE=<cópia>`.
- `serve --listen` e o modo amigos fazem o Windows mostrar avisos: avise a pessoa antes.
- Compilar com `-buildvcs=false` (os scripts já usam) dá o mesmo exe em qualquer PC com o mesmo Go.

## Decisões da equipe
- Nome RE:Nascido em tudo que aparece. Estilo dos menus do Resident Evil Requiem: preto e branco, com o vermelho só na logo. Sem nome de pessoa no mod, nos programas nem nos documentos.
- Abrir o atalho abre só o launcher; o jogo só abre pelo menu Jogar.
- A aba da lista se chama Jogadores e não tem botão de jogar.
- Nada de janela de PowerShell ou de console aparecendo para a pessoa.
- Nada de .bat para mandar aos amigos: instalador com janela e logo.
- Instalador sem o IP de ninguém: a pessoa cola o IP do host. Uma pasta só, `Instalar RE-NASCIDO`, com "Instalar Mod" (só jogar, sem o servidor), "Hospedar" e um `readme.txt` com os passos mínimos.
- O projeto aceita o jogo da Steam ou de uma pasta escolhida, pelo seletor de origem (decisão de 24/12/2026, no lugar de "só Steam"). O seletor só acha e abre o programa que já está na pasta: não contorna proteção, não mexe nos arquivos originais nem na `steam_api64.dll`, e o projeto continua sem distribuir arquivos do jogo.
- Segurança muito rigorosa. Código de terceiros é lido antes de rodar, e o resultado é contado à pessoa. Não usar binários prontos.

## Limites combinados
- Não simular a posse de DLC. O Passe Premium e os 8 pacotes de visuais (`DLC_00_Pass`, `DLC_01` a `DLC_08_Skin`) são conferidos na Steam pelo jogo, por isso não há botão para eles.
- A Steam e a verificação de posse continuam funcionando normalmente. Guardar cópia de qualquer arquivo original antes de alterar.
- Instalador: sem administrador, sem baixar nada, pergunta antes de fechar a Steam, código legível no repositório.
- Antivírus: nunca pedir para liberar, criar exceção ou restaurar da quarentena. Se acusar, parar, avisar e corrigir o que o programa faz. Em 21/12/2026 o Defender acusou uma versão antiga (`Behavior:Win32/DefenseEvasion.A!ml`); o servidor em processo separado e o PowerShell oculto saíram por causa disso.
- Não colocar no repositório nem nos zips: IPs, listas de jogadores, saves, registros, caminhos com nome de usuário.

## O que já funcionou no jogo
Login, partida com bots, partida com um amigo pelo Radmin (cerca de 1 minuto, em 21/12/2026) e a logo na tela inicial.

## O que falta conferir no jogo
- Origem Externo com o jogo de verdade: login, partida com bots e com amigos. Só foi testada com um programa de mentira.
- Partida de 5 minutos com bots até o fim, depois da correção em `internal/bots/hostbot.go` (`roundSync`).
- Modo amigos com a janela nova do firewall.
- "Conta no máximo" dentro do jogo, na origem Steam: só foi testado em cópias do save. No Externo com Goldberg já foi conferido no jogo. Pode liberar duas conquistas.
- Visual do carregamento, do resultado e as mensagens (versão 4 do mod).
- Os instaladores no PC de outra pessoa.
- Overlay (F8), avisos e código da sala com o jogo de verdade. Só foram testados com uma janela de mentira chamada Reverse.exe. Conferir em tela cheia e em janela sem bordas.

## Ideias guardadas
Perfis de partida. Aviso na tela de quem conecta, só pelo servidor: o primeiro teste não deu certo (ver `ANOTACOES.md`), e a função está desligada.
