# RE:NASCIDO: contexto do projeto

Este arquivo reúne o contexto para quem nunca viu o projeto. O histórico completo está em `ANOTACOES.md`; onde os dois diferem, vale este.

## O projeto
O servidor oficial do Resident Evil Re:Verse (Steam 1236300, build 11027038) foi desligado. O RE:NASCIDO é um programa só, o `RE-NASCIDO.exe`: launcher, servidor local, mod visual, instalação e atualização, para jogar contra bots ou com amigos em uma rede comum (Radmin VPN, outra VPN ou a de casa). É um projeto de fã, mantido pela equipe do RE:NASCIDO. O código é aberto, com licença MIT (`codigo/LICENSE`, que precisa continuar no repositório e dentro do programa).

Responda em português do Brasil, em linguagem simples.

## Como funciona
- O jogo aceita outro servidor pela opção de inicialização da Steam: `/Rebe/HjmUriStr:http://<ip>:5080`. Nenhum arquivo original do jogo muda, e ele abre pela Steam normalmente.
- Origem do jogo: Steam ou Externo (a pessoa aponta a pasta). No Externo, o programa é aberto direto, com a mesma opção. Ele é reconhecido pelo `re_chunk_000.pak` ao lado e pelo texto `HjmUriStr` dentro do exe, porque o nome pode ser outro. Ver `internal/setup/source.go`.
- `RE-Nascido.exe` é o launcher, uma janela nativa do Windows, com o servidor dentro (TCP 5080 e UDP 5070). Fechar o launcher fecha o servidor. Não existe página web: a porta 5090 só serve para uma segunda abertura trazer a janela que já está aberta para a frente.
- Modo bots: escuta só em 127.0.0.1. Modo amigos: escuta também no IP deste PC na rede escolhida. Os launchers se acham pela porta 5071 (`internal/door`): UDP para procurar e HTTP para pedir para entrar. Cada pessoa tem uma chave Ed25519; o host aceita uma vez, e só o endereço de quem foi aceito fala com o servidor do jogo.
- Firewall: o próprio programa cria as regras (TCP porta do jogo e 5071, UDP 5070 e 5071), só para ele, só para redes locais e faixas de VPN. Pede administrador uma vez, e as regras ficam até a remoção.
- Instalação: o arquivo baixado se copia para `%LOCALAPPDATA%\Programs\RE-Nascido` (`internal/setup/program*.go` e `cmd/re-nascido/install_windows.go`) e abre a cópia. A pasta só é usada ou apagada se tiver a marca `instalado-pelo-RE-NASCIDO.txt`. Ao lado de `config/templates` ele não se instala: roda ali mesmo.
- Atualização: `internal/update`. A versão é a constante `Version`; a release precisa ter a tag `v<Version>` e o arquivo `RE-NASCIDO.exe`. O SHA-256 publicado pelo GitHub é conferido. Só versões finais são oferecidas: rascunhos, pré-lançamentos e tags com sufixo (`-rc1`) são ignorados. Passos em `docs/publicar-uma-versao.md`; `.github/workflows/conferir-release.yml` acusa marcação errada.
- Mod visual: um arquivo novo, `re_chunk_000.pak.patch_001.pak`, ao lado do original.

## Onde está cada coisa
- `codigo`: servidor, bots e launcher, em Go.
  - `internal/launcher`: a interface inteira, desenhada com Direct2D e DirectWrite, no estilo dos menus do Resident Evil Requiem. `title_windows.go`: menu e estado do servidor. `pages_windows.go`: preparar, jogar com bots, hospedar e entrar. `options_windows.go`: as três abas de Opções, Avançado e a dificuldade com o ajuste fino embaixo. `friends_windows.go`: a lista de amigos. `won_windows.go`: as conquistas. `actions_windows.go`: os botões e as perguntas. `words.go`: textos em português, inglês e espanhol. `fonts_windows.go` e `fonts/`: as fontes livres embutidas no exe, com as licenças. `lang.go`: tradução do que o `internal/panel` responde (texto novo lá precisa entrar aqui).
  - `internal/art`: lê os fundos do jogo instalado, na hora de abrir, e desenha as pinceladas e riscos. Nenhuma imagem do jogo vai no exe nem no repositório; sem o jogo, o fundo fica liso. `internal/pak`: leitor do `re_chunk_000.pak`. `internal/win`: chamadas COM.
  - `internal/panel`: o que o launcher faz. `panel.go`: ações. `online.go`: hospedar e pedidos. `guest.go`: procurar e entrar. `roster.go`: quem já foi aceito (`config/amigos.json`). `program.go`: preparar, atualizar e remover. `elevate_windows.go`: firewall. `conta.go`: "Conta no máximo", nas duas origens (no Externo, o save é procurado na pasta escolhida ou, com a emulação Goldberg, em `%APPDATA%\GSE Saves`; ver `internal/setup/extsave.go`). `check.go`: botão "Testar tudo". `overlay.go`: o que o painel do F8 mostra e pode fazer. O que o painel escreve em português passa por `Say` antes de aparecer fora do launcher.
  - `internal/setup`: jogo, atalhos, instalação. `find.go`: procura o jogo na primeira vez. `visual.go`: põe e tira o mod visual. `visualmake.go`: monta o visual no PC, a partir do `re_chunk_000.pak` da pessoa (logo do título, carimbo nas telas de carregamento e de resultado). `visualtext.go`: as frases, em inglês e português, e a troca nos textos do jogo. `bc.go`: leitura e compressão das imagens (BC1 e BC7). O exe só leva `marca.bin.gz`, feito da nossa logo; nada do jogo vai no exe nem no repositório. Mudou o que a montagem gera: mude `visualVersion`, e o teste com `RENASCIDO_JOGO=<pasta do jogo>` avisa (`realLook`). `steamoption.go`: tira da Steam o endereço que as versões antigas gravavam.
  - `internal/navmake`: monta no PC da pessoa as grades de caminho dos bots (`data/nav`), a partir do `re_chunk_000.pak`. O programa só leva a lista de quais arquivos do jogo têm o chão de cada mapa. Os testes que usam os mapas de verdade são pulados onde eles não existem, como no GitHub: rode `RENASCIDO_JOGO=<pasta> go test ./internal/navmake` e os testes no PC.
  - `internal/overlay`: a janela por cima do jogo (F8) e os avisos rápidos. Win32 puro, sem tocar no processo do jogo. `texts.go`: os textos nos três idiomas; os nomes dos menus são os do próprio jogo. A tecla usa um gancho de teclado (`WH_KEYBOARD_LL`), porque o jogo não deixa a tecla registrada passar, e só vale com o jogo na frente.
  - `internal/server`: liga e desliga o servidor. `internal/httpapi`: login e API, com controle de acesso (`access.go`), o endereço `/re-nascido` (servidor aberto e código da sala, para o programa dos amigos) e registro sem segredos (`privacy.go`). `internal/lobby`: salas e fila. Com amigos, a Partida Padrão espera quem hospeda e todos os aceitos com o jogo aberto (`identity.go`, `awaited`). `internal/signaling`: UDP/DTLS. `internal/bots` e `internal/brain`: bots. `internal/save`: formato do save (`tree.go`) e os itens que a loja vende por pontos (`items.go`). `internal/achievements`: as 12 conquistas. Na Steam, uma segunda cópia do próprio exe, que abre e fecha em segundos, fala com a `steam_api64.dll` do jogo, porque a Steam mostra o jogo como aberto enquanto ela existir; no Externo, um arquivo no formato do Goldberg.
  - `docs/`: protocolo e engenharia reversa.
- `mod-visual/fonte/pecas.js`: refaz `codigo/internal/setup/marca.bin.gz` a partir da logo: `node pecas.js ../../logo/RE-NASCIDO-logo-branca.png ../../codigo/internal/setup/marca.bin.gz`. Precisa do ffmpeg no PATH e não usa o jogo. Outra versão do ffmpeg muda alguns bytes: confira o visual no jogo e atualize `realLook`.
- `ferramentas/gerar-marca.ps1`: refaz todos os ícones a partir da logo do jogo, `logo/RE-NASCIDO-logo-branca.png`. É a única logo do projeto; não crie outra versão dela.
- `ferramentas/gerar-icone.js <ico> <syso>`: refaz `cmd/re-nascido/icone_windows_amd64.syso`.
- `banner/`: a equipe ainda não escolheu entre o `verde` e o `vermelho`. Os outros dois são uma versão desenhada anterior.

## Compilar e testar
- Tudo de uma vez: `powershell -ExecutionPolicy Bypass -File montar-tudo.ps1` (precisa do Go, ver `README.md`). Resultado em `prontos/`.
- Só o servidor, no Git Bash: `. ferramentas/go-env.sh; cd codigo; go vet ./... && go test -count=1 ./internal/... && go build -trimpath -ldflags '-H windowsgui' -o RE-Nascido.exe ./cmd/re-nascido`
- Testar o painel sem mexer no que a pessoa usa: copie o exe e `config/templates` para uma pasta vazia e rode `RE-Nascido.exe --port 5191`. Com `--no-window` ele roda sem janela.
- Conferir os fundos: `RENASCIDO_JOGO=<pasta do jogo> go test ./internal/art`.
- Teste opcional com um save de verdade: use uma cópia e a variável `RENASCIDO_SAVE=<cópia>`.
- `serve --listen` e o modo amigos fazem o Windows mostrar avisos: avise a pessoa antes.
- Compilar com `-buildvcs=false` (os scripts já usam) dá o mesmo exe em qualquer PC com o mesmo Go.

## Decisões da equipe
- Nome RE:NASCIDO em tudo que aparece, e "Painel no jogo" para a janela do F8. Nomes internos não mudam: `RE-Nascido.exe`, a pasta do programa e o prefixo `RE-Nascido: ` das regras do firewall, ou quem já usa perde a instalação. Estilo dos menus do Resident Evil Requiem: preto e branco, com o vermelho só na logo. Sem nome de pessoa no mod, nos programas nem nos documentos.
- Abrir o atalho abre só o launcher; o jogo abre por **Jogar com bots**, **Abrir servidor e jogar** ou quando o host aceita.
- Tudo fica no launcher, nada fora dele (decisão de 26/12/2026). Opções tem três abas (Jogo, Bots, Sistema); o que quase ninguém usa vai para Avançado. Com amigos, o caminho principal é a Partida Padrão, sem senha; a sala com senha é opcional. Ninguém digita IP: o campo de endereço só aparece quando a busca não acha ninguém.
- Nada de janela de PowerShell ou de console aparecendo para a pessoa.
- Um arquivo só para baixar, o `RE-NASCIDO.exe`. Nada de .bat nem de zip.
- O projeto aceita o jogo da Steam ou de uma pasta escolhida, pelo seletor de origem (decisão de 24/12/2026, no lugar de "só Steam"). O seletor só acha e abre o programa que já está na pasta: não contorna proteção, não mexe nos arquivos originais nem na `steam_api64.dll`, e o projeto continua sem distribuir arquivos do jogo.
- Segurança muito rigorosa. Código de terceiros é lido antes de rodar, e o resultado é contado à pessoa. Não usar binários prontos.

## Limites combinados
- O Passe Premium e os 8 pacotes de visuais (`DLC_00_Pass`, `DLC_01` a `DLC_08_Skin`) são liberados para todo mundo. Decisão de quem mantém o projeto (27/12/2026): a Capcom tirou tudo da loja, e não dá mais para comprar. A liberação é feita no PC de cada pessoa, com os arquivos do jogo dela. Cada um tem a sua opção em Opções > Jogo (29/12/2026), e os dois vêm ligados.
- Nenhum arquivo do jogo no repositório nem nas releases. Os banners usam arte do jogo e as imagens de `docs/midia` mostram o jogo, por decisão de quem mantém o projeto (29/12/2026). A Steam continua funcionando normalmente. Guardar cópia de qualquer arquivo original antes de alterar.
- Instalação sem administrador. Só baixa a atualização, e só depois do clique da pessoa. Pergunta antes de fechar a Steam.
- Antivírus: nunca pedir para liberar, criar exceção ou restaurar da quarentena. Se acusar, parar, avisar e corrigir o que o programa faz. Em 21/12/2026 o Defender acusou uma versão antiga (`Behavior:Win32/DefenseEvasion.A!ml`); o servidor em processo separado e o PowerShell oculto saíram por causa disso.
- Não colocar no repositório nem nas releases: IPs, listas de jogadores, saves, registros, caminhos com nome de usuário.

## O que já funcionou no jogo
Login, partida com bots, partida com um amigo pelo Radmin (cerca de 1 minuto, em 21/12/2026) e a logo na tela inicial.

## O que falta conferir no jogo
- Origem Externo com o jogo de verdade: login, partida com bots e com amigos. Só foi testada com um programa de mentira.
- RC3: partida com bots entre dois PCs de verdade; conquistas em um perfil da Steam; itens da loja depois da "Conta no máximo"; Ctrl+V na tela de senha.
- "Conta no máximo" dentro do jogo, na origem Steam: só foi testado em cópias do save. No Externo com Goldberg já foi conferido no jogo. Pode liberar duas conquistas.
- Relógio da partida com outra duração (1.0.0, `internal/keeper/clock.go`): com um amigo em outro PC de verdade, que tem de ver o mesmo tempo. Com bots, com amigo (dois jogos no mesmo PC) e na sala com senha já foi visto. No registro deve aparecer "the next round lasts" e "the game's own clock counts it".
- Fácil, Médio e Difícil novos (1.0.0): só medidos em simulação.
- Visual montado no PC (1.0.0) numa instalação nova; a troca do visual antigo pelo novo já foi vista no jogo em 29/12/2026.
- Instalação, atualização e remoção no PC de outra pessoa.
- Painel do F8 e avisos em tela cheia e em janela sem bordas. Em janela, com o jogo de verdade, já funcionam.

## Ideias guardadas
Perfis de partida. Aviso na tela de quem conecta, só pelo servidor: o primeiro teste não deu certo (ver `ANOTACOES.md`), e a função está desligada.
