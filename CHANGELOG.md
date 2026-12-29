# Changelog

## 1.0.0 (29/12/2026)

A primeira versão final do RE:NASCIDO.

### Adicionado
- **Duração da partida também com amigos:** quem abre o servidor escolhe de 1 a 30 minutos, e dá para mudar com ele aberto. Vale a partir da próxima partida. Na Partida com Senha, vale quando é você quem cria a sala.
- **Passe Premium e pacotes com opção própria**, logo abaixo de "Colocar a conta no máximo". Cada um liga e desliga sozinho. Os dois vêm ligados, como antes.

### Alterado
- **Fácil, Médio e Difícil estão mais fáceis**, com uma diferença clara entre um nível e o outro. Os bots desses níveis demoram mais a reagir, erram mais, atacam em sequências mais curtas, usam menos habilidades e recebem menos cápsulas de vírus. No Fácil, eles também se juntam menos contra você. O Pesadelo não mudou. Quem usava um desses níveis passa para os números novos sozinho; a dificuldade Personalizada fica como está.
- **O programa só oferece versões finais.** Versões de teste nunca mais aparecem como atualização para ninguém.
- **O visual dentro do jogo agora é montado no seu PC.** Antes o programa trazia as telas de carregamento, as de resultado e alguns textos do jogo já modificados. Agora ele traz só a logo e as frases do RE:NASCIDO, e monta o resto a partir do seu jogo, na hora de preparar, em menos de um segundo. O que você vê no jogo é o mesmo. Quem já tinha o visual recebe o novo sozinho, na primeira vez que abrir o jogo.
- **Os mapas dos bots também são montados no seu PC**, a partir do seu jogo, na primeira vez que o servidor liga. Leva menos de um segundo, e o resultado é igual ao que vinha pronto.
- **Menos coisa do jogo aqui:** saíram do repositório as imagens de fundo, os mapas prontos e a cópia da resposta do servidor oficial. Continuam no programa uma partida gravada da rede, os números que o jogo usa para reconhecer objetos e o equipamento de cada personagem, que os bots precisam para entrar na partida.
- **Biblioteca que lê o arquivo do jogo atualizada** (klauspost/compress 1.21.0), com a correção de duas falhas de segurança conhecidas.

### Corrigido
- **Relógio da partida com a duração errada:** com outra duração escolhida, o jogo mostrava 5 minutos e acabava antes, ou parava o relógio no começo. Agora ele conta a partir do tempo escolhido, na tela de todos.
- **Partida presa com o relógio parado:** se um bot perdia mensagens do jogo no começo da rodada, ele nunca avisava que estava pronto, e o tempo não andava para ninguém. Agora o bot pede de novo o que perdeu, os outros cobrem a falta dele, e o servidor guarda mais mensagens quando elas chegam todas juntas.
- **Fundo deslocado atrás da logo nas telas de resultado:** um pedaço do cenário aparecia fora do lugar em volta da logo. Agora a logo é aplicada direto sobre a imagem do seu jogo.

## 1.0.0 RC7 (28/12/2026)

Só a inteligência dos bots mudou, e vale para a partida sozinho e com amigos.

### Corrigido
- **Habilidades dos bots humanos que não apareciam:** o jogo espera um segundo sinal para soltar o efeito (a granada sair da mão, a cura entrar, o drone decolar), e os bots só mandavam o primeiro. Agora mandam os dois. Os efeitos que duram, como a resistência do Chris, a visão noturna e as posturas, ficam ligados em vez de acabar em menos de um segundo.
- **Bot parado depois de virar criatura:** enquanto o corpo se transforma ele não obedece, e o bot entendia que havia uma parede na frente, até se cercar sozinho. Agora ele espera a transformação e recomeça a andar quantas vezes for preciso. Se ficar parado depois disso, larga o ataque e sai andando.
- **Hunk e Ada em pose T:** o gancho da Ada e as duas habilidades do Hunk (a invisibilidade e a lâmina) apareciam sem animação no corpo de um bot, e eles deixaram de usá-las. A Ada luta com a arma e o chute, o Hunk só com a arma, e ele agora informa ao jogo a arma certa.
- **Golpes de corpo inteiro cortados no meio:** o chute e o soco têm tempo de terminar antes de o bot voltar a andar e atirar.
- **Habilidades na hora certa:** o chute e o soco só saem com o alvo ao alcance, e a Claire só se cura quando está ferida.
- **Bots não reagiam a tiros nas costas:** agora percebem a vida cair, descobrem quem atirou e se viram, mais rápido quanto maior a dificuldade.
- **Deslize nas escadas:** eles andam mais devagar em degraus e rampas.
- **Bot preso na quina de uma porta:** ele percebe em meio segundo que o corpo não sai do lugar, dá um passo para o lado e segue.

### Adicionado
- **Bots buscam ervas, vírus e munição:** fora de combate, o bot ferido vai até uma erva verde, e o bot com menos de duas cápsulas de vírus vai atrás delas para voltar como uma criatura mais forte, mesmo que estejam do outro lado do mapa. Dois bots não vão atrás do mesmo item, e eles só largam a busca se levarem tiro ou se um inimigo chegar perto.
- **Mais variedade de criaturas:** o jogo põe poucas cápsulas de vírus no mapa, e quase todo bot voltava como Fat Molded. Agora parte dos bots recebe uma cápsula durante a vida, e às vezes duas, mais no Pesadelo e menos no Fácil. As do mapa e as suas não mudam.
- **Munição dos bots acaba** quando Munição infinita está desligada: cada vida começa com um pente e mais 150 tiros, e o bot procura uma caixa quando a reserva fica baixa. Se não houver caixa ao alcance, ele recebe um pente depois de alguns segundos.

### Alterado
- **Criaturas usam mais as próprias habilidades:** o custo de energia do Jack, do Super Tyrant e do Lycan agora é o do jogo, elas nascem com a barra cheia, não gastam a habilidade durante a transformação e seguram o botão até o golpe anterior terminar, para o jogo não ignorar o pedido.

## 1.0.0 RC6 (28/12/2026)

### Corrigido
- **Arquivo novo que abria o programa antigo:** quem já tinha a RC6 instalada e abria um arquivo mais novo da mesma versão continuava no programa antigo, sem aviso. Agora o arquivo montado por último substitui o instalado.
- **Habilidades dos bots humanos que não apareciam:** cada personagem tem as duas habilidades em uma ordem e com um tipo de animação próprios, e a tabela dos bots estava trocada para 8 dos 11 personagens. Dois em cada três usos pediam ao jogo uma habilidade que o personagem não tem. A tabela agora é a dos dados do jogo, e a invisibilidade do Hunk usa o lugar certo.
- **Criatura parada dando golpe no ar:** os bots de criatura usavam um "ataque pesado" que nenhuma criatura tem; o jogo ignorava e o bot ficava parado. Era o golpe mais usado por eles. Saiu.
- **Passe Premium e pacotes que sumiam:** o jogo apagava a lista de pacotes toda vez que voltava à tela de título (bastava a conexão cair) e mostrava "O seguinte conteúdo foi removido". Agora o RE:NASCIDO impede isso enquanto o jogo está aberto, e os pacotes ficam até você fechar o jogo. Nenhum arquivo do jogo é alterado.
- **Partida com amigos e bots que travava em 96%:** o jogo de quem entrava nunca terminava de carregar quando havia bots na partida, e um minuto depois todos tinham que fechar o jogo. Os bots agora respondem ao jogo do amigo o que ele espera de cada participante, e a partida carrega e segue até o fim com amigos e bots juntos.
- **Bots parados a partida inteira:** se o servidor encontrava o jogo no instante em que ele abria, ficava sem saber onde ler as posições e os bots não saíam do lugar até o jogo ser fechado. Agora ele tenta de novo até conseguir.
- **Partida com Senha que não iniciava:** com bots na sala, a opção de iniciar sumia para quem a criou, porque o jogo espera o "pronto" de todos. Agora a Partida com Senha é só entre pessoas: nenhum bot entra nela, qualquer que seja a opção escolhida, e quem criou a sala inicia quando os amigos estiverem prontos.
- **Sala com senha que fechava em 2 minutos:** quem criava a sala e esperava um amigo era tirado dela depois de 2 minutos, com o aviso "Você foi removido(a) da partida pelo anfitrião devido a um longo período de inatividade". Agora a sala espera 15 minutos.
- **Ctrl+V na senha da sala** colocava um "V" na frente da senha.
- **Painel dentro do jogo** piscava enquanto estava aberto. Agora ele é sólido o tempo todo.
- **Instalador com o jogo fora da Steam:** ao escolher Externo, aparece logo abaixo o botão para mostrar a pasta do jogo, e Instalar só libera depois que a pasta é escolhida.

### Adicionado
- **Pular a abertura do jogo**, em Opções > Jogo: o jogo abre sem mostrar as logos, e o RE:NASCIDO passa sozinho pelo aviso da abertura e pela tela de título até o menu. Vem desligada. As logos são puladas na memória do jogo aberto, sem mexer em nenhum arquivo dele; se o jogo não for a versão que o programa conhece, elas são passadas uma a uma com a tecla, como antes.
- **Completar a Partida Padrão com bots** (antes "Bots com amigos") pode ser ligado e desligado a qualquer momento, com o servidor aberto, no launcher e no painel dentro do jogo (F8). Ligado, os bots ocupam os lugares que sobrarem na Partida Padrão, junto com você e os seus amigos. Na Partida com Senha só entram pessoas.

### Alterado
- **Visual do RE:NASCIDO** vem ligado, com uma explicação direta do que ele faz, e pede confirmação antes de desligar.
- **Conta no máximo** deixa claro que é opcional e vem desligada.
- **Mira dos bots mais humana**, em todas as dificuldades: erram mais de longe, contra quem corre de lado e no primeiro disparo depois de achar alguém, e firmam a mira depois de alguns disparos no mesmo alvo. Sair da vista deles faz a mira recomeçar.
- **Bots reagem como gente:** mais rápido ao que está na frente, mais devagar a quem aparece de lado, por trás ou de longe, e na hora a quem acabou de acertá-los. Dá para ganhar o primeiro tiro de qualquer bot, também no Pesadelo, chegando por onde ele não está olhando.
- **Bots que lutam como gente, em todas as dificuldades:**
  - **Habilidades na recarga real do jogo:** os bots apertavam habilidade a cada 1 ou 2 segundos no Pesadelo, e cada uma os deixava parados por um instante. Agora cada habilidade só volta quando o jogo a recarrega (5 a 15 segundos, lidos dos dados do jogo). A dificuldade muda só o tempo que o bot leva para perceber que ela voltou.
  - **Criaturas com a barra de energia de verdade:** as habilidades das criaturas gastam a mesma energia que gastam para uma pessoa e esperam a barra encher.
  - **Combos:** colada em você, a criatura emenda um ataque no outro. No Pesadelo ela não dá respiro enquanto você estiver ao alcance; no Fácil e no Médio sobra uma brecha entre os combos para fugir ou revidar.
  - **Criatura não larga a vítima:** fica em cima do mesmo alvo até ele morrer. Só desiste se o perder de vista por 6 segundos, ou para revidar em quem bate nela de perto.
  - **Mira em quem se move:** os bots miravam até 1,4 metro à frente de quem corria, e o tiro neste jogo acerta na hora; só quem ficava parado levava tiro, e quanto maior a dificuldade, pior. Agora a mira antecipa só o atraso real, e a dificuldade diz quanto desse atraso o bot compensa.
  - **Tiro para matar no Difícil e no Pesadelo:** eles reagem mais rápido, sentem menos o alvo longe, correndo ou vindo de lado, e não cortam mais a rajada para 2 a 4 tiros de longe. No Pesadelo a pausa entre rajadas também é menor. Fácil e Médio não mudam.
  - **Hunk invisível de verdade:** a invisibilidade do bot acabava em menos de um segundo, no meio da própria animação. Agora dura o tempo do jogo, e termina quando ele atira ou usa a lâmina.
  - **Bot que olha em volta:** no Difícil e no Pesadelo, o bot que está em cima de alguém e recebe a mira de outra pessoa, de lado ou por trás, vira para ela em menos de um segundo. No Fácil e no Médio ele termina o que estava fazendo primeiro.
  - **Bot deslizando ao atirar:** o bot andava com a arma apontada, e o corpo deslizava sem mexer as pernas. Agora ele atira parado e se move correndo, de arma baixa: dá a rajada, corre para outro ponto, para e atira de novo.
  - **Bot batendo no vento:** depois de matar alguém, a criatura continuava atacando o corpo caído. Agora o bot larga quem ficou imóvel enquanto apanhava e vai atrás de quem está vivo.
  - **Bot que passava reto:** com dois bots já em cima de uma pessoa, um terceiro a ignorava mesmo com ela parada na frente dele. Agora quem está à vista a até 9 metros nunca é deixado para os outros.
  - **Criatura parada perto do alvo:** ela parava na distância de uma habilidade pronta mesmo sem ver o alvo, ou sem conseguir usá-la, e ficava ali sem atacar. Agora só para com o alvo à vista, e se a habilidade não sair em meio segundo ela parte para o corpo a corpo.
  - **Golpe de perto:** com o chute, o soco, a lâmina ou a investida prontos, o bot vem para cima atirando, acerta e volta a atirar, em qualquer dificuldade.
  - **Hunk furtivo:** fica invisível, para de atirar e vai buscar você com a lâmina. No Difícil e no Pesadelo ele dá a volta para chegar pelas costas.
  - **Contra criatura:** o bot sobrevivente recua atirando e rola para fora do alcance quando ela encosta.
  - **Alvos:** entre uma pessoa e um bot parecidos, o bot escolhe a pessoa. No máximo dois bots vão na mesma pessoa ao mesmo tempo, a não ser que ela esteja colada neles.
- O projeto passa a ter nome próprio em tudo: código, pastas, textos do launcher e página do projeto.
- O `RE-NASCIDO.exe` agora mostra nome, versão e licença em Propriedades > Detalhes.

## 1.0.0 RC5 (27/12/2026)

### Bots, fúria e dificuldade
- **Transformação corrigida:** a forma de cada corpo vem do prefab autoritativo (`Character/Player/...` ou `Character/BOW/...`) recebido junto da criação, não mais da paridade do nome/spawn. Um jogador transformado em criatura nunca recebe carência de renascimento, continua sendo alvo mesmo colado ao bot e mantém a fúria que o bot já tinha contra ele. Criaturas agora atacam **todos** os jogadores (humanos e transformados), inclusive quando estão ao lado; quem chega perto interrompe a trava de escolha de alvo.
- **Habilidades dos sobreviventes:** o campo `St8c` (`skillBits`) agora é preenchido de verdade (Active+Trigger na borda, Active durante a execução, liberação com aumento de PrecedeID), junto do pedido `Precede` correto para cada personagem e tipo de movimento (corpo inteiro vs parte superior). Bots usam habilidades de ataque, defesa, dispositivo e buff em aproximação, luta, recuo e perseguição, não só parados atirando. Tabela por personagem em `internal/bots/skills.go` (Leon, Claire, Hunk, Jill, Chris, Ada, Umber Eyes, Canine, Lobo, Night Howl, Tundra e fallback).
- **Criaturas:** mapeamento real dos controles (R1 = Habilidade Ativa 2 / `SPECIAL_SKILL` `0x10`, L1 = Habilidade Ativa 1 / `ULTIMATE_SKILL` `0x20`) e perfil honesto por BOW: Fat Molded usa R1 Enrage (buff sem travar o movimento; segundo R1 = salto) e L1 Self Destruct só corpo a corpo (2,2 m) depois de lutar enfurecido no Difícil/Pesadelo, nunca a 4,5 m; Hunter usa R1 Acid Spray à distância (8 m, com `LookAt`) e L1 Devour só colado (2,2 m); Jack usa R1 Whirlwind (4,5 m) e L1 soco (2,1 m); Super Tyrant usa R1 salto (5,5 m) e L1 dash (7 m); Nemesis usa R1 Rocket Launcher (segura ~0,85 s mirando e solta para disparar, longo alcance) e L1 tentáculos (8 m); Lycan/desconhecidos ficam em alcance curto. Nenhuma habilidade começa fora do alcance real, sem LOS/proximidade ou sem o corpo virado; ataques segurados enraízam o cérebro, não brigam com o caminhar e são cancelados se o alvo morrer, trocar, mudar de andar, sumir atrás de cobertura ou sair do alcance. Histerese de 0,35 m no `creature_follow` e recuperação de 0,12 s acabaram com o tremor de start/stop; cada BOW tem velocidade de caminhada própria em vez de ganhar +15% no Pesadelo. Morte por Self Destruct não culpa um jogador aleatório pelo rancor. Ataque pesado (`HEAVY_ATTACK`) entra no Difícil/Pesadelo.
- **Fúria persistente e personalidades:** o bot é uma entidade só entre sobrevivente e criatura e entre partidas do launcher. Mortes para um jogador geram rancor por slot que cresce com o número de mortes, sobrevive à transformação do jogador e do próprio bot, e influencia escolha de alvo, foco da mira, uso de habilidades, aproximação, riscos e erros impulsivos — com limite para nunca ignorar alguém bem na frente. O humor muda a cada poucos segundos e após mortes entre sete personalidades (calmo, agressivo, vingativo, cauteloso, imprevisível, sangue-quente, estrategista), escalado pela dificuldade.
- **Nova dificuldade Pesadelo:** quarta opção no seletor (Fácil, Médio, Difícil, Pesadelo, Personalizada), com reação, mira, memória, habilidades, fúria e mecânicas mais agressivas. Fácil/Médio usam habilidades raras e lentas; Difícil/Pesadelo usam todas com frequência crescente. Configurações salvas de RC3/RC4 são migradas automaticamente para os novos presets.
- **Táticas extras:** rolagem com três cargas de stamina e recarga (só contra ameaça a até 24 m), direção de rolagem buscando cobertura, recuo para cobertura no mapa, perseguição de criatura com interceptação pela velocidade do alvo, chance de reposicionamento/strafe por personalidade, variação do ângulo de flanco, e foco de mira/reação ajustados por humor e fúria. Bots agressivos com habilidade corpo a corpo pronta avançam até o alcance dela (`WantClose`/pressure) e priorizam essa habilidade em vez de buffs à distância.
- **Fim do tremor e conflito de comandos:** postura de tiro (`HOLD_WHEEL|FOCUS_HOLD`) mantida durante toda a rajada em vez de alternar a cada tiro; habilidades de corpo inteiro enraízam o movimento e travam esquivas até terminar (antes uma rolagem cortava a skill no meio); início de skill já zera o movimento no mesmo tick; fim de skill emite um frame limpo (`St8c=0`, `PrecedeID+1`) com 0,16 s antes de encadear a próxima; recarga e skill não começam durante o deslocamento da rolagem; criaturas mantêm fase de caminhada estável com histerese e não sobrescrevem mais o `rotationY` enquanto andam (paravam de brigar com `WHEEL`/`watchDirTarget`).
- **Disciplina de gatilho e munição:** rajadas encurtam no longo alcance e contra alvos rápidos; o tamanho é limitado quando o pente está baixo (não esvazia o pente numa rajada), recarga tática acontece entre rajadas com munição baixa quando o alvo não está colado, e em curta distância só recarrega quando o pente está quase seco; pausas variam com paciência/impulso/estratégia.
- **Pesadelo mais inteligente, não só números no máximo:** valores brutos de mira/reação do Pesadelo deixaram de ser todos o extremo máximo; a força vem de táticas exclusivas do nível 3 (foco coordenado com menor custo de multidão, aproximação para skills corpo a corpo, flanco variado, maior intensidade de humor/fúria, cadência de habilidades e uso real das habilidades dos BOWs), mantendo velocidade honesta e sem trapaça de status.
- **Formulários e telemetria:** logs de bots mostram variante, humor, alvo, morte/ranque e cada habilidade de sobrevivente/criatura usada; novos testes cobrem classificação por prefab, alvos transformados, fúria, personalidades, sequência de `St8c`/`PrecedeID` e habilidades de criatura emitidas pelo fluxo real.


## 1.0.0 RC4 (27/12/2026)

### Adicionado
- **Relatar um bug** e **Sobre**, em Opções > Sistema > Programa: o primeiro abre a página de problemas do projeto no GitHub; o segundo explica o que é o RE:NASCIDO, de onde veio e os créditos.
- **Moedas RE** no "Colocar a conta no máximo": todas as de sobreviventes e criaturas são desbloqueadas no nível máximo, junto com os itens. Continuam só na conta no máximo, e **Voltar ao meu progresso** desfaz.
- Quatro ajustes finos novos para os bots na dificuldade Personalizada: velocidade da mira, antecipação do alvo, memória do alvo e uso de habilidades.

### Alterado
- **IA dos bots repensada** nas três dificuldades: perseguem, se aproximam, recuam, flanqueiam, empurram atrás de quem sumiu da vista, desviam e miram com antecipação e velocidade de mira. Longe do alvo (além de `catchup`) correm com a arma abaixada; em combate recarregam durante as pausas quando a munição está baixa, procuram cobertura sem linha de visão para recarregar, dão prioridade a criatura colada e só usam habilidades quando estão lutando. As dificuldades mudam também a mira, a memória e a chance de usar habilidades.
- **Bots zumbis/criaturas** perseguem só os sobreviventes, param na distância de ataque, atacam sem parar e usam as habilidades especiais e a definitiva conforme a dificuldade. Quando não há ninguém para perseguir, andam pelo mapa em vez de ficar parados.
- **Bots sobreviventes** usam as habilidades do personagem em combate e continuam atirando enquanto andam e desviam.
- **Conquistas no Externo** agora acompanham o registro do próprio jogo no save, além da lista da emulação e da cópia do launcher: o que o jogo marca como concluído aparece no launcher, e o que é marcado no launcher vale no jogo.

### Corrigido
- Bots criaturas ficavam parados olhando para outros zumbis em vez de perseguir e atacar os sobreviventes.
- Um bot podia ser tratado como criatura ou sobrevivente errado quando a rodada recomeçava, e ficava parado ou com comportamento trocado.
- Conquistas ganhas jogando no modo Externo não apareciam no launcher nem no save quando o emulador não registrava.
- Na troca de um bot por uma pessoa, a pessoa que herdava o lugar não é mais tratada como bot nem como criatura pela IA dos outros bots; a lista de jogadores da conexão é atualizada na hora em que o bot sai; e uma sala de 2 lugares não perde mais a conexão quando o amigo entra no lugar do bot. O sinal de conexão também é renovado se a contagem inicial já tinha vencido.
- O launcher podia abrir duas janelas independentes se fosse clicado duas vezes na inicialização, e duas cópias do arquivo baixado podiam tentar instalar ao mesmo tempo.
- Alterações feitas imediatamente antes de uma ação do painel podiam ser descartadas; cliques em fechar durante uma ação longa não respondiam; abrir uma página de leitura dentro de outra perdia o destino do botão Voltar; e o diagnóstico de falha ao abrir o jogo podia ser pulado se um diálogo estivesse aberto.
- Criar ou remover atalhos nas opções mexia também no bloqueador de conquistas e no firewall; agora mexe só nos atalhos.
- A remoção não desinstalava o bloqueador de conquistas e podia apagar atalhos antes de detectar que o jogo estava aberto ou que o DLL não podia ser restaurado.
- Erros do painel/setup/save apareciam sem tradução em inglês e espanhol, e erros antigos de firewall/pastas não eram reconhecidos pelo tradutor.
- Textos do helper de conquistas da Steam eram lidos com um índice calculado em uma cópia aparada diferente da usada no corte.
- “Conta no máximo” não permitia voltar ao progresso guardado quando o save atual tinha sido apagado ou corrompido.
- A conta podia ficar marcada como conquistada no painel sem estar no save do jogo ou na lista da emulação, e a sincronização simultânea podia perder conquistas ou gravar um save parcial.
- Um visual antigo, quebrado ou de outro mod podia ser aceito só pelo marcador ou sobrescrito; o marcador era gravado antes do pak, deixando o visual parecendo instalado quando a troca falhava.
- Um pak com contagem de entradas absurda, tamanho declarado gigante ou compressão maior que o declarado podia causar consumo excessivo de memória ou pânico; mapas de navegação com célula inválida podiam quebrar os spots dos bots; offsets do cenário podiam estourar em arquivos modificados.
- Amenidades do launcher: perda de captura do mouse deixava um arraste preso, o clipboard podia ser usado sem bloqueio válido, e uma falha ao criar o alvo D3D deixava o alvo parcial para o quadro seguinte.
- A tecla do painel alternava duas vezes quando ficava pressionada, e o painel ficava com escala antiga ao mudar de monitor.


### Segurança e estabilidade
- **Servidor e entrada de amigos:** a resposta de descoberta do servidor agora é assinada com IP, porta e dados do anúncio; a resposta de entrada também é assinada, e o endereço precisa bater com o servidor contactado. Nonces de jogadores são validados e únicos.
- **Sessões e transporte:** quem é removido da sala perde a sessão na hora; alertas DTLS fortes só encerram conexões autenticadas; o primeiro contato DTLS é respondido sem alocar estado; limites de memória e de pacotes foram adicionados a streams, fragmentos, listas retidas, mensagens e bots.
- **Servidor HTTP local:** páginas da web abertas no navegador não conseguem mais falar com a API local nem com o WebSocket de notificações; tipos de conteúdo de formulário também são recusados.
- **Launcher:** uma segunda abertura não cria outra janela nem outra instalação; configurações são gravadas de forma atômica e não se perdem ao fechar durante uma alteração; a janela fecha de forma limpa durante ações longas.
- **Instalação e remoção:** o bloqueador de conquistas é instalado de forma atômica, recria o marcador se ele sumir e restaura o DLL original mesmo sem o marcador; a remoção limpa também regras amplas do firewall, confirma a limpeza e só apaga atalhos depois de validar o jogo; o executável do jogo configurado é respeitado também ao remover e ao instalar.
- **Firewall e ferramentas do sistema:** `netsh.exe` e `rundll32.exe` são chamados pelo diretório de sistema real, não por `PATH`/`SystemRoot`; a pasta do jogo só é aceita com `re_chunk_000.pak`.
- **Save, conquistas e conta no máximo:** escrita atômica com temporário único e verificação antes da troca; `Unlock`/`SetCleared` não deixam o save pela metade em erro; sincronização de conquistas serializada; “Voltar ao meu progresso” funciona mesmo com o save atual apagado ou corrompido.
- **Arquivos do jogo:** o visual só é reconhecido com o pak válido, outro mod nunca é sobrescrito, o marcador é gravado depois do pak e os arquivos embutidos não são descompactados a cada checagem; leitura de pak, navegação e offsets do cenário têm limites contra arquivos malformados.
- **Painel no jogo:** o executável externo configurado é reconhecido, a tecla não alterna mais por auto-repeat e o DPI acompanha a mudança de monitor.
- **Mensagens e versão:** erros de instalação, save, firewall e pastas aparecem traduzidos em PT/EN/ES; o build injeta a versão da tag para o executável e a release nunca ficarem diferentes.

### Ainda não testado
- Uma partida completa com o jogo real nesta RC4 (bots, criaturas e dois PCs pelo Radmin VPN), nem conquistas em um perfil real da Steam.
- O fluxo completo de instalação/remoção/UAC em um Windows limpo e o jogo aberto durante atualização/remoção; os testes no Windows cobriram o launcher, o painel, o setup (atalhos, bloqueador, save), a rede e os arquivos do jogo.

## 1.0.0 RC3 (27/12/2026)

### Adicionado
- **Passe Premium e pacotes de visuais** liberados para todo mundo. Eles saíram da loja e não dá mais para comprar. "Colocar a conta no máximo" libera todos os itens de uma vez, com a conquista do nível 10 do Passe de Batalha.
- **Conquistas**, em Opções > Jogo: mostra as 12 do jogo e libera todas ou só as escolhidas. Na Steam, são as do perfil da pessoa, e o launcher pergunta antes de mudar.
- No Externo, as conquistas ganhas jogando aparecem no canto da tela, com um som, e ficam guardadas no launcher.
- **Amigos**, no menu principal: quem está hospedando, quem está no seu servidor e quando cada pessoa apareceu. Dá para pôr apelido, deixar entrar direto, perguntar antes, bloquear, tirar do servidor e tirar da lista.
- O painel do jogo abre pelo controle: segure View + Menu. Dá para trocar por L3 + R3 ou desligar.
- Com o jogo na frente e uma sala aberta, Ctrl+V digita a senha da sala. O F8 também tem um botão para isso.

### Alterado
- A dificuldade ganhou a opção Personalizada, e os doze ajustes aparecem logo abaixo dela em Jogar com bots, Hospedar e Opções > Bots.
- "Completar com bots" vem ligado e preenche a partida até 6 lugares, qualquer que seja a quantidade escolhida em Jogar com bots.
- Copiar a senha copia só a senha, sem o texto em volta.
- Os bots escolhem o alvo entre todos na partida, pessoas e bots. Antes só iam atrás de quem hospeda.

### Corrigido
- Quem entrava no jogo de um amigo caía com "Caiu a conexão com a rede" poucos segundos depois de todos entrarem, quando havia bots: os bots não respondiam ao jogo dos convidados.
- Um bot podia ficar com o lugar de uma pessoa na sala com senha. Agora ele sai quando alguém chega.
- Quem fechava o jogo continuava ocupando um lugar vazio na sala.
- O lugar guardado para um amigo ficava vazio para sempre se ele não entrasse. Agora é guardado por 2 minutos, e depois um bot completa. Se o amigo chegar mais tarde, o bot sai.
- Quem hospeda podia ser desconectado quando um bot dava o lugar para uma pessoa.
- O launcher continuava mostrando os botões do controle quando a pessoa voltava para o mouse.
- O ícone na barra do Windows às vezes aparecia vazio.

### Ainda não testado
- Uma partida com bots entre dois PCs de verdade, do começo ao fim, depois destas correções. Os testes automáticos simulam os dois jogos.
- Os itens do Passe Premium e dos pacotes vistos dentro do jogo. O jogo reconheceu os 9 pacotes em uma cópia separada.
- Conquistas em um perfil da Steam. A conversa com a Steam foi testada com um emulador.
- O atalho do controle e o Ctrl+V da senha com o jogo aberto.

## 1.0.0 RC2 (26/12/2026)

### Adicionado
- Tudo em um programa só, o `RE-NASCIDO.exe`. Ele se instala sem administrador, prepara o jogo, hospeda, entra, se atualiza e se remove.
- O launcher acha os servidores na mesma rede, pelo nome. Ninguém precisa mandar nem digitar IP.
- Pedido para entrar: quem hospeda aceita cada pessoa uma vez, no launcher ou no F8.
- Jogar com amigos sem senha: todos vão em Partida Padrão > Organizar partida, e a partida começa quando todo mundo estiver procurando. Quem demorar mais de 1 minuto fica para a próxima. A sala com senha continua para quem quiser escolher o mapa.
- O launcher procura o jogo no PC na primeira vez e já preenche a pasta.
- "Jogar com bots" ganhou uma página própria, com quantidade, dificuldade, mapa e duração.
- Se o jogo não abrir, o launcher testa tudo sozinho e mostra só o que falhou.
- O F8, os avisos e as mensagens de instalar e remover agora aparecem em português, inglês e espanhol.
- Cada pessoa escolhe o próprio nome.
- Hospedar em qualquer VPN, ou na rede de casa.
- Aviso de versão nova, com atualização em um clique.
- O F8 de quem entra mostra a senha da sala.

### Alterado
- O menu principal mostra direto os três jeitos de jogar.
- Opções passou de cinco abas para três (Jogo, Bots e Sistema). O que quase ninguém usa foi para Avançado.
- "Overlay" agora se chama "Painel no jogo", e o nome do projeto é RE:NASCIDO em todas as telas.
- O launcher só pergunta antes de sair se houver amigos no servidor ou um jogo aberto.
- O Windows pede permissão para o firewall só na primeira vez, e não a cada partida.
- Os programas "Hospedar" e "Instalar Mod" saíram. Os ajustes, a lista de amigos e o visual de quem já usava são aproveitados.

### Corrigido
- Os amigos perdiam o acesso cerca de 40 segundos depois de o servidor abrir: o programa não reconhecia o próprio servidor ligado e apagava as regras do firewall.
- Em um PC lento, "Jogar com amigos" desistia depois de 10 segundos com "As regras do firewall não ficaram prontas". Agora espera até 1 minuto.
- O servidor derrubava da sala quem ficasse 10 segundos sem responder, o que acontece em um PC lento carregando o mapa. Agora espera até 1 minuto.
- Se quem hospeda fechasse e abrisse o servidor de novo, o amigo só voltava fechando o jogo. Agora o launcher dele continua tentando enquanto o jogo estiver aberto.
- A senha da sala aparecia sem a letra do final, que o jogo exige.
- Quando o jogo de alguém desistia de esperar em um PC lento, o servidor tratava como ataque e derrubava a conexão.
- Quem esperava os amigos na Partida Padrão por mais de 2 minutos ficava preso em "Procurando adversários" até reabrir o jogo. Agora a busca continua enquanto a pessoa estiver conectada.
- Em um PC lento, a partida com bots podia nunca começar: o jogo repetia um pacote antes de ver a resposta, os bots respondiam de novo com outro número, e o jogo passava a ignorar os bots.
- O launcher podia fechar sozinho depois de muito uso do F8 e dos avisos.
- Com o jogo já aberto, "Abrir o jogo" parecia não fazer nada. Agora traz o jogo para a frente.
- Se o jogo abrisse e fechasse na mesma hora, o launcher não dizia nada. Agora ele avisa e procura o motivo.
- O aviso de que o RE:NASCIDO foi removido saía no idioma do Windows, e não no escolhido.
- Na preparação, o launcher dizia "Jogo não encontrado" enquanto ainda procurava.
- Uma das dicas de carregamento cobria o texto "Mudar Dica".
- "Procurar atualização" culpava a internet quando a página do projeto não estava pública.
- "Testar tudo" acusava um problema na porta do servidor que não existia.
- Com o jogo ainda carregando, o F8 abria, mas as setas e o Enter não respondiam.

### Ainda não testado
- Uma partida entre pessoas do começo ao fim. Em duas máquinas virtuais sem placa de vídeo, o servidor junta os dois na Partida Padrão, mas os jogos são lentos demais e desistem antes de o mapa abrir. Pela sala com senha, os dois chegaram ao mapa e caíram logo depois.
- A atualização em um clique, que depende de o projeto estar público.
- Um controle de verdade.

## 1.0.0 RC (25/12/2026)

Primeira versão candidata pública. A numeração recomeça em 1.0.0.

### Adicionado
- Launcher nativo do Windows, no estilo dos menus do Resident Evil Requiem, em português, inglês e espanhol, com teclado, mouse e controle.
- Partidas contra 1 a 5 bots, com três dificuldades, 11 personagens e ajuste fino.
- Partidas com amigos pelo Radmin VPN, só para os IPs da lista, com regras temporárias no Firewall do Windows.
- Bots completando a sala com amigos (desligado por padrão).
- Overlay por cima do jogo (F8), avisos rápidos e código da sala automático.
- Origem do jogo: Steam ou Externo (uma pasta escolhida).
- "Conta no máximo", opcional, com o progresso anterior guardado.
- "Testar tudo", que confere jogo, servidor, rede, firewall e overlay.
- Instaladores "Hospedar" e "Instalar Mod", com guia ilustrado.
- Visual próprio dentro do jogo.

### Corrigido
- O jogo fechava sozinho perto de 2 minutos em partidas com bots.
- A tecla F8 não respondia dentro do jogo.
- O jogo parava na tela de EULA sem os servidores oficiais.

### Alterado
- A interface em HTML e WebView2 foi substituída pela janela nativa.
- O programa não chama mais o PowerShell para o firewall nem para o atalho.

### Ainda não testado
- Um amigo entrando de outro PC e uma partida entre pessoas.
- Um controle de verdade.
- Os instaladores no PC de outra pessoa.

