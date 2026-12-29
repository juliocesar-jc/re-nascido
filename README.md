<div align="center">

<img src="docs/midia/banner.jpg" alt="RE:NASCIDO" width="100%">

# RE:NASCIDO

**O multiplayer do Resident Evil Re:Verse, de volta.**
Com amigos pelo Radmin VPN ou sozinho contra bots.

![Windows](https://img.shields.io/badge/Windows-10%20%7C%2011-1a1a1a?style=for-the-badge&logo=windows&logoColor=white)
![Go](https://img.shields.io/badge/Go-1.27.5-1a1a1a?style=for-the-badge&logo=go&logoColor=white)
![Idiomas](https://img.shields.io/badge/idiomas-PT%20%7C%20EN%20%7C%20ES-c8102e?style=for-the-badge)

[Trailer](#trailer) · [O que é](#o-que-é) · [Como jogar](#como-jogar) · [O launcher](#o-launcher) · [Dentro do jogo](#dentro-do-jogo-f8) · [Problemas](#algo-não-funciona) · [Segurança](#segurança) · [Tecnologias](#tecnologias) · [Montar](#montar)

</div>

<div align="center">
<img src="docs/midia/launcher.gif" alt="O launcher em uso: menu, hospedar, aceitar um amigo e entrar no jogo de alguém" width="800">
</div>

## Trailer

<div align="center">

| Trailer | Versão com outra música |
|:---:|:---:|
| [![Assistir ao trailer no YouTube](docs/midia/trailer.jpg)](https://youtu.be/77dyty4q0oo) | [![Assistir à versão com outra música no YouTube](docs/midia/trailer-2.jpg)](https://youtu.be/BIhXDr3Pnh0) |

<em>Clique para assistir no YouTube</em>
</div>

## O que é

O servidor oficial do Resident Evil Re:Verse foi desligado, e sem ele o jogo não passa da tela de conexão. O RE:NASCIDO é um servidor que roda no seu próprio PC, com um launcher que cuida de tudo: liga o servidor, abre o jogo apontado para ele e coloca os bots ou os seus amigos na partida.

| | |
|---|---|
| **Jogar com bots** | De 1 a 5 bots que andam pelo mapa, miram, atiram, recarregam, esquivam e voltam como criatura |
| **Jogar com amigos** | O launcher acha seus amigos na mesma rede. Ninguém digita IP nem senha, e só entra quem você aceitar |
| **Tudo em um programa** | Instalar, hospedar, entrar, atualizar e remover ficam no launcher |
| **Launcher nativo** | Janela do Windows no estilo dos menus do Resident Evil Requiem. Sem navegador e sem janela preta |
| **Painel no jogo (F8)** | Aceitar amigos, ver quem entrou e mudar a próxima partida, sem sair do jogo |
| **Conquistas** | Ganhe jogando, com aviso dentro do jogo, ou libere todas ou só as que quiser |
| **Desbloqueios separados** | Conta no máximo, Passe Premium e pacotes que eram vendidos à parte, cada um com a sua opção |
| **Amigos** | Uma lista de quem você conhece: quem está hospedando, quem entra direto e quem está bloqueado |
| **Bots do seu jeito** | Quatro dificuldades (Fácil a Pesadelo), 11 personagens, personalidades e fúria, nomes e 16 ajustes finos |
| **Três idiomas** | Português, inglês e espanhol, trocados na hora |
| **Steam ou pasta** | Acha o jogo pela Steam ou usa a pasta que você apontar |
| **Diagnóstico** | Um botão testa tudo e diz, em português claro, o que falta |

Resident Evil e Re:Verse são marcas da Capcom. Este é um projeto de fã não oficial, sem ligação com a Capcom nem apoio dela. **O jogo não vem aqui.**

*Resident Evil and Re:Verse are trademarks of Capcom. This is an unofficial fan project, not affiliated with or endorsed by Capcom.*

<div align="center">
<img src="docs/midia/partida.gif" alt="Trechos de uma partida com 5 bots na Delegacia" width="600">
<br><em>Partida com 5 bots na Delegacia, jogada pelo launcher</em>
</div>

## Como jogar

### Você precisa de

- Windows 10 ou 11, de 64 bits.
- O Resident Evil Re:Verse já no PC, pela Steam ou em uma pasta. A pasta certa é a que tem o arquivo `re_chunk_000.pak`.
- Só para jogar com amigos: o [Radmin VPN](https://www.radmin-vpn.com), com todo mundo na mesma rede.

### Baixar

**[RE-NASCIDO.exe](https://github.com/juliocesar-jc/re-nascido/releases/download/v1.0.0/RE-NASCIDO.exe)** (versão 1.0.0) · [Notas da versão](https://github.com/juliocesar-jc/re-nascido/releases/tag/v1.0.0) · [Changelog](CHANGELOG.md)

É um arquivo só, para quem hospeda e para quem entra. Abra, e ele se instala na sua conta do Windows, sem pedir administrador, e cria o atalho **RE-NASCIDO**. Depois disso, o arquivo baixado pode ser apagado.

Na primeira vez, o launcher procura o jogo no seu PC e pergunta o seu nome. Clique em **Preparar e continuar** e pronto.

![Preparar o jogo](docs/midia/preparar.jpg)

### Sozinho, contra bots

1. Clique em **Jogar com bots**, escolha quantos bots, a dificuldade e o mapa, e clique em **Abrir o jogo**.
2. No jogo, vá em **Partida Padrão > Organizar partida**. Os bots entram com você.

### Com amigos

Todo mundo precisa estar na mesma rede do Radmin VPN: uma pessoa cria a rede e as outras entram nela. Outra VPN ou a rede de casa também servem.

**Quem hospeda**

1. Clique em **Hospedar para amigos** e em **Abrir servidor e jogar**. Só na primeira vez, o Windows pede permissão para abrir o firewall.
2. Quando alguém pedir para entrar, aceite pelo **F8**, dentro do jogo, ou no launcher. Cada pessoa só precisa ser aceita uma vez.
3. No jogo, vá em **Partida Padrão > Organizar partida**.

**Quem entra**

1. Clique em **Entrar no jogo de um amigo** e escolha o servidor na lista.
2. Espere a pessoa aceitar. O jogo abre sozinho.
3. No jogo, vá em **Partida Padrão > Organizar partida**.

A partida começa sozinha quando quem hospeda e todos os amigos com o jogo aberto estiverem procurando. Ninguém digita senha. Se alguém demorar mais de 1 minuto, ela começa sem essa pessoa.

<details>
<summary><b>Prefere escolher o mapa ou os times?</b></summary>

<br>

Quem hospeda cria uma sala em **Partida com Senha**. A senha aparece sozinha no launcher e no F8 de todos. Os amigos escolhem **Partida com Senha > Entrar na Sala**, clicam no campo da senha e apertam **Ctrl+V**: o RE:NASCIDO digita a senha.

Na Partida com Senha só jogam pessoas. Bots nunca entram nela, seja qual for a opção escolhida, e é preciso ter pelo menos 2 pessoas para começar.

</details>

| Hospedar | Entrar |
|---|---|
| ![Página de hospedar, com os amigos procurando partida](docs/midia/hospedar.jpg) | ![Lista de servidores na rede](docs/midia/entrar.jpg) |

## O launcher

### Menu principal

![Menu principal](docs/midia/menu.jpg)

No canto direito ficam o seu nome e um cardiograma, que mostra como está o servidor: parado, abrindo o jogo, tudo ligado ou em partida.

| Item | O que faz |
|---|---|
| **Jogar com bots** | Quantidade, dificuldade, mapa e duração. Liga o servidor só neste PC e abre o jogo |
| **Hospedar para amigos** | Abre o servidor para a sua rede, mostra os pedidos e quem está aqui |
| **Entrar no jogo de um amigo** | Procura os servidores da rede e pede para entrar |
| **Amigos** | Quem você conhece, quem está por aí e quem pode entrar |
| **Opções** | Jogo, bots e sistema |
| **Sair** | Fecha o launcher e desliga o servidor. Se houver amigos no servidor ou um jogo aberto com ele, pergunta antes |

**Controles**

| Ação | Teclado e mouse | Controle de Xbox |
|---|---|---|
| Andar pelo menu | Setas ou mouse | Direcional ou analógico esquerdo |
| Confirmar | Enter ou clique | A |
| Voltar | Esc ou botão direito | B |
| Trocar de aba | Q e E | LB e RB |
| Abrir o painel dentro do jogo | F8 | Segurar View + Menu |

Pode trocar entre o controle, o teclado e o mouse a qualquer momento.

### Jogar com bots

![Página Jogar com bots](docs/midia/jogar-com-bots.jpg)

| Item | O que muda |
|---|---|
| **Bots** | De 1 a 5 |
| **Dificuldade** | Fácil, Médio, Difícil, **Pesadelo** ou Personalizada. Na Personalizada, dezesseis ajustes de mira, tiro, movimento e habilidades aparecem logo abaixo; os bots usam habilidades, esquivas, fúria e personalidades que mudam durante a partida |
| **Mapa** | Aleatório, Delegacia de Raccoon City, Casa dos Baker, Vilarejo, Tutorial ou Área de treino. Escolher o mapa é experimental |
| **Duração** | De 1 a 30 minutos; o padrão do jogo é 5. O relógio do jogo conta a partir do tempo escolhido. Vale contra bots e com amigos |
| **Nomes e personagens** | Abre a aba Bots, em Opções |

A quantidade de bots e o mapa valem só para o jogo com bots. A duração vale também para quem hospeda, nas partidas em que você está; na **Partida com Senha**, só se quem criou a sala foi você. Os bots entram na **Partida Padrão**, nunca em **Partida com Senha**.

### Hospedar para amigos

| Item | O que faz |
|---|---|
| **Rede** | Em qual rede o servidor abre. A VPN ligada vem escolhida; a rede de casa só é usada se você escolher |
| **Duração** | De 1 a 30 minutos; o padrão do jogo é 5. Dá para mudar com o servidor aberto, e vale a partir da próxima partida |
| **Completar a Partida Padrão com bots** | Vale só para a Partida Padrão: os bots ocupam os lugares que sobrarem, junto com você e os seus amigos. Nenhum amigo fica de fora por causa deles. Em Partida com Senha nunca entram bots, só pessoas. Desligado, só pessoas jogam. Vem desligado, e dá para ligar e desligar a qualquer momento, mesmo com o servidor aberto. Uma partida que já começou não muda |
| **Dificuldade** | A mesma de Jogar com bots, com os ajustes logo abaixo na Personalizada |
| **Amigos** | Abre a lista de quem você conhece |

![Pedido para entrar](docs/midia/pedido.jpg)

### Entrar no jogo de um amigo

Os servidores da sua rede aparecem pelo nome, sem IP. Se nenhum aparecer em alguns segundos, a página mostra um campo para digitar o endereço, para redes que não deixam os PCs se acharem.

### Amigos

![Página Amigos](docs/midia/amigos.jpg)

A lista se preenche sozinha, com quem você já aceitou e com quem já recebeu você. Ela mostra quem está com o servidor aberto agora, quem está no seu e quando cada pessoa apareceu pela última vez. Em cada pessoa dá para:

- dar um **apelido**, que só você vê;
- escolher o que acontece **quando quiser entrar**: entra direto, pergunta antes ou fica bloqueada;
- **entrar no servidor** dela, se estiver aberto;
- **tirar do seu servidor**, se estiver nele;
- **tirar da lista**.

### Opções > Jogo

![Aba Jogo](docs/midia/opcoes-jogo.jpg)

- **Seu nome:** o que seus amigos veem na lista de servidores e dentro do jogo.
- **Origem do jogo:** **Steam** acha o jogo sozinha. **Externo** usa a pasta que você escolher, e reconhece o programa do jogo mesmo com outro nome.
- **Visual do RE:NASCIDO:** a logo e o menu dentro do jogo. É só aparência, vem ligado, e dá para tirar e colocar.
- **Pular a abertura do jogo:** passa sozinho pelas logos e pelo aviso da abertura e já entra no menu. Vem desligado.
- **Colocar a conta no máximo:** opcional. Leva o Passe de Batalha ao nível 120 e os pontos a 999.999, libera os itens do save, todas as moedas RE (de sobreviventes e criaturas) no nível máximo e a conquista do nível 10 do Passe. O seu progresso de antes fica guardado, e **Voltar ao meu progresso** traz tudo de volta.
- **Liberar o Passe Premium:** a parte Premium do Passe de Batalha, sem mudar o seu nível. Vem ligado.
- **Liberar todos os pacotes:** os 8 pacotes de visuais que eram vendidos à parte. Vem ligado.
- **Conquistas:** as 12 do jogo, para liberar todas ou só as que você quiser. Na Steam, são as do seu perfil: a Steam precisa estar aberta, e o launcher pergunta antes de mudar. No Externo, as que você ganha jogando aparecem no canto da tela, com um som, e ficam guardadas neste PC; o launcher acompanha o save do jogo e a lista da emulação, então o que o jogo marca como concluído aparece aqui e o que você muda aqui vale no jogo. **Ver um exemplo do aviso** mostra como fica.

O Passe Premium e os pacotes não dependem da conta no máximo, e cada um liga e desliga sozinho. A mudança vale a partir da próxima vez que o jogo abrir pelo launcher, e o que estiver ligado continua liberado até você fechar o jogo, também depois de uma queda de conexão. Eles saíram da loja e não dá mais para comprar.

![Página Conquistas](docs/midia/conquistas.jpg)

### Opções > Bots

![Aba Bots](docs/midia/opcoes-bots.jpg)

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

O ajuste fino aparece logo abaixo da dificuldade quando ela está em **Personalizada**. Trocar para outra e voltar mantém os seus ajustes.

</details>

### Opções > Sistema

| Sistema | Testar tudo |
|---|---|
| ![Aba Sistema](docs/midia/opcoes-sistema.jpg) | ![Resultado do Testar tudo](docs/midia/testar-tudo.jpg) |

- **Idioma:** português, inglês ou espanhol. Vale também para o F8.
- **Testar tudo:** confere o jogo, o servidor, a rede, o firewall e o painel no jogo. Não muda nada. Se o jogo não abrir, o launcher faz esse teste sozinho e mostra só o que falhou.
- **Painel no jogo:** a tecla, de F5 a F11 ou desligada (o padrão é **F8**), os botões do controle (**View + Menu**, **L3 + R3** ou desligado), os avisos rápidos por cima do jogo e uma prévia para ver como fica.
- **Procurar atualização:** o launcher também avisa sozinho quando sai uma versão nova, e atualiza com um clique.
- **Avançado:** o que quase ninguém precisa mexer.
- **Relatar um bug:** abre a página de problemas do projeto no GitHub para você contar o que aconteceu.
- **Sobre:** explica o que é o RE:NASCIDO, de onde veio, o que dá para fazer com ele e os créditos.
- **Remover o RE:NASCIDO:** tira o programa, o visual, os atalhos e a permissão do firewall. O progresso do jogo fica. Também dá para remover em **Aplicativos instalados**, no Windows.

<details>
<summary><b>O que tem em Avançado</b></summary>

<br>

![Página Avançado](docs/midia/avancado.jpg)

- **Quem hospeda:** **Você**, com bots que jogam por conta própria, ou uma **partida gravada**, com um bot que repete o que foi gravado.
- **Conteúdo do jogo:** define quais personagens aparecem. A 3.5, recomendada, tem todos.
- **Ligar só o servidor:** sem abrir o jogo.
- **Registro técnico:** o que o servidor anotou, para quem for ajudar você.
- **Remover regras:** tira a permissão do firewall. O Windows pergunta de novo quando você hospedar.
- **Atalho:** cria ou remove, na área de trabalho e no menu Iniciar.

</details>

| English | Español |
|---|---|
| ![Menu em inglês](docs/midia/menu-en.jpg) | ![Menu em espanhol](docs/midia/menu-es.jpg) |

## Dentro do jogo (F8)

<div align="center">
<img src="docs/midia/painel.jpg" alt="O painel do F8, com um amigo pedindo para entrar" width="720">
</div>

O F8 abre o RE:NASCIDO por cima da partida, sem Alt+Tab. Use as setas e Enter, ou o mouse. No controle, segure **View + Menu** por meio segundo, ande com o direcional, confirme com A e feche com B. O jogo não pausa e continua lendo o controle, então abra o painel em um lugar seguro.

- **Com bots:** muda a quantidade, o mapa e a duração da próxima partida, e desliga o servidor.
- **Quem hospeda:** aceita ou recusa pedidos, vê quem já está procurando partida, liga ou desliga os bots que completam a Partida Padrão e fecha o servidor.
- **Quem entrou no jogo de alguém:** vê o que escolher no jogo e, se houver sala, a senha dela.

A tecla só funciona com o jogo na frente. Fora dele, ela continua livre para os outros programas.

## Algo não funciona?

Comece por **Opções > Sistema > Testar tudo**.

<details>
<summary><b>O F8 não aparece</b></summary>

Nas opções de vídeo do jogo, use o modo janela sem bordas. Em tela cheia exclusiva, nenhuma janela aparece por cima. Confira também a tecla em **Opções > Sistema**.
</details>

<details>
<summary><b>"Jogo não encontrado"</b></summary>

Vá em **Opções > Jogo**. Com o jogo fora da Steam, mude para **Externo** e escolha a pasta que tem o `re_chunk_000.pak`. Se você mudou a pasta de lugar, use **Trocar pasta**.
</details>

<details>
<summary><b>O servidor do meu amigo não aparece</b></summary>

Confira se os dois estão na mesma rede do Radmin e se quem hospeda já abriu o servidor. Se ainda não aparecer, digite o endereço no campo que surge na página.
</details>

<details>
<summary><b>A partida com amigos não começa</b></summary>

Ela espera até 1 minuto por quem está com o jogo aberto e ainda não procura. Veja quem falta em **Hospedar para amigos**: a pessoa precisa aparecer como **Procurando partida**. São necessárias pelo menos duas pessoas procurando.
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

- **Fechado por padrão.** Com bots, o servidor só atende o seu próprio PC. Ele só abre para os amigos quando você manda, e volta fechado quando o launcher reabre.
- **Só entra quem você aceitou.** Cada pessoa tem uma chave própria, criada pelo launcher. Outra pessoa no mesmo endereço ou com o mesmo nome precisa pedir de novo, e a senha da sala só vai para quem foi aceito.
- **Firewall.** O Windows pede permissão uma vez, e a regra vale só para este programa, em quatro portas (TCP 5080 e 5071, UDP 5070 e 5071), e só para redes locais e VPNs. Ela sai quando você remove o RE:NASCIDO.
- **Atualizações conferidas.** O launcher consulta as versões na página do projeto no GitHub, sem mandar nada sobre você, e só abre um arquivo baixado se ele for idêntico ao publicado.
- **Sem segredos nos registros.** Tíquetes da Steam e tokens não são anotados.
- **Os arquivos do jogo ficam intactos.** Nenhum arquivo original muda. Com o jogo aberto, o programa lê a posição dos jogadores, para os bots saberem onde você está, e troca duas instruções na memória do jogo, para ele não apagar o Passe Premium e os pacotes quando volta à tela de título. Isso não fica gravado em lugar nenhum: fechar o jogo desfaz.

<details>
<summary><b>O que o programa muda no seu PC</b></summary>

<br>

- Fica em `%LOCALAPPDATA%\Programs\RE-Nascido`, com os ajustes ao lado, e cria dois atalhos e a entrada em **Aplicativos instalados**.
- Coloca dois arquivos novos na pasta do jogo, com imagens, textos e a liberação do Passe Premium e dos pacotes que você deixar ligados. Tudo é montado no seu PC, a partir do seu jogo: o programa só traz a logo e as frases do RE:NASCIDO. Nenhum arquivo original muda.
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
| **Controle** | XInput |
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
    L2 -- "acha e pede para entrar · 5071" --> L
    J2 <-- "Radmin VPN" --> S
```

O jogo aceita outro servidor por uma opção de inicialização dele mesmo, `/Rebe/HjmUriStr:http://<ip>:5080`. É ela que o launcher usa.

Para ir mais fundo, veja [arquitetura](codigo/docs/architecture.md), [protocolo](codigo/docs/protocol.md), [bots](codigo/docs/bots.md) e [navegação](codigo/docs/navigation.md), em inglês.

## Política de assinatura de código (Code signing policy)

O pedido de assinatura digital gratuita para projetos de código aberto está em andamento. **Enquanto ele não for aprovado, o `RE-NASCIDO.exe` não é assinado**, e o Windows mostra o aviso descrito em [Algo não funciona?](#algo-não-funciona). Depois de aprovado, vale o que está abaixo.

Free code signing provided by [SignPath.io](https://about.signpath.io), certificate by [SignPath Foundation](https://signpath.org).

- **De onde vem o arquivo assinado:** só do código deste repositório, montado pelo GitHub com [`assinar.yml`](.github/workflows/assinar.yml), que roda o mesmo `montar-tudo.ps1` descrito em [Montar](#montar). Nenhum arquivo montado em outro lugar é assinado.
- **Aprovação:** cada versão é aprovada à mão antes de ser assinada.
- **Quem faz o quê (team roles):**
  - Autores e revisores (committers and reviewers): [juliocesar-jc](https://github.com/juliocesar-jc), dono do repositório. Toda mudança de outra pessoa entra por pull request e é revisada por ele.
  - Aprovadores (approvers): [juliocesar-jc](https://github.com/juliocesar-jc).
- **Privacidade (privacy policy):** este programa não envia nenhuma informação a outros sistemas em rede, a não ser quando pedido por quem o instala ou usa (*this program will not transfer any information to other networked systems unless specifically requested by the user or the person installing or operating it*). Em detalhe: ele consulta a página do projeto no GitHub para saber se há versão nova, sem mandar nada sobre você, e conversa com os PCs dos amigos que você mesmo aceitou, na sua rede ou VPN, para a partida acontecer. Não há coleta de dados nem telemetria.
- **O que ele muda no PC e como remover:** está em [Segurança](#segurança). O launcher remove tudo em Opções > Sistema.

## Montar

1. Windows 10 ou 11 de 64 bits.
2. [Go 1.27.5](https://go.dev/dl/), instalado ou extraído em `ferramentas\go-1.27.5`.
3. No PowerShell, nesta pasta:

```powershell
powershell -ExecutionPolicy Bypass -File .\montar-tudo.ps1
```

Ele testa, compila e deixa o `RE-NASCIDO.exe` em `prontos`. Não baixa nada e não mexe na Steam nem no jogo. O GitHub roda o mesmo script a cada envio.

Para montar uma versão com número, acrescente `-Tag v1.0.1`: o número também é gravado nas informações do arquivo, e para isso é preciso ter o Node instalado.

Para mandar uma versão aos jogadores, siga [como publicar uma versão](docs/publicar-uma-versao.md).

Para refazer as peças da logo que vão dentro do programa (`codigo/internal/setup/marca.bin.gz`) também são necessários Node e ffmpeg. O jogo não é preciso para isso.

### O que tem aqui

| Pasta | O que é |
|---|---|
| `codigo` | O servidor, os bots e o launcher (Go) |
| `mod-visual/fonte` | O que gera as peças da logo usadas no visual dentro do jogo (Node) |
| `docs/midia` | As imagens e animações desta página |
| `logo`, `banner` | A marca do projeto |
| `ferramentas` | Script do ícone e do compilador |
| `CHANGELOG.md` | O que mudou em cada versão |
| `CONTEXTO.md`, `ANOTACOES.md` | Contexto para continuar o projeto e o histórico |

### Cuidados

- Não coloque aqui arquivos do jogo, saves, IPs, listas de jogadores nem registros. O `.gitignore` já cobre os que o programa cria.

## Créditos

- O código do RE:NASCIDO é aberto, com licença MIT: veja o arquivo [`LICENSE`](LICENSE).
- As fontes Cutive, Saira, Hind e Special Elite, com as licenças em [`fonts`](codigo/internal/launcher/fonts).
- Resident Evil e Re:Verse são marcas da Capcom. Este é um projeto de fã não oficial, sem ligação com a Capcom nem apoio dela.
