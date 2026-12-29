# RE:Nascido: RE:Verse em servidor local

Diário do projeto, em ordem. Alguns arquivos e caminhos citados nas partes antigas não existem mais; o estado atual está em `CONTEXTO.md` e `README.md`.

## O que foi descoberto (21/12/2026)
- O aviso "Service for this title has ended" vem de um arquivo que a Capcom ainda publica:
  `https://hjm.rebe.capcom.com/systems/RVS-B-WW/40000/system.json`, com `"working_state": "end"`.
  A cópia que ficava em `referencia/` saiu do repositório em 29/12/2026.
- O próprio jogo aceita outro endereço por opção de inicialização: `/Rebe/HjmUriStr:http://<ip>:5080`.
  Nenhum arquivo do jogo foi alterado, e ele continua abrindo pela Steam.
- Versão instalada: build 11027038.

## O que funciona
- `servidor/servidor.js` (Node, sem dependências): login completo e notificações, só em 127.0.0.1.
- Teste de 21/12/2026: o jogo fez todo o login e depois pediu uma partida
  (`POST /v1/matchmaking/ticket`) e uma sala (`POST /v1/gameSession`), que o servidor recusa com 503.

## Servidor em uso (21/12/2026)
- Código em `codigo`. O .exe é sempre compilado aqui.
- Revisão: código lido por inteiro, sem malware, sem telemetria e sem downloads. Lê a memória do jogo, mas não escreve.
- Corrigido:
  - qualquer arquivo do PC podia ser lido pela rede (confirmado em teste no código original);
  - o log gravava o tíquete da Steam e os tokens;
  - o servidor escutava em todas as redes. Agora só em 127.0.0.1; para amigos, só pela aba Jogadores do painel;
  - limites de tamanho para pedidos HTTP e mensagens UDP; o botão de parar só encerra o próprio servidor.
- Fora da nossa versão: a DLL que bloqueia conquistas. Partidas com bots podem liberar conquistas na Steam.
- Compilar de novo (Git Bash, dentro de `codigo`):
  `. ../../ferramentas/go-env.sh && go test -count=1 ./internal/... && go build -trimpath -o RE-Nascido.exe ./cmd/re-nascido`
- Painel: http://127.0.0.1:5090. Portas do jogo: TCP 5080 e UDP 5070.
- Com bots ligados, cada pessoa cai numa partida separada na busca pública. Vale só para Jogar com bots; com a lista de amigos aberta, veja "Bots com amigos" no fim.

## Interface RE:Nascido (21/12/2026)
- Abrir pelo atalho `RE-Nascido` ou por `Abrir RE-Nascido.bat`: os dois abrem só o painel, e o botão Jogar liga o servidor e abre o jogo (pedido da equipe). O programa é `RE-Nascido.exe`.
- O painel é um arquivo só: `internal/panel/page.html`. Ele fica dentro do .exe, então mudou, precisa compilar.
- Estilo Resident Evil, sempre escuro, com o vermelho da logo. Linha do topo: vermelha e reta com o servidor desligado, verde e batendo com ele ligado.
- Ícone, informações do arquivo e manifesto: `logo/RE-NASCIDO.ico` vira `cmd/re-nascido/icone_windows_amd64.syso` com `node ferramentas/gerar-icone.js <ico> <syso> <versão de 4 números>` (a RC6 é 1.0.0.6), e o build embute sozinho. Gerar de novo a cada versão.
- Logos originais em `logo/`; o painel usa `internal/panel/logo.png` (versão branca reduzida), também embutida no .exe. O nome dos arquivos usa hífen porque o Windows não aceita ":".
- Manter o arquivo LICENSE (licença MIT), com a linha de copyright que ele tem: a licença exige.
- Os níveis Fácil, Médio e Difícil são nossos; Difícil é igual ao comportamento original dos bots.

## Modo online (21/12/2026)
- Aba Jogadores do painel (lista e convite; os botões de jogar e o "Quem está aqui" ficam em Jogar) (`internal/panel/online.go`). O servidor abre só no IP do Radmin e só para os IPs da lista; `serve --listen` exige `--friend`.
- Não fica salvo: ao reabrir o painel, o servidor volta fechado. Fechar o painel encerra o servidor aberto para amigos.
- Firewall: um script com permissão de administrador cria 4 regras (grupo "RE-Nascido online"), espera o servidor fechar e apaga.
  Duas liberam TCP 5080 e UDP 5070 só para os amigos; duas bloqueiam o resto na rede do Radmin. Também apaga a permissão ampla criada pelo aviso do Windows.
- Todo o Radmin é uma rede só (26.0.0.0/8), então filtrar por "sub-rede" não protege: precisa ser por IP.
- Corrigido: um jogador mal-intencionado travava o servidor com um fragmento vazio (teste em `internal/signaling/session_test.go`).
- O amigo só usa a opção de inicialização da Steam com o IP do Radmin da equipe. Não recebe nenhum arquivo.
- Testar `serve --listen` à mão faz o Windows mostrar o aviso do firewall para a equipe: avisar antes.

- Painel: "Jogar com amigos" abre o servidor e o jogo; "Copiar convite" monta o texto com o IP atual do Radmin.
- "Quem está aqui": o servidor grava `logs/presence.json` (`internal/lobby/presence.go`) e o painel lê. "Sem resposta" é só aviso, ninguém é removido por isso.

## Testes feitos
- 21/12/2026, 19:00: o PC do amigo chegou ao servidor pelo Radmin, com o firewall temporário no lugar. O login falhou só por uma `/` no fim da opção da Steam; o servidor passou a aceitar.
- 21/12/2026, 19:04: o amigo entrou na sala privada, mas o servidor mandou o jogo dele para 127.0.0.1 (o Go tira o Host de r.Header) e os dois caíram. Corrigido em `internal/httpapi/httpapi.go`; dois jogadores simulados em `internal/signaling/two_players_test.go`. Repetido às 19:07: a partida com o amigo funcionou (cerca de 1 minuto; não foi até o tempo acabar).
- Partida com 3 bots no Vilarejo, em 21/12/2026: funcionou, mas durou cerca de 3 minutos. Nenhuma partida foi jogada até o tempo acabar antes das 20:50.

## O que falta
- Conferir com o amigo o "Jogar com amigos" em um clique e a lista "Quem está aqui" em uma partida real.
- Ideias da equipe deixadas para depois: diagnóstico em português e perfis de partida.

## Projetos da comunidade
- https://github.com/lannahirave/reverse-fanmade (C#/.NET): grupo privado por ZeroTier, com um relay por jogador.

O `servidor.js` (nosso primeiro servidor, só login, não é mais usado pelo atalho) segue o protocolo descrito em `codigo/docs/protocol.md`.

## Aviso na tela pelo servidor, sem mod (21/12/2026, falta testar no jogo)

- O jogo não tem campo de texto livre vindo do servidor. Manutenção usa frases prontas (só a data muda) e tira o jogador do login; os termos de uso usam texto do próprio jogo.
- O que o servidor pode escrever: o nome de quem manda pedido de amizade ou convite de partida (até 31 letras).
- `config/aviso.txt`: cada linha (máximo 5) vira o nome de um remetente inventado (`aviso-1`…). Sem o arquivo, nada muda. Código: `internal/lobby/notice.go`, `noticeReply` em `internal/httpapi/httpapi.go`.
- O servidor avisa o jogo 15 s depois de conectar (`messaging:received`). O log mostra `NOTICE: game asked ...` se o jogo foi buscar o nome.
- Textos do jogo decodificados: `Msg_System_Receive_Friend_Apply`, `Msg_System_Receive_Invitation`, `Msg_Lobby_Confirm_AgreeFriend` ("Aceitar pedido de amizade de {0}?").

### Resultado do teste (21/12/2026, 19:39) e busca por anúncios

- A equipe testou: não deu certo. O jogo pediu a lista e recebeu os 2 pedidos e os 2 convites, consultou a presença dos remetentes, mas não pediu os nomes nem reagiu ao aviso ao vivo. O login e a partida com bot funcionaram com o aviso ligado.
- Erro provável nosso: `messageType` ia só dentro de `data.data`; pelos textos do executável o jogo lê em `data`. Corrigido, não testado no jogo. O aviso está DESLIGADO (`config/aviso.txt` apagado).
- Anúncios da época oficial: janela "Novidades da atualização" (`Msg_UpdateInfo_*`, `UpdateInfoUserData`). Os textos estão dentro dos arquivos do jogo; só a versão `TUVer` vem do servidor. Não há tela de notícias nem endereço de notícias no executável.
- Páginas web do jogo (termos, privacidade) têm endereço fixo da Capcom em https, fora do que o servidor controla.
- A equipe decidiu (21/12/2026): manter o launcher, sem mod.

## Mod só visual: logo RE:NASCIDO (21/12/2026, falta testar no jogo)

- Pasta `mod-visual`: `Instalar.bat`, `Remover.bat`, `RE-NASCIDO-visual.zip` (para amigos), `fonte/montar.js` (gera o pacote; só Node e ffmpeg, nada baixado).
- O executável do jogo tem o padrão `%ls.patch_%03d.pak`, então o mod é um arquivo novo, `re_chunk_000.pak.patch_001.pak`; o original não muda.
- Troca `UI/GUI/StartGameUI/Texture/T_StartGameUI_Logo_RE.tex` e `_BIO.tex` (versão 31, 1024x512, BC7 sRGB). O campo de verificação do pacote foi com zero.
- O aviso de amizade continua desligado.
- O mod foi aceito pelo jogo (a equipe viu a logo na tela inicial em 21/12/2026). Versão 2: logo alinhada com a margem da original e a frase "UM PROJETO DE FÃ" embaixo (Bahnschrift negrito, `fonte/frase.png`), a pedido da equipe.

## Mod instalável para os amigos (21/12/2026)

- Pasta `instalador-amigos`, pacote `RE-NASCIDO mod.zip`. A equipe pediu: instalar uma vez e depois só clicar em Jogar na Steam, sem atalho nem perguntas (a versão com atalho foi descartada).
- `RE-NASCIDO.ps1`: põe a logo e grava `/Rebe/HjmUriStr:http://<servidor.txt>` na opção de inicialização do jogo (localconfig.vdf da Steam), com a Steam fechada, cópia do arquivo antes, opções da pessoa preservadas e remover que tira só a nossa parte.
- No PC do dono do servidor (IP do servidor.txt é do próprio PC) usa 127.0.0.1, porque o modo bots só escuta aí.
- O `config.ini` do jogo não serve: o código do jogo lê o endereço só das opções de inicialização.
- Funcionou na Steam de verdade no PC da equipe (21/12/2026, 20:34): jogo aberto pela Steam com 127.0.0.1:5080, conectado, com a logo. Falta testar no PC de um amigo.
- Se o IP do Radmin da equipe mudar, trocar `servidor.txt`; se a logo mudar, copiar o pacote de `mod-visual` para `logo.pak`; depois refazer o zip.

## Mod visual versão 4: mais RE:NASCIDO no jogo (21/12/2026, falta conferir no jogo)

- A equipe deu liberdade para mais adições: logo nas telas de carregamento e mensagens de obrigado.
- `mod-visual/fonte`: `montar.js` (monta tudo), `bc.js` (compressão das imagens), `textos.js` (frases, em inglês e português; os outros idiomas não mudam), `resultado-*.png` (fundos originais abertos).
- Muda: T_Loading_Tutorial/RPD/BakerHouse/Village, T_Result_RPD/BH/Village, dicas de carregamento (a dica continua, a frase entra embaixo, só quando a dica tem até 3 linhas), "Carregando...", pergunta de sair e a janela "Novidades da atualização" (Msg_UpdateInfo_TU3 e TU3_A, porque o servidor manda TITLE_UPDATE_3_5).
- Só os blocos da logo são regravados nas imagens; o resto é idêntico ao original.
- `logo.pak` do `instalador-amigos` é uma cópia do pacote do `mod-visual`. O instalador agora só fecha a Steam se a opção de inicialização precisar mudar.

## Partida com bots que não acabava (21/12/2026, corrigido, falta conferir no jogo)

- Partida das 20:50: o jogo avisou "tempo esgotado" (TimesUpMsg) às 20:55:23, 5 minutos certos, e seguiu jogando.
- Causa (lida no código do jogo): a cada etapa da partida o jogo zera uma confirmação por jogador e só sai da etapa quando todos confirmam (RPCGameModeSysn). Os bots confirmavam só as duas primeiras. Na etapa principal faltava a deles, então o jogo nunca mandava RPCGameModeToFinalState (f67ef985). O defeito veio do projeto original, não do mod.
- Correção: `roundSync` em `internal/bots/hostbot.go`: cada bot confirma todas as etapas, três vezes, porque uma confirmação que chega na troca de etapa se perde. Teste em `internal/bots/roundsync_test.go`.
- Só com pessoas, cada jogo confirma sozinho; com bots na sala o defeito aparecia também.
- Para conferir: jogar uma partida até o fim (Duração de 1 minuto no painel serve para um teste rápido, mas usa outro caminho; a de 5 minutos é a prova completa). No registro devem aparecer "confirming it to the host" e f67ef985.

## Instalador com janela (21/12/2026)

- A equipe pediu trocar o .bat por um instalador com logo e nome claro. É o `instalador-amigos/Instalar Mod RE-NASCIDO.exe`; para enviar, o zip de mesmo nome. A versão .bat ficou em `versao-antiga-bat`.
- C#, um arquivo só, com o visual e o `servidor.txt` dentro. `codigo/Mod.cs` (o que muda no PC), `codigo/Janela.cs` (aparência), `codigo/montar.ps1` (monta com o compilador do Windows, nada é baixado).
- Mudou o IP do servidor ou o `logo.pak`: rodar `montar.ps1` e refazer o zip (exe, LEIA-ME.txt e codigo sem a pasta teste).
- Testes: `codigo/teste/Teste.cs`, em pastas de Steam falsas, 34 certos. O Defender do PC da equipe não acusou nada. Sem assinatura, então o aviso azul do Windows é esperado. Falta clicar em Instalar na Steam de verdade e testar no PC de um amigo.

## Instalador sem IP e com a aba Hospedar (21/12/2026, versão 5)

- A equipe não quer o próprio IP dentro do instalador: a pessoa cola o "IP do host" (aceita colar o convite inteiro). O `servidor.txt` não existe mais. Só aceita 26.x.x.x ou 127.0.0.1. Então mudar de IP não pede instalador novo.
- Aba Hospedar (pedido da equipe): instala o RE-Nascido.exe numa pasta escolhida, sempre numa subpasta `RE-Nascido` com marca própria; atalho "Hospedar RE-Nascido"; pasta anotada em HKCU\Software\RE-NASCIDO. Código em `codigo/Host.cs`. Atualizar guarda config; remover apaga só o que é nosso.
- O exe do servidor cria sozinho o que falta (assets.go), com ajustes de fábrica. Ao mudar o servidor: compilar, rodar `montar.ps1` e refazer o zip.
- Licenças: o código é MIT, pode distribuir com o aviso; Go é BSD. Ficam em `codigo/LICENCAS.txt`, que vai no zip e na pasta instalada.
- Painel: a aba Jogadores mostra o IP do host com "Copiar IP", e o convite agora explica o instalador.
- Testado em pastas falsas (73 certos) e com o painel rodando fora do projeto. Falta usar na Steam de verdade e no PC de um amigo.

## Alerta do Defender (21/12/2026, 23:49)

- "Behavior:Win32/DefenseEvasion.A!ml" no `codigo/RE-Nascido.exe`, que foi para a quarentena. A equipe não deve permitir, restaurar nem criar exclusão.
- Disparou 0,2 s depois de clicar para ligar com bots, quando o painel abre uma segunda cópia dele mesmo como servidor (não chegou a gravar o server.pid). Nenhum PowerShell nosso rodou nessa sessão. O Defender consultou a nuvem 4 s antes. Às 21:56 o modo amigos tinha rodado sem alerta.
- O Defender não diz qual ação pesou. O mais suspeito do programa é o modo amigos: PowerShell codificado, janela oculta, administrador, mudando o firewall (`internal/panel/online.go`). Não está provado que foi isso.
- Código-fonte igual ao patch salvo, fora o `bot_script.json`, que o painel regrava. O exe em quarentena não foi comparado byte a byte.
- O instalador v5 leva o mesmo servidor dentro, até para quem só joga. Não mandar para ninguém até corrigir.
- Correção proposta, esperando o sim da equipe: sem PowerShell oculto ou codificado, firewall em janela visível, servidor no mesmo processo, instalador de jogador sem o servidor.
- 23:51: segundo alerta, igual, no `servidor-embutido.bin`. Era a cópia do servidor tirada do instalador durante a investigação, sem ser aberta. Detecção "FastPath": o Defender agora reconhece o arquivo só de ele ser gravado no disco. Não extrair nem recriar cópias dessa versão. Quem usar a aba Hospedar do v5 deve ter o servidor bloqueado.

## Correção depois do alerta (22/12/2026, instalador versão 6)

- A equipe autorizou as três mudanças. O servidor roda dentro do painel (`internal/server`, com Start/Stop); fechar o painel fecha o servidor. Não existe mais `server.pid`. Se o programa cair, o motivo fica em `logs/falha.log`.
- Firewall: `internal/panel/elevate_windows.go` pede administrador e abre uma janela normal do PowerShell, com o comando em texto puro. O script não pode ter aspas duplas. As consultas também são texto puro, e saiu o "-ExecutionPolicy Bypass" da criação de atalhos.
- `montar.ps1` gera dois programas: "Instalar Mod RE-NASCIDO" (só jogar, sem servidor) e "Hospedar RE-NASCIDO" (as duas abas). Cada zip leva o seu LEIA-ME.
- Testado com o Defender ligado, sem exceção: ligar e desligar o servidor com bots várias vezes, instalar em pastas falsas, varredura dos arquivos. Nenhum alerta. Falta testar o modo amigos, que pede o UAC, e uma partida de verdade.
- Se o Defender acusar de novo: parar e avisar a equipe, sem ficar mudando o programa até o alerta sumir.

## Conta no máximo (22/12/2026, madrugada)
- Pedido da equipe: um botão para tudo que era pago e outro para nível e pontos, os dois opcionais.
- O progresso fica no save do jogador, não no servidor: `Steam\userdata\<conta>\1236300\remote\win64_save\data00-1.bin` (Steam Cloud). Vale só para a conta deste PC.
- Formato: cabeçalho DSSS, conta da Steam dentro (conferida, nunca alterada), Blowfish CBC, murmur3 no fim. PR e BPP têm as metades de 16 bits trocadas. Código em `internal/save`.
- Botão "Colocar no máximo" (Ajustes): PR 999.999 (limite do jogo) e 208.170 BPP (nível 120). Guarda o save em `conta-guardada\<conta>\original.bin`; enquanto ele existe, a opção está ligada e o painel completa os pontos ao abrir o jogo. "Voltar ao meu progresso" devolve o arquivo idêntico.
- De fora: Passe Premium e os 8 pacotes de visuais (`DLC_00_Pass`, `DLC_01..08_Skin`). `isPremiumBattlePassUnlocked` chama `ExtraContentsManager.isAvailable`, que confere a posse na Steam. Combinado na época: não simular posse. Mudou na RC3, veja abaixo.
- Conquistas que podem sair: "Desafiante em Ascensão" (nível 10 do passe) e "Hehehe, Obrigado!" (gastar 10.000 PR).
- Testado em cópias do save; falta a equipe confirmar dentro do jogo. O programa anterior é `RE-Nascido.antes-da-conta.exe`.

## Revisão de segurança dos pacotes (22/12/2026)
- Zips válidos: `Mandar para amigos\Instalar Mod RE-NASCIDO.zip` (SHA-256 31e113a546e29554944be44f2c6d31650aa74084c40c92b796ee1d2188ff8234) e `Mandar para amigos\Hospedar RE-NASCIDO.zip` (bf793cb2bc20ba08840325b23ccda86d385f6c5a45071c853eae99ae77d00058). Qualquer remontagem muda esses números.
- Mudou nesta revisão: `config/bot_script.json` (ajuste de bots da equipe, sem dado pessoal) saiu de dentro do servidor; o painel manda `X-Frame-Options: DENY`; reinstalar funciona quando sobrou a pasta `conta-guardada`; LEIA-ME de hospedar fala do "Conta no máximo"; `montar.ps1 -Programa <exe>` escolhe o servidor a levar.

## Organização da pasta (22/12/2026, vale sobre os caminhos citados acima)
- `C:\RE-Nascido`: atalho `RE-Nascido.lnk`, `Mandar para amigos` (os dois zips válidos), `Programa` (o que a equipe roda: RE-Nascido.exe, config, conta-guardada, logs) e `Projeto` (código, compilador, logos, licença, estas anotações). Os caminhos relativos deste arquivo partem de `Projeto`.
- Não apagar `Programa\config` (lista de jogadores e ajustes) nem `Programa\conta-guardada` (progresso original da equipe).
- Atualizar o programa: rodar `montar-tudo.ps1` e, com o painel fechado, copiar `prontos\RE-Nascido.exe` para `Programa`. Os zips novos também saem em `prontos`.
- O RE-Nascido.exe de `Programa` é igual ao que vai no pacote de hospedar (SHA-256 43647a114c2ce4f7f0272798939e67752bd03dfdc79a5cf569a3b00afdddc872).
- O antigo foi para a Lixeira. O zip que termina em `-03be` é o do alerta do Defender: não restaurar.

## Repositório git (22/12/2026)
- `Projeto` virou um repositório git, para continuar em outro PC.
- `montar-tudo.ps1` compila com `-buildvcs=false`, então o SHA-256 do exe é diferente do que a equipe já usa, com o mesmo código.

## Uma pasta só e revisão de dados pessoais (23/12/2026, instalador versão 7)
- Saíram os nomes de pessoas (programas, textos do jogo, documentos) e o `config/bot_script.json`, que tinha ajustes pessoais de bots. O painel cria esse arquivo sozinho.
- O `logo.pak.gz` (compactado) é o pacote novo da equipe, sem a frase embaixo da logo. `mod-visual/fonte` foi acertada para gerar o mesmo texto; o pacote não foi refeito a partir dela.
- Servidor: a chave de sessão e os tokens eram fixos no código. Agora são sorteados a cada abertura. Falta conferir o login no jogo.
- Instalador: mostra o IP do Radmin da pessoa para copiar, já traz no campo o IP do host que estiver copiado e abre o jogo no final. No painel, colar uma mensagem inteira no campo de IP deixa só o IP.
- Os dois zips viraram a pasta `Instalar RE-NASCIDO`, com um `readme.txt`. O GitHub testa e monta a cada envio (`.github/workflows/montar.yml`).
- Marca única (23/12/2026): tudo usa a logo que aparece dentro do jogo. Os ícones saem de `ferramentas/gerar-marca.ps1` (até 32 px, só o "RE:" dela) e os banners verde e vermelho trocaram a logo escura pela branca.

## Overlay, código da sala e teste geral (24/12/2026, instalador versão 8)
- Overlay (`internal/overlay`): F8 abre uma janela do próprio programa por cima do jogo, com código da sala, jogadores, bots, mapa, duração e desligar. O que tira alguém da partida pede uma segunda confirmação. Tecla e avisos em Ajustes, salvos na hora.
- Avisos rápidos no alto da tela: alguém entrou, está na sala, saiu ou caiu; sala criada; servidor desligado. Não tiram o foco do jogo. É a ideia do "aviso de quem conecta", agora sem depender do jogo.
- O código de quatro números da sala privada é criado pelo nosso servidor, então aparece sozinho no painel, no overlay e no programa dos amigos (endereço `/re-nascido`, só para quem está na lista). Some quando a partida começa ou a sala enche.
- "Testar tudo" (`internal/panel/check.go`): Steam, jogo, versão, visual, endereço gravado na Steam, servidor respondendo de verdade, Radmin, lista, firewall e overlay.
- O painel avisa se o jogo não abrir em 90 segundos, e oferece instalar pela Steam quando o jogo não está no PC.
- "Instalar Mod" virou também o programa de jogar: botão JOGAR, estado do servidor do host, código da sala e F8. A versão do visual (`Mod.Versao`) continua 7, porque o pacote não mudou.
- Corrigido: o texto "IP do host" ficava escondido atrás do texto de cima na janela de verdade.
- Testado com um jogo de mentira (janela em tela cheia chamada Reverse.exe). Falta conferir no jogo.
- `instalador-amigos/imagens`: prints dos programas, usados no README e mandados com o `readme.txt`. Feitos com nomes e IPs inventados. Ao refazer, não use dados de verdade nem capture a área de trabalho.

## Origem do jogo: Steam ou Externo (24/12/2026)
- Pedido: o projeto é livre para as duas versões, então há um seletor no painel (aba Jogar) e nos dois instaladores. Troca a regra antiga de só aceitar a Steam.
- Externo: a pessoa escolhe a pasta, e o programa é reconhecido (Reverse.exe, ou o exe que tem `HjmUriStr` em UTF-16 dentro). O `CrashReport.exe` não tem esse texto.
- O painel guarda a escolha em `panel_settings.json` (`source`, `game_exe`). Enquanto ninguém escolher no painel, vale a do instalador (`JogoExterno` no registro). O caminho só muda pela ação `/api/source`, que confere a pasta; o que a página salva não troca o programa.
- Instalador: o IP do host fica em `HostExterno`, no registro, e vai como argumento quando o jogo abre pelo JOGAR. A Steam não é fechada nem alterada.
- "Conta no máximo" vale também no Externo, a pedido. O save (`win64_save\data00-1.bin`) é procurado só dentro da pasta do jogo, nunca no da Steam; pastas de backup não contam, e com mais de um save o painel não escolhe. Cada pasta de jogo guarda o próprio progresso, em `conta-guardada\externo-<conta>-<pasta>`. Com `steam_settings` na pasta (emulação Goldberg), o save usado é o de `%APPDATA%\GSE Saves\1236300`, e os da pasta são antigos; se `configs.user.ini` mudar o lugar do save, a procura volta a ser na pasta. Conferido no jogo em 25/12/2026: ligou, o menu mostrou 999999 pontos, e desligar trouxe o save de antes byte a byte.
- A pasta do servidor e a origem dividem a mesma chave do registro: remover o servidor agora apaga só o valor dele.
- As imagens em `instalador-amigos/imagens` ainda são de antes do seletor.

## Bots com amigos (24/12/2026, falta conferir no jogo)
- **Superado em 28/12/2026:** hoje é o contrário do que está abaixo. Bots só completam a Partida Padrão e nunca entram em sala com senha (ver "Sala com senha é só entre pessoas").
- Opção na aba Jogar, desligada por padrão e salva em `panel_settings.json` (`friend_bots`). Desligada, nada muda: com amigos, só pessoas.
- Ligada, os bots entram só na sala privada criada por quem hospeda, porque eles andam lendo as posições do jogo deste PC. Sala criada por um amigo e partida pública ficam sem bots.
- A sala tem 6 lugares e cada pessoa da lista tem o dela guardado, mesmo que não venha. Com 2 amigos na lista, cabem até 3 bots; com 5, nenhum.
- Os lugares são separados quando a sala é criada. Não trocar um bot por uma pessoa no meio: os dois usariam o mesmo número na conexão e o jogo do host cairia. (Resolvido na RC3, veja abaixo.)
- Mapa e duração escolhidos no painel não valem com amigos: `internal/bots/handler.go` ignora os dois nesse modo.
- Testado com jogadores simulados: host, 2 amigos e 3 bots na mesma sala, e a partida pública juntando só as pessoas. Falta ver no jogo como os bots tratam mais de uma pessoa: eles miram e seguem quem hospeda.

## Fontes, visual e queda no meio da partida (24/12/2026)
- Queda corrigida: com bots, o jogo fechava sozinho perto de 2 minutos de partida. Os bots mandavam sempre 0 em `baseTimestamp` (primeiro argumento de `UserCmdMsg`), e com isso o jogo do host nunca descartava os comandos antigos: cada um prendia um bloco de 4 KB, até encher os 256 MB que o jogo reserva para objetos pequenos. Agora vai o horário logo antes do primeiro comando da janela (`baseTimestamp` em `internal/bots/hostbot.go`). Não voltar para 0.
- `system.json`: o endereço de estatísticas (`tmr`) precisa ter um caminho (`/telemetry`). Sem ele, o jogo gera um erro a cada tentativa de envio durante a partida.
- Fontes do launcher em `internal/launcher/fonts`, embutidas no exe e todas livres: Cutive, Saira e Hind (licença OFL) e Special Elite (Apache 2.0). São as gratuitas mais próximas das usadas no Requiem (ITC American Typewriter, Kairos Sans e Neue Frutiger), que são pagas. Os textos das licenças ficam na mesma pasta.
- As medidas dos menus (margens, altura das linhas, tamanho das letras) foram tiradas de imagens do Requiem em 1280x720. As imagens de referência não entram no repositório.
- Entrar no jogo de um amigo: o launcher pergunta ao host pelo `/re-nascido` antes de abrir o jogo. Só conectar não basta: o servidor aceita e desliga na cara de quem não está na lista. Antes, com o host desligado, o jogo ficava preso em "conectando".
- "Testar tudo" reconhece o visual também pelo tamanho do pacote, para pastas copiadas prontas, sem a anotação do instalador (`visualSize` em `internal/setup/setup.go`: mude junto com o `logo.pak.gz`).
- Conferido no jogo: partida de 5 minutos com 3 bots até o resultado, volta ao menu e outra partida em seguida, com a memória estável. Também conferido (25/12/2026): "Jogar com amigos" com o pedido do Windows aceito, que cria as quatro regras só para a lista e as tira uns 10 segundos depois de fechar; e o jogo entrando pelo IP do Radmin, autorizado, até o menu. Falta conferir: um amigo entrando de outro PC e uma partida entre pessoas; e um controle de verdade (só o código dele foi testado).

## Um programa só e busca na rede (26/12/2026)
- Pedido da equipe: instalar, hospedar e entrar em um programa só, sem digitar IP. Saíram o `instalador-amigos` (o código está no histórico do git, até a 1.0.0 RC) e a lista de IPs.
- `internal/door`, porta 5071: quem hospeda responde à busca por UDP e recebe os pedidos por HTTP. O convite do pedido é assinado com a chave da pessoa e preso ao endereço dela, então copiar o pedido de outro não serve. A lista guarda chaves; as entradas antigas, só com IP, recebem a chave no primeiro pedido vindo daquele IP.
- O servidor do jogo só conhece endereços. Por isso ele começa fechado a cada abertura, e o endereço entra quando a pessoa aceita bate à porta. O launcher de quem entrou continua batendo a cada 2 segundos: é assim que ele sabe a senha da sala.
- Firewall: a versão anterior tirava as regras sozinha cerca de 40 segundos depois de abrir, porque a consulta de portas usava uma classe da tabela TCP que não traz as portas em espera. Agora as regras são fixas.
- O primeiro programa instalado pela 1.0.0 RC deixa um auxiliar de firewall aberto por até 1 minuto depois de fechar. A instalação nova espera por ele.
- Senha da sala: o servidor cria 4 números, e o próprio jogo acrescenta uma letra que confere os números. A conta está em `lobby.Shown`. O jogo nunca manda a letra para o servidor.

## RC3: teste entre Steam e Externo (27/12/2026)
- Relato: quem entrava caía com "Caiu a conexão com a rede" logo depois de todos entrarem. Não tem relação com Steam ou Externo. Cada jogo conversa com todos os outros da partida, bots incluídos, e pergunta duas vezes por segundo em que lugar o outro está (`01 03`). Os bots só respondiam ao jogo de quem hospeda, e o do convidado desistia da partida em cerca de 9 segundos. A resposta (`01 04 <lugar>`) está em `internal/bots/guest.go`.
- Alvo dos bots: `internal/brain/target.go`. O mais perto à vista, com preferência por quem ele já está enfrentando e menos vontade de ir em quem já tem outro bot em cima.
- `friend_bots` passou a vir ligado. Como a RC2 gravava "desligado" sem ninguém escolher, `rev` nos ajustes marca que essa troca já foi feita.
- Senha: Ctrl+V com o jogo na frente digita a senha pelo teclado (`internal/overlay/type_windows.go`), porque o campo do jogo não cola.
- Save: os itens ficam em cinco listas (roupas, visuais de arma, enfeites, fundos e poses). Entram todos os que o catálogo do jogo tem: loja, passe grátis e premium de todas as temporadas e pacotes.
- Passe Premium e pacotes: o jogo só reconhece um pacote se a cena que o registra (`app.village.ExtraContentsRegister`) estiver carregada, e ela vinha no download da Steam. O nosso arquivo na pasta do jogo leva uma `SCN_Contents_Extra.scn` montada na hora, a partir da que está no jogo da pessoa, com os 9 registros (`internal/setup/packs.go`). Uma primeira tentativa, trocando a resposta da Steam, travava o jogo. Conferido em uma cópia separada, sem nenhum pacote comprado: 0 de 9 sem o arquivo, 9 de 9 com ele.
- Lugares: `internal/lobby/seats.go`. A cada segundo a sala completa com bots o que falta, sem olhar a quantidade escolhida, e um bot sai quando chega alguém. Quem fechou o jogo segurava um lugar vazio para sempre; agora segura por 5 segundos. O lugar de quem está com o jogo aberto, ou ainda vai abrir, fica guardado por 2 minutos (`seatWait`).
- Trocar um bot por uma pessoa com a sala aberta: os dois usam o mesmo número na conexão, e um pacote atrasado para o bot fazia o servidor desconectar quem hospeda ("destination nonce/route mismatch"). Agora ele é ignorado (`Gone` em `internal/signaling/directory.go`). Falta ver a troca no jogo de verdade.
- Amigos: `internal/panel/roster.go` guarda apelido, permissão e a última vez. Quem recebeu a pessoa também entra na lista, com "pergunta antes".
- Conquistas no Externo: `internal/panel/ganhou.go` olha o arquivo da emulação a cada segundo com o jogo aberto, mostra o aviso (`internal/overlay/won_windows.go`) e guarda uma cópia em `config/conquistas.json`. Sem a lista em `steam_settings`, a emulação joga fora o que é ganho.
- Controle: `internal/gamepad`. O painel abre com View + Menu segurados por meio segundo, porque o jogo continua lendo o controle e ninguém segura os dois juntos jogando. O launcher só voltava a mostrar o teclado com uma tecla ou um clique; agora basta mexer o mouse.
- Conquistas: os nomes na Steam são "1" a "12". A do nível 10 do Passe só sai quando o nível sobe em uma partida, então a "Conta no máximo" precisa pedir por ela.
- Ícone vazio na barra: não consegui reproduzir. O ícone vinha do arquivo do exe, que pode estar preso pelo antivírus logo depois de uma atualização. Agora vem da memória do programa, e é entregue de novo quando o Windows cria o botão.

## RC7: o que foi descoberto (28/12/2026)
- Habilidades dos humanos: cada uma tem um bit Ctl (0x2 no lugar 1, 0x20 no lugar 2) que o jogo de uma pessoa liga quando o efeito acontece. Quem hospeda só solta o efeito quando ele sobe com o Active ligado (`SurvivorFirstAid.updateRemote` e as outras). Os tempos em `skills.go` (`ctl`) são estimados, não gravados de uma pessoa.
- Itens no mapa: `ItemHost` (0x147c56248), lista em +0xa0, o item em +0x88 de cada lugar. Quem hospeda entrega o item a quem encosta nele. Os endereços vieram da leitura do código do jogo; em uma partida, `logs` deve mostrar "items on the map can be read" e "health can be read". Sem essas linhas, a busca fica desligada e o resto funciona como antes.
- Vida dos sobreviventes: `SurvivorStatus` +0x240 no mesmo objeto do corpo.
- Pose T do Hunk e da Ada: vista em partida com o gancho da Ada (`HookShot`), com a invisibilidade do Hunk (`Stealth`) e, por cerca de um segundo, com a lâmina (`HiddenBlade`). Encurtar ou alongar não resolveu. As três estão com `off` em `skills.go`, e a pose T deixou de ser vista. Não religar sem descobrir a animação que falta.
- Criatura de cada bot: quem hospeda escolhe pelas cápsulas na hora da morte (0 Fat Molded; 1 Hunter, Jack ou Lycan; 2 Super Tyrant ou Nemesis). O jogo solta umas 8 cápsulas por partida para todos. O bot manda a si mesmo a mensagem de entrega de item que quem hospeda usa, e o jogo a aceita (`capsules.go`, visto em duas partidas). As chances estão em `giftChance`; o registro mostra "comes back as".
- Criatura parada: `brain.place` bloqueava o chão à frente por 20 s a cada 0,35 s em que o corpo não acompanhava, e o corpo não acompanha durante a transformação.

## RC6: o que foi descoberto (28/12/2026)
- Pacotes que somem: `app.village.ExtraContentsManager.doReset` esvazia a lista e o conjunto de pacotes e manda desligar as pastas de conteúdo. O jogo chama isso sempre que volta à tela de título (queda de conexão, "Falha ao conectar-se com a rede"). Depois ele só religa as pastas dos pacotes que a Steam diz que a pessoa comprou (`ExtraContentsController.requestActivate`, com os nove números de pacote escritos no próprio código), e os nossos objetos, que ficam na raiz da cena, não acordam de novo. Resultado: "O seguinte conteúdo foi removido" na próxima entrada, para Steam e Externo.
- Reproduzido aqui: entrar no jogo, derrubar o servidor, pedir uma partida. A lista vai de 9 para 0. Com `internal/keeper` ligado, fica em 9 e o jogo refaz o login normalmente.
- `internal/keeper`: com o jogo aberto, troca as duas chamadas que esvaziam (List.Clear e HashSet.Clear) por uma instrução que não faz nada, na memória do processo. Só troca se a função for, byte a byte, a que conhecemos (as chamadas podem apontar para outro lugar). Procura primeiro no endereço da última versão do jogo e, se não estiver lá, no programa inteiro. Quem tem os pacotes comprados na Steam não perde nada: as pastas dele continuam sendo religadas pelo próprio jogo.
- Não achei jeito de resolver isso só com arquivo de cena: nenhuma cena do jogo é recriada depois da volta ao título e fica viva até a próxima, e a pasta que o jogo religa exige a compra na Steam.
- Bots e amigos: toda sessão gravada que misturou bots com amigos de outro PC travava em 96%. Causa: o jogo de quem entra pede cada objeto de rede a todos os participantes (através do host) e só aceita os objetos do host depois que todos respondem. Os bots não respondiam, então o amigo nunca recebia o próprio corpo e o host o tirava da partida aos 60 s. Corrigido em `internal/bots/guest.go` (`answerPeerRequests`); detalhes em `codigo/docs/protocol.md`, "Requests among members".
- A primeira mensagem de um bot para outro jogador precisa levar o token desse jogador (mapa `{slot: token}` no cabeçalho). Sem isso o host não repassa nada e não avisa. Foram quatro tentativas até achar.
- Conferido com dois jogos abertos neste PC (um pelo 127.0.0.1, que hospeda, e outro pelo endereço da VPN, que conta como amigo), em Partida Padrão que o servidor completou com quatro bots: os dois carregam, os bots lutam entre si e contra quem hospeda (dez mortes de bots nos primeiros 80 s), a partida dura os cinco minutos e fecha sozinha. Falta conferir entre dois PCs e em sala com senha.
- Cuidado ao estudar uma partida: registrar cada pacote repassado atrasa a entrada dos bots e os tiros deles param de valer. Parece defeito da partida e não é.
- Regra dos lugares (`internal/lobby`): com "Completar a Partida Padrão com bots" ligado, os bots ocupam o que sobra na Partida Padrão (quando quem hospeda está nela). Quem hospeda e procura sozinho joga com bots se nenhum amigo está por perto, ou depois de 60 s com o amigo parado no menu. Na sala com senha nunca entra bot, qualquer que seja a opção (decisão de 28/12/2026, ver abaixo).
- Download acusado como vírus (28/12/2026): o navegador pede ao Defender uma checagem na nuvem quando o download termina, e a nuvem condenou o arquivo da RC6 como `Trojan:Win32/Wacatac.B!ml` ("ml" = palpite de aprendizado de máquina, não assinatura de vírus). O mesmo arquivo tinha passado na checagem local da montagem, e uma cópia que só muda uma letra da versão passa em tudo: o veredito é por arquivo e não dá para prever daqui. A checagem local da montagem continua valendo, mas não garante o download.
- O que resolve de verdade é a assinatura digital do arquivo (certificado de assinatura de código). Sem ela, cada arquivo novo é julgado do zero. Um projeto parecido que não leva aviso nenhum é assinado com um certificado Certum em nome de uma pessoa.
- O que foi feito sem certificado: o arquivo agora leva nome, versão, descrição e licença (Propriedades > Detalhes) e um manifesto. Arquivo sem essas informações pesa contra nesses classificadores.
- Assinatura pelo SignPath (preparada em 28/12/2026, pedido ainda não feito): `.github/workflows/assinar.yml` monta a versão no GitHub, guarda o arquivo e pede a assinatura; sem a variável `SIGNPATH_ORGANIZATION_ID` no repositório ele só monta. A configuração que vai colada no SignPath está em `.signpath/artifact-configuration.xml`. `montar-tudo.ps1 -Tag` grava a versão de quatro números no arquivo (v1.0.0-rc6 = 1.0.0.6, final = 1.0.0.1000), a mesma que vai como parâmetro `version` no pedido. A política exigida pela fundação está no README.
- Pontos que podem pesar contra na análise da fundação: o programa troca duas instruções na memória do jogo, libera o Passe Premium e os pacotes e pode mexer no progresso salvo; e o repositório leva dados tirados do jogo (`data/game`, grades de navegação). As regras deles proíbem "burlar medidas de segurança do ambiente" e componentes que não sejam de código aberto.
- Bots parados: `internal/tracker` perguntava ao Windows onde o jogo foi carregado uma vez só. Se o jogo tinha acabado de abrir, a resposta vinha vazia, ele assumia o endereço padrão e ficava com ele até o jogo fechar, sem ler posição nenhuma. Agora tenta por 20 segundos antes de assumir.
- Seis lugares: o jogo tem seis vagas fixas (seis `RemoteSlot`, `maxPlayers` 6). Não dá para chegar a 12 sem mexer no programa do jogo.
- Abertura: cada logo some com uma tecla. `internal/overlay/intro_windows.go` aperta Espaço enquanto o jogo é a janela da frente. Espaço também vale como "Jogar" no título e como confirmar no menu (num teste sem freio ele chegou a procurar partida sozinho), então a tecla para assim que o jogo passa do título: `keeper.PastTitle` lê um número do gerenciador de pacotes que sai de zero no login. Se não der para ler, nada é apertado. Medido: menu em 22 s com a opção, contra 32 s só para chegar ao título sem ela.
- Mira: `brain.aimStrain` (longe, alvo de lado, primeiro disparo, mira que firma). Reação: `brain.surprise` (frente, lado, costas, longe, quem acabou de acertar).
- Antivírus: a primeira versão do `internal/keeper` destravava a memória do jogo (VirtualProtectEx), escrevia e mandava atualizar (FlushInstructionCache). O antivírus do Windows acusou o arquivo inteiro por heurística (`Trojan:Win32/Bearfoos.A!ml`), já na compilação. Não era preciso: a escrita do Windows (WriteProcessMemory) já passa por código e atualiza sozinha, como faz para um depurador. Só com ela o arquivo passa limpo, e a proteção continua valendo (conferido no jogo). O `montar-tudo.ps1` agora passa o antivírus no arquivo pronto e para se ele acusar. Nada de esconder nome de função para passar: se acusar de novo, é mudar o jeito de fazer ou tirar o recurso.
- Bots "parados floodando habilidade": a cadência das habilidades era inventada (`skillGap`, 1 a 2,2 s no Pesadelo) e ignorava a recarga real (5 a 15 s). Cada habilidade de corpo inteiro trava o bot por 0,55 a 0,75 s. Agora `skillDef.cooldown` leva a recarga do jogo (`ActionSkillSetting.cooldown` nos dados de habilidade de cada personagem, com `InitCooldownPercentage` 50) e `skillSlack` só acrescenta a demora do bot em notar.
- Criaturas: energia em `creatureProfile` (`regen`, `specialCost`, `ultCost`), tirada de `BOWAttribueUserData` (barra 100, recarga por segundo) e de `PlayerBOWControllerThink.ActionInfo` (custo e recarga por ação). Fat Molded, Hunter e Nemesis são os números do jogo. Os de Jack, Super Tyrant e Lycan não deu para separar por arquivo (R1 30 a 50, L1 40 a 50) e ficaram no valor mais caro. A energia inicial do jogo não é conhecida; o bot começa com 60.
- Criatura parada longe do alvo: `creatureReadyRange` fazia a criatura parar a 85% do alcance de uma habilidade pronta (Nemesis: 24 m) sem conferir se via o alvo, e a habilidade em si exige ver. Agora a parada exige alvo à vista, no mesmo andar, e energia para pagar.
- `internal/bots/fight_sim_test.go` roda um minuto de luta de cada tipo de bot em cada dificuldade no mapa real, devolvendo a posição como o jogo faz. Mede o maior tempo parado sem fazer nada, as recargas e os ataques. A vítima simulada só anda em chão válido (`Map.Walkable`); sem isso ela sai do mapa e a criatura parece travada.
- Os bots continuam sem saber a própria vida nem a do alvo, e não pegam itens nem vírus.
- Logos da abertura: quem as mostra é `app.village.gameFlow.fsm.action.LogoSlideAction`. `startState` e `inState` perguntam primeiro ao motor se o jogo é a versão final (`via.Application.get_Packaged`); se não for, seguem direto, sem abrir nem esperar as logos. `keeper.SkipLogos` (`internal/keeper/logos.go`) troca os dois saltos condicionais logo depois dessa pergunta por saltos diretos (um byte cada, 74 para EB), só se os bytes em volta forem exatamente os conhecidos. Tem que ser feito antes de o jogo chegar às logos; `overlay.skipIntro` tenta a cada 150 ms assim que vê o jogo novo. Conferido: aplicado 0,12 s depois de o jogo abrir, e o jogo seguiu aberto por 40 s. Não mexer em `get_Packaged` em si: mais de quinze lugares do jogo perguntam a mesma coisa.
- Criatura parada a 2 m do alvo: achado pela simulação (Fat Molded enfurecido, 1 caso em uns 50). O salto pede mais de 2,0 m e o ataque normal até 1,9 m; a criatura parava a 1,97 m, na distância do salto "pronto", e não fazia nada até a fúria acabar (6 s). Regra geral em `hostbot.go` (`readyStopPatience`, `readyStopOff`): parada na distância de habilidade sem a habilidade sair por 0,6 s vira corpo a corpo por 3 s.
- Bot deslizando (visto pela pessoa na partida de teste de 28/12): atirar andando mandava `HOLD_WHEEL|FOCUS_HOLD`, a postura capturada de quem atira parado. Passou a mandar `HOLD_WALK|FOCUS_HOLD` com a direção do passo, atirando ou não; o tiro vai nos bits de ação e no contador. Sem captura de um jogador real andando e atirando: é dedução, falta ver no jogo.
- T-pose em vários personagens (vista pela pessoa em duas partidas de 28/12): apareceu na mesma versão que passou a atirar na postura `HOLD_WALK|FOCUS_HOLD`. Voltou ao que a RC5 fazia: com o gatilho apertado a postura é a capturada `HOLD_WHEEL|FOCUS_HOLD`, andando ou não; `HOLD_WALK` fica só para andar com a arma erguida sem atirar. Para não deslizar, o bot só atira em ritmo de caminhada: o passo lateral de esquiva e a corrida para o golpe de perto vão com a arma baixa. É dedução pela ordem dos fatos, falta ver no jogo.
- Partida de 28/12 com o arquivo a6d7 (tiro na postura capturada, mira nova): a pessoa fez 643 pontos, o melhor bot 200; os bots mataram 11 vezes com arma (antes 4) e 19 como criatura. Ela ainda viu muita T-pose e deslize. Pelas respostas dela: T-pose só em humanos, correndo ou na hora de uma habilidade; deslize em humano andando e atirando e em humano correndo; habilidades não aparecem nem em humano nem em criatura, embora o registro mostre 286 pedidos. Suspeita atual da T-pose: as habilidades dos humanos (o pedido chega, a animação não toca). Teste pendente: uma partida com `usercmd_synth.survivor_skills` em `false`.
- Atira parado, corre de arma baixa: toda postura mandada agora é uma das capturadas (parado, correndo, mirando parado, atirando parado). `plant` no cérebro segura os pés enquanto há rajada; entre rajadas ele corre se quer chegar ou se afastar (`restlessMove`), e a cada poucos segundos muda de ponto (`relocUntil`). Só testes automáticos; falta ver no jogo.
- Quem já caiu: o jogo não avisa mortes aos bots. Um corpo que não andou 3 cm nem girou em 1,6 s enquanto o bot batia nele é dado como morto por 5 s ou até se mexer (`sighting.gone`). Só testes automáticos.
- Sala com senha é só entre pessoas (decisão de design do dono do projeto, 28/12/2026): o dono da sala só inicia com `IsAllReady` (`PMWaitHostStartAction.updateSyncDataList` 0x141955940), que exige `SyncData.bIsPrivateMatchReady` de todo membro entrado menos o dono. Os bots nunca diziam, e a opção de iniciar sumia. Cheguei a fazer os bots mandarem o "pronto" (`VillageGameSession.PrivateMatchReady`, c3b96aff), mas isso nunca foi visto no jogo e foi retirado: o código que sentava bots em sala com senha saiu inteiro de `internal/lobby`. Não recolocar. Está no histórico, no commit b99c0d5.
- Prazo da sala com senha: `abandonedTimeout`, na resposta de `/v1/selector/destination`, é lido por `getRebeSessionAbandonTime` (0x141859a60) e só vale na sala com senha (`PMWaitHostStartAction`, `HumanEditorAction`, `PMMatchmakingAction`, `PrivateDeathGameModeComputer`). Conta com quem criou a sala sozinho e também com a sala pronta para iniciar; no fim, o jogo tira a pessoa por "inatividade". Mandávamos 120000 (2 minutos) e uma sala à espera de um amigo fechava; os nomes das funções do jogo falam em 300 segundos. Agora são 15 minutos. Conferido no jogo: a sala ficou mais de 5 minutos à espera sem fechar.
- Percepção em volta: quem mira no bot sem ser o alvo dele (`lastAttacker`, visto a cada passo, com linha de visão) encurta a trava de escolha para 0,3 s no Pesadelo e 0,6 s no Difícil e pesa `flankBonus` por nível acima do Médio na escolha. Criatura não entra: ela fica no alvo até ele morrer. Só testes automáticos; falta ver no jogo.
- Medidor de pontaria (`aim_sim_test.go`): alvo simulado lido a cada 100 ms, tiro julgado contra a posição real. Com a mira nova o Pesadelo acerta cerca de 92% contra quem corre a 16 m; com a antiga, cerca de 60%. No jogo as armas dos bots mataram só 4 vezes em 5 minutos, muito abaixo dos dois números, então o que faltava não era pontaria: a suspeita é o tiro na postura de andar mirando, que o jogo não animava. Falta uma partida para confirmar.
- Invisibilidade do Hunk: `SurvivorStealth.updateRemote` lê o bit "ativa" do slot (0x1 no slot 1, 0x10 no slot 2) nos bits de habilidade do comando e chama `endStealth` no primeiro quadro sem ele. O bot soltava o bit junto com o botão (0,75 s). Agora mantém 0x1 por `hold + active`, e solta ao atirar ou usar a lâmina. A pessoa via o Hunk em T-pose deslizando; a ligação com isso é hipótese, falta ela ver no jogo.
- Tiro por dificuldade (28/12, depois de a pessoa ganhar de 599 a 237 no Pesadelo e dizer que eles "demoram a reagir, erram demais e não atiram pra matar"): `grip()` reduz as penalidades de surpresa e de tiro difícil (Difícil 0,6, Pesadelo 0,3), `quick()` encurta a reação (0,85 e 0,6), e o corte de rajada de longe saiu do Pesadelo. Os números do launcher não mudaram.
- Mira adiantada demais (28/12): em duas partidas da pessoa no Pesadelo os 5 bots somaram 4 mortes com arma em 5 minutos (placar 891 a 132). `lead` era usado como segundos de antecipação (0,29 no Pesadelo, 0,08 no Fácil), mas o tiro é um raio lançado pelo host na hora. O atraso real é a idade da posição (lida a cada 100 ms) mais uns 30 ms. `leadTime` em `brain.go` antecipa só isso, na fração `lead/0,29`. Dedução pelo placar e pelo código; falta ver o placar de uma partida nova.
- Habilidades dos humanos (28/12, lido nos dados do jogo por uma investigação com segunda checagem): o lugar da habilidade é a posição na lista do personagem (`SkillSetting.getActionSkillSetting` 0x140fdf590) e o tipo de animação é `ActionSkillSetting.skillMotionType` (corpo inteiro, tronco ou nenhuma). Quem hospeda aceita o que o remoto manda sem conferir (`RemoteSurvivor.usercmdHandler` 0x140c9a1d0). A tabela antiga, chutada, errava o lugar em 8 de 11 personagens e o tipo em 10 de 22 habilidades: em uma partida, 92 de 144 usos pediam um par que o personagem não tem. Que isso é a causa da T-pose é dedução, não foi visto no jogo. Lugar 1: Kick, ETrap, HiddenBlade, HotDogger, ChargeFist, BackFlip, FlashGrenade, Turret, AttackStance, SonicJam, KillerBeeShot. Sem animação própria (sem ordem, só os bits): WingShooter, Stealth, AttackStance. Em aberto: KillerBeeShot e outras classes com `getRemoteBits` próprio podem precisar de mais bits; WingShooter e AttackStance podem durar só o tempo do aperto.
- Criaturas (mesma investigação): nenhuma tabela de controle (`BOWPlayerControlActionTable`) mapeia o bit 0x8; o "ataque pesado" não pedia nada e prendia o bot no lugar (105 usos em uma partida). Desligado. Não mexido, por falta de prova no jogo: o R1 do Fat Molded é liga/desliga (o segundo aperto encerra o reforço com um golpe), a energia começa cheia e não em 60, e a autodestruição só foi aceita em 6 de 24 apertos.
- Itens (mesma investigação): quem hospeda dá o item a qualquer corpo que encoste no ponto, inclusive bots; em três partidas os bots pegaram 5, 6 e 9 itens andando por cima, mas nenhuma cápsula viral. A contagem de cápsulas fica só em quem hospeda (`PlayerCondition.HoldVirusCount`, máximo 2). Fazer o bot desviar até a cápsula exige ler os pontos de item na memória do jogo (singleton `ItemHost`); estimado em 3 a 4 horas, não feito.
- Vida e mortes (mesma investigação): a vida de cada jogador fica em `PropertiesSyncSystem` (ponteiro estático em imagem+0x7c79f18), cifrada (Feistel de 16 bits, 3 rodadas); sobreviventes têm cópia simples em `SurvivorStatus`+0x240. Nada disso foi lido com o jogo aberto; não usado ainda.
- Instalação (28/12): `installSelf` abria o programa instalado quando a versão era igual, então todo arquivo de teste da RC6 aberto com dois cliques rodava o instalado antigo (os testes da pessoa das 14:50 e das 16:04 rodaram a montagem das 11:34). Agora o arquivo leva a hora da montagem (`update.Built`, gravada no registro ao instalar) e o mais novo substitui o instalado.

## Visual montado no PC (29/12/2026)
- Motivo: o `logo.pak.gz` que ia no exe levava 4 telas de carregamento, 3 de resultado e 4 arquivos de texto do jogo, modificados. Isso contrariava a regra de não distribuir arquivos do jogo. Agora o exe leva só `marca.bin.gz` (a logo do título já em BC7 e a logo com sombra em três tamanhos), e o visual é montado no PC de cada pessoa, do `re_chunk_000.pak` dela, como já era com o Passe e os pacotes.
- `montar.js`, `textos.js` e `lib.js` viraram Go (`visualmake.go`, `visualtext.go`, `bc.go`). Os compressores dão o mesmo resultado do `bc.js`, bloco por bloco (22.648 blocos conferidos). Os quatro arquivos de texto saem iguais aos do pacote antigo, menos o das novidades (`Msg_UpdateInfo_TU3`), que o antigo trazia com sobras de montagens anteriores; o texto mostrado é o mesmo.
- Achado: os `resultado-*.png` tinham sido abertos como se o cabeçalho da textura tivesse 56 bytes, e ele tem 72 (RPD e Baker) e 184 (Vilarejo). Por isso o fundo debaixo da logo, nas telas de resultado, saía deslocado alguns pixels. A montagem no PC lê a textura direto do jogo e não tem esse defeito.
- A logo do título é refeita pelo `pecas.js` com o ffmpeg de hoje; 2.173 dos 32.768 blocos diferem do pacote antigo em poucos níveis de cor (outra versão do ffmpeg).
- `visualVersion` passou a 9: quem já tinha o visual recebe o novo na primeira vez que abrir o jogo. A montagem leva cerca de meio segundo.
- Jogo com arquivos diferentes dos conhecidos: o visual fica de fora, com aviso (`ErrNoLook`), e o Passe e os pacotes entram do mesmo jeito.
- As versões antigas e o histórico do git ainda têm os arquivos; tirar de lá é uma decisão à parte.

## 1.0.0: relógio, mensagens perdidas e dificuldades (29/12/2026)
- Cronômetro parado: na partida das 00:39 de 29/12, os bots 4 e 5 perderam cerca de 15 mensagens seguidas no fim da contagem e nunca confirmaram a etapa. O bot confirmava ao jogo a mensagem de número mais alto que tinha visto (`AckOnly`), mesmo com um buraco antes, e o jogo não reenvia o que já foi confirmado. Agora a confirmação para no buraco. Além disso, quando um bot sabe de uma etapa, os outros confirmam 1,5 s depois, e o socket guarda 4 MB (o Windows guarda 64 KB, e a suspeita é que a rajada do fim da contagem não coube). Coberto por testes; a perda não foi reproduzida no jogo.
- Relógio: `GameModeCountDownAction.start` (0x14188c890) lê `DeathGameModeLevleSetting.GameTimeLimit` (300; os vizinhos são TimeToStart 3 e TimeToEnterFinalState 60) e passa para `GameModeTimeManager.setup`. Só quem hospeda conta; os outros recebem o tempo que falta (`RemainTime`). Por isso trocar esse número na memória do jogo de quem hospeda, antes da contagem, muda o relógio de todos. `internal/keeper/clock.go` faz isso, só se o código do jogo naquele ponto for, byte a byte, o conhecido. Com 1 minuto, a etapa final do jogo (último minuto) começa junto com a partida.
- O código esperado foi conferido na memória do jogo aberto. Visto no jogo em 29/12, em uma cópia de testes: 1 minuto no Fácil e 7 minutos no Médio, na mesma sessão, com o fim aos 60 e aos 420 segundos; e 2 minutos com dois jogos (dono e amigo, pelo endereço do Radmin) e 4 bots, com o mesmo tempo nas duas telas, mesmo com o ajuste do amigo em 300. Na Partida com Senha, com a sala criada pelo dono do servidor e um amigo dentro, também: 2 minutos nas duas telas. Num dos testes o jogo do anfitrião parou no meio, com o relógio parado nas duas telas: a memória do PC tinha acabado (evento 2004 do Windows, dois jogos de 10 GB e uma máquina virtual de 19 GB). Quem vê a partida congelar deve olhar isso primeiro.
- Em uma versão desconhecida do jogo vale o jeito antigo: a duração certa, com o relógio partindo de 5 minutos, e só quando o segundo lugar da partida é de um bot (é ele quem manda a mensagem). Se a partida roda no jogo de um amigo, ela dura 5 minutos. Para isso ser raro, quem está no PC do servidor é sempre o anfitrião da Partida Padrão.
- Dificuldades: medido em simulação contra alvo correndo a 16 m, acertos por segundo: Fácil 0,1, Médio 0,9 para 0,6, Difícil 3,1 para 2,3, Pesadelo 5,8 sem mudança.
