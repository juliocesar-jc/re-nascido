<div align="center">

**Português** · [English](README.en.md)

<img src="docs/media/banner.jpg" alt="RE:NASCIDO" width="100%">

# RE:NASCIDO

**O multiplayer do Resident Evil Re:Verse, de volta.**
Com outras pessoas pela internet, sem VPN, ou sozinho contra bots.

![Windows](https://img.shields.io/badge/Windows-10%20%7C%2011-1a1a1a?style=for-the-badge&logo=windows&logoColor=white)
![Go](https://img.shields.io/badge/Go-1.27.5-1a1a1a?style=for-the-badge&logo=go&logoColor=white)
![Idiomas](https://img.shields.io/badge/idiomas-PT%20%7C%20EN%20%7C%20ES-c8102e?style=for-the-badge)

[Trailer](#trailer) · [O que é](#o-que-é) · [Como jogar](#como-jogar) · [O launcher](#o-launcher) · [Dentro do jogo](#dentro-do-jogo-f8) · [Problemas](#algo-não-funciona) · [Segurança](#segurança) · [Tecnologias](#tecnologias) · [Montar](#montar)

</div>

<div align="center">
<img src="docs/media/launcher.gif" alt="O launcher em uso: menu, lista de servidores, código, hospedar, aceitar alguém, chat e placar da noite" width="800">
</div>

## Trailer

<div align="center">

| Trailer | Versão com outra música |
|:---:|:---:|
| [![Assistir ao trailer no YouTube](docs/media/trailer.jpg)](https://youtu.be/77dyty4q0oo) | [![Assistir à versão com outra música no YouTube](docs/media/trailer-2.jpg)](https://youtu.be/BIhXDr3Pnh0) |

<em>Clique para assistir no YouTube</em>
</div>

## O que é

O servidor oficial do Resident Evil Re:Verse foi desligado, e sem ele o jogo não passa da tela de conexão. O RE:NASCIDO é um servidor que roda no seu próprio PC, com um launcher que cuida de tudo: liga o servidor, abre o jogo apontado para ele e coloca os bots ou os seus amigos na partida.

| O que tem | Como é |
|---|---|
| **Jogar com bots** | De 1 a 5 bots que andam pelo mapa, miram, atiram, recarregam, esquivam e voltam como criatura |
| **Jogar com amigos** | Ligação direta entre os PCs, sem VPN nem IP: por um código curto ou pela lista pública de servidores. Você escolhe como se entra |
| **Tudo em um programa** | Instalar, hospedar, entrar, atualizar e remover ficam no launcher |
| **Launcher nativo** | Janela do Windows no estilo dos menus do Resident Evil Requiem. Sem navegador e sem janela preta |
| **Painel no jogo (F8)** | Aceitar e gerenciar pessoas, conversar e mudar a próxima partida, sem sair do jogo |
| **Controle de PS4 e PS5** | Funciona dentro do jogo sem a Steam, com vibração e os botões de PlayStation na tela. O de Xbox continua igual |
| **Conquistas** | Ganhe jogando, com aviso dentro do jogo, ou libere todas ou só as que quiser |
| **Desbloqueios separados** | Conta no máximo, Passe Premium e pacotes que eram vendidos à parte, cada um com a sua opção |
| **Chat e votação** | Escreva por cima do jogo com Enter e vote com F1 e F2, sem sair da partida |
| **Servidor do seu jeito** | Senha, aprovação, vagas para amigos, ajudante, silenciar, desconectar e banir |
| **Placar da noite** | Soma vitórias e pontos das partidas entre pessoas enquanto o servidor está aberto |
| **O grupo continua** | Se quem hospeda cair, outra pessoa do grupo pode assumir o servidor |
| **Amigos** | A lista dos seus amigos: quem está hospedando, quem entra direto e quem está bloqueado |
| **Bots do seu jeito** | Quatro dificuldades (Fácil a Pesadelo), 11 personagens, personalidades e fúria, nomes e ajustes finos para o bot humano e para a BOW |
| **Três idiomas** | Português, inglês e espanhol, trocados na hora |
| **Steam ou pasta** | Acha o jogo pela Steam ou usa a pasta que você apontar |
| **Diagnóstico** | Um botão testa tudo e diz, em português claro, o que falta |

Resident Evil e Re:Verse são marcas da Capcom. Este é um projeto de fã não oficial, sem ligação com a Capcom nem apoio dela. **O jogo não vem aqui.**

*Resident Evil and Re:Verse are trademarks of Capcom. This is an unofficial fan project, not affiliated with or endorsed by Capcom.*

<div align="center">
<img src="docs/media/match.gif" alt="Trechos de uma partida com 5 bots na Delegacia" width="600">
<br><em>Partida com 5 bots na Delegacia, jogada pelo launcher</em>
</div>

## Como jogar

### Você precisa de

- Windows 10 ou 11, de 64 bits.
- O Resident Evil Re:Verse já no PC, pela Steam ou em uma pasta. A pasta certa é a que tem o arquivo `re_chunk_000.pak`.
- Para jogar com outras pessoas: internet. O [Radmin VPN](https://www.radmin-vpn.com) ou a rede de casa ficam de alternativa, para quando a ligação direta não fecha.

### Baixar

**[RE-NASCIDO.exe](https://github.com/juliocesar-jc/re-nascido/releases/latest/download/RE-NASCIDO.exe)** (versão 1.0.2) · [Notas da versão](https://github.com/juliocesar-jc/re-nascido/releases/latest) · [Changelog](CHANGELOG.md) <!-- x-release-please-version -->

É um arquivo só, para quem hospeda e para quem entra. Abra, e ele se instala na sua conta do Windows, sem pedir administrador, e cria o atalho **RE-NASCIDO**. Depois disso, o arquivo baixado pode ser apagado.

Na primeira vez, o launcher procura o jogo no seu PC e pergunta o seu nome. Clique em **Preparar e continuar** e pronto.

![Preparar o jogo](docs/media/setup.jpg)

### Sozinho, contra bots

1. Clique em **Jogar com bots**, escolha quantos bots, a dificuldade e o mapa, e clique em **Abrir o jogo**.
2. No jogo, vá em **Partida Padrão > Organizar partida**. Os bots entram com você.

### Com amigos

Os PCs se ligam direto pela internet: ninguém precisa de VPN nem paga nada. Todos precisam da **mesma versão** do RE:NASCIDO.

**Quem hospeda**

1. Clique em **Hospedar um servidor**. Em **Quem encontra**, escolha **Só com código**, para jogar entre amigos, ou **Todo mundo**, para aparecer na lista pública.
2. Abra o servidor e mande o **código** para quem você quer que entre. Ele é curto, como `ABCDE-FGHJK`, e fica escondido na tela até você mostrar. No **Só com código**, mande também a senha.
3. Se alguém pedir para entrar, aceite pelo **F8**, dentro do jogo, ou no launcher.
4. No jogo, vá em **Partida Padrão > Organizar partida**.

**Quem entra**

1. Clique em **Servidores** e escreva o código em **Tenho um código**, escolha um servidor da lista ou use **Jogar agora**, que procura um com vaga e entrada livre.
2. Se quem hospeda precisar aceitar, espere. Depois, abra o jogo pelo launcher.
3. No jogo, vá em **Partida Padrão > Organizar partida**.

A partida começa sozinha quando quem hospeda e todos os amigos com o jogo aberto estiverem procurando. Se alguém demorar mais de 1 minuto, ela começa sem essa pessoa.

<details>
<summary><b>Não conectou?</b></summary>

<br>

O launcher liga um PC direto ao outro, de graça, sem um servidor nosso no meio para repassar o jogo. Por isso nem toda dupla conecta: quando as duas internets são do tipo difícil, comum em 4G, 5G e em alguns provedores, a ligação pode não sair. Tente nesta ordem:

1. Outra pessoa do grupo hospeda.
2. **Servidores > Outras formas > Convite copiado à mão**: um convite vai e uma resposta volta. Serve para quando o código não é encontrado; não resolve duas internets difíceis.
3. **Rede de casa ou Radmin VPN**: todos entram na mesma rede, quem hospeda escolhe essa rede em **Hospedar > Avançado > Conexão**, e os outros entram por **Outras formas**.

</details>

<details>
<summary><b>E se quem hospeda cair?</b></summary>

<br>

Depois de uns 25 segundos sem resposta, outra pessoa do grupo assume o servidor, e em cerca de um minuto, em geral, todos estão ligados de novo. Precisa de pelo menos três pessoas no servidor, e quem assume começa com ele trancado e fora da lista pública. A partida em andamento se perde, e o código passa a ser outro. Vale só para quem entrou pela internet, não pela rede de casa nem pelo Radmin, e depende de as internets do grupo conseguirem se ligar entre si.

</details>

<details>
<summary><b>Prefere escolher o mapa ou os times?</b></summary>

<br>

Quem hospeda cria uma sala em **Partida com Senha**. A senha aparece sozinha no launcher e no F8 de todos. Os amigos escolhem **Partida com Senha > Entrar na Sala**, clicam no campo da senha e apertam **Ctrl+V**: o RE:NASCIDO digita a senha.

Na Partida com Senha só jogam pessoas. Bots nunca entram nela, seja qual for a opção escolhida, e é preciso ter pelo menos 2 pessoas para começar.

</details>

| Hospedar | Entrar |
|---|---|
| ![Página de hospedar, com as opções do servidor](docs/media/host.jpg) | ![Lista pública de servidores](docs/media/join.jpg) |

## O launcher

### Menu principal

![Menu principal](docs/media/menu.jpg)

No canto direito ficam o seu nome e um cardiograma, que mostra como está o servidor: parado, abrindo o jogo, tudo ligado ou em partida.

| Item | O que faz |
|---|---|
| **Servidores** | A lista pública, os servidores da sua rede e o campo para o código |
| **Hospedar um servidor** | Abre o seu servidor, público ou só com código, mostra os pedidos e quem está nele |
| **Jogar com bots** | Quantidade, dificuldade, mapa e duração. Liga o servidor só neste PC e abre o jogo |
| **Amigos** | Seus amigos, quem está por aí e quem pode entrar |
| **Seu perfil** | O seu nome e o que os outros veem de você |
| **Opções** | Jogo, bots e sistema |
| **Sair** | Fecha o launcher e desliga o servidor. Se houver gente no servidor ou um jogo aberto com ele, pergunta antes |

**Controles**

| Ação | Teclado e mouse | Controle de Xbox | Controle de PS4 e PS5 |
|---|---|---|---|
| Andar pelo menu | Setas ou mouse | Direcional ou analógico esquerdo | Direcional ou analógico esquerdo |
| Confirmar | Enter ou clique | A | ✕ |
| Voltar | Esc ou botão direito | B | ○ |
| Trocar de aba ou de filtro | Q e E | LB e RB | L1 e R1 |
| Jogar agora, ou a outra ação escrita embaixo | R | X | □ |
| Atualizar a lista de servidores | F5 | Menu (☰) | Options |
| Favoritar um servidor | F | Y | △ |
| Copiar a senha da sala, no menu inicial | C | Y | △ |
| Escrever no chat do servidor | Tab | View | Create ou Share |
| Abrir o painel dentro do jogo | F8 | Segurar L3 + R3 | Segurar L3 + R3 |

Pode trocar entre o controle, o teclado e o mouse a qualquer momento. Os ícones na tela mudam junto.

### Jogar com bots

![Página Jogar com bots](docs/media/play-with-bots.jpg)

| Item | O que muda |
|---|---|
| **Bots** | De 1 a 5 |
| **Dificuldade** | Fácil, Médio, Difícil, **Pesadelo** ou Personalizada. Na Personalizada, os ajustes aparecem logo abaixo, em duas abas: **Humano** e **BOW**; os bots usam habilidades, esquivas, fúria e personalidades que mudam durante a partida. Eles só começam a se mexer quando a contagem termina, como você |
| **Mapa** | Aleatório, Delegacia de Raccoon City, Casa dos Baker, Vilarejo, Tutorial ou Área de treino. Escolher o mapa é experimental. No Tutorial e na Área de treino, só o mapa é usado: as mensagens, as missões e os bonecos ficam de fora da partida. Como o jogo não coloca armas especiais neles, todo mundo começa a partida com uma arma especial e 1 ou 2 cápsulas de vírus e, nas vidas seguintes, também pode nascer com elas, inclusive os bots. Isso só vale em partidas com bots |
| **Duração** | De 1 a 30 minutos; o padrão do jogo é 5. O relógio do jogo conta a partir do tempo escolhido. Vale contra bots e com amigos |
| **Nomes e personagens** | Abre a aba Bots, em Opções |

A quantidade de bots e o mapa valem só para o jogo com bots. A duração vale também para quem hospeda, nas partidas em que você está; na **Partida com Senha**, só se quem criou a sala foi você. Os bots entram na **Partida Padrão**, nunca em **Partida com Senha**.

### Hospedar

| Item | O que faz |
|---|---|
| **Quem encontra** | **Todo mundo**: o servidor aparece na lista pública. **Só com código**: não aparece em lista nenhuma e pede código e senha |
| **Senha** | No servidor público ela é opcional, com 8 caracteres ou mais |
| **Entrada** | **Com aprovação**, os amigos entram direto e os outros esperam você aceitar. **Livre**, qualquer pessoa entra |
| **Vagas para amigos** | Lugares que só quem está nos seus Amigos pode usar |
| **Boas-vindas** | Uma mensagem para quem entra, como as regras do servidor |
| **Região** | Aparece na lista, para cada um achar um servidor perto. Já vem escolhida pelo país configurado no Windows, sem consultar a internet |
| **Avançado > Conexão** | **Internet** vem escolhida. A rede de casa e o Radmin VPN ficam aqui |
| **Duração** | De 1 a 30 minutos; o padrão do jogo é 5. Dá para mudar com o servidor aberto, e vale a partir da próxima partida |
| **Completar a Partida Padrão com bots** | Vale só para a Partida Padrão: os bots ocupam os lugares que sobrarem, junto com você e os seus amigos. Nenhum amigo fica de fora por causa deles. Em Partida com Senha nunca entram bots, só pessoas. Desligado, só pessoas jogam. Vem desligado, e dá para ligar e desligar a qualquer momento, mesmo com o servidor aberto. Uma partida que já começou não muda |
| **Dificuldade** | A mesma de Jogar com bots, com os ajustes logo abaixo na Personalizada |
| **Amigos** | Abre a lista dos seus amigos |

![Pedido para entrar](docs/media/request.jpg)

Com o servidor aberto, dá para **trancar** a entrada, **chamar todos** para a partida e ver quem está **Pronto** e o **placar da noite**. Em cada pessoa, dá para:

- **silenciar** no chat;
- **desconectar**: ela pode voltar depois de 5 minutos;
- **banir** por 1 hora, por 1 dia ou para sempre, com um motivo que ela lê. Dá para desfazer;
- escolher como **ajudante**: aceita pedidos, silencia, desconecta, tranca e chama todos. Não pode banir.

### Servidores

A lista mostra os servidores públicos e os da sua rede, com filtros e busca. Ela não tem dono: fica em uma rede pública, pode demorar e pode não mostrar todos. Quando ela não responde, o código continua sendo um caminho. Com o servidor cheio, dá para esperar na fila.

### Amigos

![Página Amigos](docs/media/friends.jpg)

A lista se preenche sozinha, com quem você já aceitou e com quem já recebeu você. Ela mostra quem está com o servidor aberto agora, quem está no seu e quando cada pessoa apareceu pela última vez. Em cada pessoa dá para:

- dar um **apelido**, que só você vê;
- escolher o que acontece **quando quiser entrar**: entra direto, pergunta antes ou fica bloqueada;
- **entrar no servidor** dela, se estiver aberto;
- **tirar do seu servidor**, se estiver nele;
- **tirar da lista**.

### Seu perfil

O seu nome, a cor dele no chat e o seu personagem favorito. Aqui também se escolhe se você recebe um aviso quando um amigo abre servidor, se os seus amigos são avisados quando você abre um público, e como é o **Chat do jogo**: estilo, posição, tamanho da letra, tempo na tela e tecla, com um exemplo que muda na hora.

### Opções > Jogo

![Aba Jogo](docs/media/options-game.jpg)

- **Seu nome:** o que seus amigos veem na lista de servidores e dentro do jogo.
- **Origem do jogo:** **Steam** acha o jogo sozinha. **Externo** usa a pasta que você escolher, e reconhece o programa do jogo mesmo com outro nome.
- **Visual do RE:NASCIDO:** a logo e o menu dentro do jogo. É só aparência, vem ligado, e dá para tirar e colocar.
- **Pular a abertura do jogo:** passa sozinho pelas logos e pelo aviso da abertura e já entra no menu. Vem desligado.
- **Colocar a conta no máximo:** opcional. Leva o Passe de Batalha ao nível 120 e os pontos a 999.999, libera os itens do save, todas as moedas RE (de sobreviventes e criaturas) no nível máximo e a conquista do nível 10 do Passe. O seu progresso de antes fica guardado, e **Voltar ao meu progresso** traz tudo de volta.
- **Liberar o Passe Premium:** a parte Premium do Passe de Batalha, sem mudar o seu nível. Vem ligado.
- **Liberar todos os pacotes:** os 8 pacotes de visuais que eram vendidos à parte. Vem ligado.
- **Conquistas:** as 12 do jogo, para liberar todas ou só as que você quiser. Na Steam, são as do seu perfil: a Steam precisa estar aberta, e o launcher pergunta antes de mudar. No Externo, as que você ganha jogando aparecem no canto da tela, com um som, e ficam guardadas neste PC; o launcher acompanha o save do jogo e a lista da emulação, então o que o jogo marca como concluído aparece aqui e o que você muda aqui vale no jogo. **Ver um exemplo do aviso** mostra como fica.

O Passe Premium e os pacotes não dependem da conta no máximo, e cada um liga e desliga sozinho. A mudança vale a partir da próxima vez que o jogo abrir pelo launcher, e o que estiver ligado continua liberado até você fechar o jogo, também depois de uma queda de conexão. Eles saíram da loja e não dá mais para comprar.

![Página Conquistas](docs/media/achievements.jpg)

### Opções > Bots

![Aba Bots](docs/media/options-bots.jpg)

A dificuldade, o comportamento, o nome e o personagem de cada bot. Os personagens são Leon, Claire, Hunk, Jill, Ada, Chris, Umber Eyes, Canine, Lobo, Night Howl e Tundra, ou aleatório.

<details>
<summary><b>Todos os ajustes dos bots</b></summary>

<br>

| Comportamento | O que faz |
|---|---|
| Atiram | Desligado, os bots só andam e desviam |
| Atiram andando | Atiram sem parar de andar |
| Munição infinita | Nunca precisam recarregar |
| Viram criatura ao morrer | Voltam como criatura, igual a um jogador |

| Ajuste fino | Faixa |
|---|---|
| Tiros errados | 0 a 100% |
| Imprecisão da mira | 0 a 3 m |
| Tiros por segundo | 1 a 12 |
| Tiros por rajada | até 12 |
| Pausa entre rajadas | a partir de 0,3 s |
| Alcance | 5 a 50 m |
| Tempo de reação | a partir de 0,2 s |
| Velocidade correndo | 1,5 a 5 m/s |
| Velocidade mirando | 0,5 a 4 m/s |
| Distância mínima | 2 a 25 m |
| Distância máxima | 4 a 35 m |
| Chance de esquiva | 0 a 100% |
| Velocidade da mira | 1 a 40 |
| Antecipação do alvo | 0 a 0,5 s |
| Memória do alvo | 0 a 8 s |
| Uso de habilidades | 0 a 100% |
| Intervalo entre esquivas | 0,5 a 10 s |
| Esquiva de criaturas | 0 a 100% |
| Recarregar com | 0 a 40 tiros sobrando |
| Chance de arma especial | 0 a 100% em cada vida |
| Chance de cápsula | 0 a 100% em cada vida |
| Busca por ervas e munição | 0 a 80 m |

E os do bot como **BOW**, a criatura em que ele volta depois de morrer:

<img src="docs/media/options-bots-bow.jpg" alt="A Personalizada na aba BOW" width="720">

| Ajuste | Valores |
|---|---|
| Uso de habilidades | 0 a 100% |
| Espera entre habilidades | 0 a 20 s |
| Golpes seguidos | 1 a 8 |
| Descanso entre sequências | 0 a 4 s |
| Velocidade | 50 a 100% da velocidade da criatura |
| Tempo de reação | 0 a 3 s |
| Memória do alvo | 0 a 15 s |

E os que valem para os dois lados:

| Ajuste | Valores |
|---|---|
| Inteligência | Fácil a Pesadelo: cercar, esperar a hora certa, fugir e emendar habilidades |
| Preferência por jogadores | -20 a 30 m |
| Bots no mesmo alvo | 1 a 5 |
| Rancor | 0 a 100% por morte |

O ajuste fino aparece logo abaixo da dificuldade quando ela está em **Personalizada**. Trocar para outra e voltar mantém os seus ajustes.

</details>

### Opções > Sistema

| Sistema | Testar tudo |
|---|---|
| ![Aba Sistema](docs/media/options-system.jpg) | ![Resultado do Testar tudo](docs/media/test-everything.jpg) |

- **Idioma:** português, inglês ou espanhol. Vale também para o F8.
- **Sons do launcher:** o volume dos sons de navegar, escolher e dos avisos (amigo pedindo para entrar, quem entrou ou saiu), ou desligados. Os dos menus são lidos da sua cópia do jogo, cada um no momento em que o jogo o usa; o programa não traz nenhum deles. Onde o jogo não tem um som, ou se não der para lê-lo, toca um feito pelo próprio programa.
- **Testar tudo:** confere o jogo, o servidor, a rede, o firewall e o painel no jogo. Não muda nada. Se o jogo não abrir, o launcher faz esse teste sozinho e mostra só o que falhou.
- **Painel no jogo:** a tecla, de F5 a F11 ou desligada (o padrão é **F8**), os botões do controle (**L3 + R3** ou desligado), os avisos rápidos por cima do jogo e uma prévia para ver como fica.
- **Procurar atualização:** o launcher também avisa sozinho quando sai uma versão nova, e atualiza com um clique.
- **Avançado:** o que quase ninguém precisa mexer.
- **Relatar um bug:** abre a página de problemas do projeto no GitHub para você contar o que aconteceu.
- **Sobre:** explica o que é o RE:NASCIDO, de onde veio, o que dá para fazer com ele e os créditos.
- **Remover o RE:NASCIDO:** tira o programa, o visual, os atalhos e a permissão do firewall. O progresso do jogo fica. Também dá para remover em **Aplicativos instalados**, no Windows.

<details>
<summary><b>O que tem em Avançado</b></summary>

<br>

![Página Avançado](docs/media/advanced.jpg)

- **Quem hospeda:** **Você**, com bots que jogam por conta própria, ou uma **partida gravada**, com um bot que repete o que foi gravado.
- **Conteúdo do jogo:** define quais personagens aparecem. A 3.5, recomendada, tem todos.
- **Ligar só o servidor:** sem abrir o jogo.
- **Registro técnico:** o que o servidor anotou, para quem for ajudar você.
- **Remover regras:** tira a permissão do firewall. O Windows pergunta de novo quando você hospedar.
- **Atalho:** cria ou remove, na área de trabalho e no menu Iniciar.

</details>

| English | Español |
|---|---|
| ![Menu em inglês](docs/media/menu-en.jpg) | ![Menu em espanhol](docs/media/menu-es.jpg) |

## Dentro do jogo (F8)

<div align="center">
<img src="docs/media/overlay.jpg" alt="O painel do F8, com um amigo pedindo para entrar" width="720">
</div>

O F8 abre o RE:NASCIDO por cima da partida, sem Alt+Tab. Use as setas ou WASD e Enter, ou o mouse. No controle, aperte os dois analógicos (**L3 + R3**) por meio segundo, ande com o direcional, confirme com A (✕) e feche com B (○). O jogo não pausa e continua lendo o controle, então abra o painel em um lugar seguro.

- **Com bots:** troca a dificuldade na hora, até no meio da partida, muda a quantidade, o mapa (os mesmos do launcher) e a duração da próxima partida.
- **Quem hospeda:** aceita ou recusa pedidos, gerencia quem está no servidor, chama todos, faz uma votação, vê quem já está procurando partida, liga ou desliga os bots que completam a Partida Padrão e troca a dificuldade deles.
- **Quem entrou no jogo de alguém:** marca **Pronto**, conversa, vota e vê o que escolher no jogo e, se houver sala, a senha dela.

### Chat e votação

| ![Dentro de um servidor, com o chat ao lado](docs/media/server.jpg) | ![Ajustes do chat por cima do jogo, com o exemplo ao lado](docs/media/chat.jpg) |
|---|---|

- **Enter** abre o chat durante a partida. Nos menus do jogo, onde o Enter confirma, use **F7**. Enter manda e Esc fecha. A tecla se escolhe em **Seu perfil > Chat do jogo**. O que você escreve não chega ao jogo, mas a partida não para: escreva em um lugar seguro.
- **F1 e F2** votam quando alguém faz uma pergunta ao grupo. No controle, vote pelo painel do F8.

As teclas só funcionam com o jogo na frente. Fora dele, elas continuam livres para os outros programas.

### Controle de PS4 e PS5

O Re:Verse de PC só procura controle de Xbox. Com o jogo aberto pelo launcher, o controle de PlayStation também funciona, com vibração e os botões dele na tela. Não precisa da Steam nem instala driver. Conecte o controle e abra o jogo pelo RE:NASCIDO.

O de PS5 por cabo foi testado no jogo. O de PS4 e o Bluetooth ainda não: se algo falhar, [conte para a gente](https://github.com/juliocesar-jc/re-nascido/issues).

## Algo não funciona?

Comece por **Opções > Sistema > Testar tudo**.

<details>
<summary><b>O F8 não aparece</b></summary>

Nas opções de vídeo do jogo, use o modo janela sem bordas. Em tela cheia exclusiva, nenhuma janela aparece por cima. Confira também a tecla em **Opções > Sistema**.
</details>

<details>
<summary><b>O controle de PS4 ou PS5 não funciona no jogo</b></summary>

Abra o jogo pelo launcher: aberto por fora, ele só reconhece controle de Xbox. Se houver um controle de Xbox ligado junto, é ele que vale.
</details>

<details>
<summary><b>"Jogo não encontrado"</b></summary>

Vá em **Opções > Jogo**. Com o jogo fora da Steam, mude para **Externo** e escolha a pasta que tem o `re_chunk_000.pak`. Se você mudou a pasta de lugar, use **Trocar pasta**.
</details>

<details>
<summary><b>O servidor do meu amigo não aparece</b></summary>

A lista pública pode demorar, e um servidor pode não aparecer nela. Peça o código e escreva em **Servidores > Tenho um código**. Servidor **Só com código** nunca aparece na lista. Pelo Radmin ou pela rede de casa, confira se os dois estão na mesma rede.
</details>

<details>
<summary><b>A partida com amigos não começa</b></summary>

Ela espera até 1 minuto por quem está com o jogo aberto e ainda não procura. Veja quem falta em **Hospedar**: a pessoa precisa aparecer como **Procurando partida**. São necessárias pelo menos duas pessoas procurando.
</details>

<details>
<summary><b>O jogo mostra "Falha ao conectar-se com a rede"</b></summary>

O servidor precisa estar ligado antes, e o jogo precisa ser aberto pelo launcher. Aberto direto pelo arquivo, ele não sabe em qual servidor entrar.
</details>

<details>
<summary><b>"O Windows protegeu o computador"</b></summary>

O Windows mostra esse aviso para todo programa novo que não tem uma assinatura digital paga, e o RE:NASCIDO é um deles. Se você baixou o arquivo desta página, clique em **Mais informações** e depois em **Executar assim mesmo**. O aviso só aparece na primeira vez. Se o arquivo veio de outro lugar, apague e baixe daqui.
</details>

<details>
<summary><b>O antivírus acusou</b></summary>

Não libere nem crie exceção. Avise quem te mandou ou abra uma issue.
</details>

## Segurança

- **Fechado por padrão.** Com bots, o servidor só atende o seu próprio PC. Ele só abre para outras pessoas quando você manda, e volta fechado quando o launcher reabre.
- **Você escolhe como se entra.** No **Só com código**, é preciso ter o código e a senha. No público, quem não é seu amigo espera você aceitar, a não ser que você coloque uma senha ou deixe a entrada livre. Cada pessoa tem uma chave própria, criada pelo launcher. Outra pessoa no mesmo endereço ou com o mesmo nome precisa pedir de novo, e a senha da sala só vai para quem está no servidor.
- **Servidor público mostra mais.** A lista exibe o nome do servidor, quem hospeda, a região, quantas pessoas há, se está em partida e como se entra. Quem entende de rede consegue descobrir o endereço de internet do seu PC, mesmo sem entrar: a senha e o Aceitar decidem quem joga, mas não escondem o endereço. No **Só com código** isso é bem mais difícil.
- **Quem joga junto se liga direto.** Por isso os PCs ficam sabendo o endereço de internet uns dos outros. Mande o código só para quem você conhece.
- **Firewall.** Para hospedar na rede de casa ou em uma VPN, o Windows pede permissão uma vez, e a regra vale só para este programa, em quatro portas (TCP 5080 e 5071, UDP 5070 e 5071), e só para redes locais e VPNs. Ela sai quando você remove o RE:NASCIDO.
- **Roteador.** Para a ligação direta, o launcher pede ao seu roteador uma porta (UPnP), que só aceita quem tem a chave certa. Se o roteador não atender, ele tenta sem ela. A porta fecha com a ligação ou, se o programa for interrompido, em até 2 horas.
- **Atualizações conferidas.** O launcher consulta as versões na página do projeto no GitHub, sem mandar nada sobre você, e só abre um arquivo baixado se ele for idêntico ao publicado.
- **Sem segredos nos registros.** Tíquetes da Steam e tokens não são anotados.
- **Os arquivos do jogo ficam intactos.** Nenhum arquivo original muda. Com o jogo aberto, o programa lê a posição dos jogadores, para os bots saberem onde você está, e faz algumas mudanças pequenas na memória do jogo:
  - não deixa ele apagar o Passe Premium e os pacotes quando volta à tela de título;
  - pula as logos de abertura, só se você ligar essa opção;
  - usa a duração de partida que você escolheu;
  - durante as partidas, desliga os roteiros próprios dos mapas Tutorial e Área de treino;
  - mostra as execuções no lugar em que acontecem, e não fora do mapa;
  - corrige a arma de choque, que enchia a memória e fechava o jogo;
  - entrega ao jogo o que lê do controle de PS4 ou PS5, e pede os botões de PlayStation na tela.

  Nada disso fica gravado: fechar o jogo desfaz.

<details>
<summary><b>O que o programa muda no seu PC</b></summary>

<br>

- Fica em `%LOCALAPPDATA%\Programs\RE-Nascido`, com os ajustes ao lado, e cria dois atalhos e a entrada em **Aplicativos instalados**.
- Coloca até três arquivos novos na pasta do jogo, com imagens, textos, os botões de PlayStation e a liberação do Passe Premium e dos pacotes que você deixar ligados. Tudo é montado no seu PC, a partir do seu jogo: o programa só traz a logo, as frases do RE:NASCIDO e os desenhos dos botões de PlayStation, feitos por nós. Nenhum arquivo original muda.
- **Origem Steam:** se uma versão antiga deixou um endereço nas opções de inicialização do jogo, ele sai. A Steam só fecha com a sua permissão, e uma cópia do arquivo dela é guardada ao lado, em `localconfig.vdf.antes-do-RE-NASCIDO`.
- **Só para quem hospeda:** a regra do Firewall do Windows. É o único momento que pede administrador, além de tirar essa regra.
- **Origem Externo, com emulação de terceiros e outros:** coloca a lista de conquistas em `steam_settings`, se não houver uma, e desliga só o aviso de conquista da emulação, para não aparecerem dois. O arquivo de antes fica ao lado, e tudo volta quando você remove o programa.
- **Só se você escolher "Colocar a conta no máximo":** muda os pontos, o nível, os itens e as moedas RE no seu progresso, e guarda o de antes em `conta-guardada`.

Quem já usava "Hospedar" e "Instalar Mod" só precisa abrir o arquivo novo: ele aproveita os ajustes, a lista de amigos e o visual, e troca o atalho.

</details>

## Tecnologias

| Parte | Feita com |
|---|---|
| **Servidor e bots** | [Go](https://go.dev), com HTTP, WebSocket e DTLS 1.2 sobre UDP |
| **Navegação dos bots** | Grades de caminho com busca A*, montadas no PC de cada pessoa a partir das colisões dos mapas do jogo instalado |
| **Launcher** | Go com Win32, Direct2D e DirectWrite, sem navegador nem biblioteca de interface |
| **Controle** | XInput (Xbox) e HID (PS4 e PS5, por cabo ou Bluetooth) |
| **Ligação direta** | UDP com a rede DHT dos programas de torrent, STUN e UPnP, sem servidor nosso |
| **Ícones de teclas e botões** | Lidos do jogo instalado; os de PlayStation são desenhados pelo programa |
| **Sons** | Os dos menus, lidos do `re_chunk_000.pak` do jogo instalado e convertidos com [jfreymuth/vorbis](https://github.com/jfreymuth/vorbis) e a tabela do [ww2ogg](https://github.com/hcs64/ww2ogg); os demais, sintetizados pelo programa. Tocados com a API de áudio do Windows |
| **Painel no jogo** | Janela Win32 comum, por cima do jogo |
| **Fundos do launcher** | Lidos do `re_chunk_000.pak` do jogo instalado, com [klauspost/compress](https://github.com/klauspost/compress) (zstd) |
| **Visual dentro do jogo** | Montado em Go no PC de cada pessoa, a partir do jogo instalado (texturas BC1 e BC7 e textos do jogo) |
| **Montagem e testes** | PowerShell e GitHub Actions |
| **Fontes** | Cutive, Saira, Hind e Special Elite, todas livres |

As imagens de fundo e os mapas dos bots vêm do jogo instalado no seu PC, não do programa. Sem o jogo, o fundo fica liso e os bots não têm por onde andar.

### Como as peças se encaixam

```mermaid
flowchart LR
    subgraph PC["PC de quem hospeda"]
        L["Launcher<br>RE-Nascido.exe"]
        S["Servidor"]
        B["Bots"]
        J["Re:Verse"]
        O["Painel (F8)"]
        L -- liga --> S
        L -- abre --> J
        L -- mostra --> O
        S --- B
        J <-- "TCP 5080 · UDP 5070" --> S
        O -. por cima .- J
    end
    subgraph Amigo["PC de um amigo"]
        L2["Launcher"]
        J2["Re:Verse"]
        L2 -- abre --> J2
    end
    L2 -- "acha pelo código ou pela lista e pede para entrar" --> L
    J2 <-- "ligação direta pela internet<br>(ou rede de casa, Radmin VPN)" --> S
```

O jogo aceita outro servidor por uma opção de inicialização dele mesmo, `/Rebe/HjmUriStr:http://<ip>:5080`. É ela que o launcher usa.

Para ir mais fundo, veja [arquitetura](src/docs/architecture.md), [protocolo](src/docs/protocol.md), [bots](src/docs/bots.md) e [navegação](src/docs/navigation.md), em inglês.

## Privacidade

Não há servidor nosso, conta nem cadastro, e nós não recebemos nada sobre você. O programa consulta a página do projeto no GitHub para saber se há versão nova.

Para um PC achar o outro, ele usa serviços públicos e gratuitos: pergunta o próprio endereço de internet a servidores do Google, da Cloudflare e da Twilio, e deixa e lê recados na rede que os programas de torrent mantêm entre si, sem oferecer nem baixar arquivo nenhum. Como qualquer site, esses computadores veem o endereço de quem fala com eles. O recado de um código vai criptografado; o que um servidor público mostra na lista, qualquer pessoa pode ler.

O que ele muda no PC, e como remover tudo, está em [Segurança](#segurança).

## Montar

1. Windows 10 ou 11 de 64 bits.
2. [Go 1.27.5](https://go.dev/dl/), instalado ou extraído em `tools\go-1.27.5`.
3. No PowerShell, nesta pasta:

```powershell
powershell -ExecutionPolicy Bypass -File .\build.ps1
```

Ele testa, compila e deixa o `RE-NASCIDO.exe` em `dist`. Não baixa nada e não mexe na Steam nem no jogo. O GitHub roda o mesmo script a cada envio.

Para montar uma versão com número, acrescente `-Tag v1.0.1`: o número também é gravado nas informações do arquivo, e para isso é preciso ter o Node instalado.

Para mandar uma versão aos jogadores, siga [como publicar uma versão](docs/releasing.md).

Para refazer as peças da logo que vão dentro do programa (`src/internal/setup/brand.bin.gz`) também são necessários Node e ffmpeg. O jogo não é preciso para isso.

### O que tem aqui

| Pasta | O que é |
|---|---|
| `src` | O servidor, os bots e o launcher (Go) |
| `visual-mod` | O que gera as peças da logo usadas no visual dentro do jogo (Node) |
| `docs/media` | As imagens e animações desta página |
| `logo`, `banner` | A marca do projeto |
| `tools` | Scripts do ícone, da marca e do compilador |
| `build.ps1` | Testa e monta o programa |
| `CHANGELOG.md` | O que mudou em cada versão |
| `CONTEXT.md`, `NOTES.md` | Contexto para continuar o projeto e o histórico, em inglês |

### Cuidados

- Não coloque aqui arquivos do jogo, saves, IPs, listas de jogadores nem registros. O `.gitignore` já cobre os que o programa cria.

## Créditos

- O código do RE:NASCIDO é aberto, com licença MIT: veja o arquivo [`LICENSE`](LICENSE).
- As fontes Cutive, Saira, Hind e Special Elite, com as licenças em [`fonts`](src/internal/canvas/fonts).
- Resident Evil e Re:Verse são marcas da Capcom. Este é um projeto de fã não oficial, sem ligação com a Capcom nem apoio dela.
