<div align="center">

<img src="docs/midia/banner.jpg" alt="RE:NASCIDO" width="100%">

# RE:NASCIDO

**O multiplayer do Resident Evil Re:Verse, de volta.**
Com amigos pelo Radmin VPN ou sozinho contra bots.

![Windows](https://img.shields.io/badge/Windows-10%20%7C%2011-1a1a1a?style=for-the-badge&logo=windows&logoColor=white)
![Go](https://img.shields.io/badge/Go-1.27.5-1a1a1a?style=for-the-badge&logo=go&logoColor=white)
![C#](https://img.shields.io/badge/C%23-instaladores-1a1a1a?style=for-the-badge)
![Idiomas](https://img.shields.io/badge/idiomas-PT%20%7C%20EN%20%7C%20ES-c8102e?style=for-the-badge)

[Trailer](#trailer) · [O que é](#o-que-é) · [Como jogar](#como-jogar) · [O launcher](#o-launcher) · [Dentro do jogo](#dentro-do-jogo-f8) · [Problemas](#algo-não-funciona) · [Segurança](#segurança) · [Tecnologias](#tecnologias) · [Montar](#montar)

</div>

> **Este projeto existe por causa do [reverse-offline](https://github.com/Ryan6795/reverse-offline), de [Ryan6795](https://github.com/Ryan6795).** O servidor, os bots e o estudo de como o jogo conversa com a rede são a base que ele fez e liberou com licença MIT. O RE:NASCIDO coloca por cima o launcher, os instaladores, o modo amigos com firewall, o overlay e o visual. Obrigado, Ryan!
>
> *This project is built on [reverse-offline](https://github.com/Ryan6795/reverse-offline) by [Ryan6795](https://github.com/Ryan6795) (MIT). The server, the bots and the protocol research are his work.*

<div align="center">
<img src="docs/midia/launcher.gif" alt="O launcher em uso: menu principal, menu Jogar e a tela de bots" width="800">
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
| **Jogar com amigos** | Sala privada pelo Radmin VPN, aberta só para quem está na sua lista |
| **Launcher nativo** | Janela do Windows no estilo dos menus do Resident Evil Requiem. Sem navegador e sem janela preta |
| **Overlay no jogo** | Código da sala, quem entrou e a próxima partida, sem sair do jogo |
| **Bots do seu jeito** | Três dificuldades prontas, 11 personagens, nomes e 12 ajustes finos |
| **Três idiomas** | Português, inglês e espanhol, trocados na hora |
| **Steam ou pasta** | Acha o jogo pela Steam ou usa a pasta que você apontar |
| **Diagnóstico** | Um botão testa tudo e diz, em português claro, o que falta |

Projeto de fã, sem ligação com a Capcom. **O jogo não vem aqui.**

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

**[Instalar-RE-NASCIDO.zip](https://github.com/juliocesar-jc/re-nascido/releases/download/v1.0.0-rc/Instalar-RE-NASCIDO.zip)** (versão 1.0.0 RC) · [Notas da versão](https://github.com/juliocesar-jc/re-nascido/releases/tag/v1.0.0-rc) · [Changelog](CHANGELOG.md)

Extraia o zip. Dentro há dois programas:

| Programa | Para quem |
|---|---|
| `Hospedar RE-NASCIDO.exe` | Quem vai jogar com bots ou abrir a partida para os amigos |
| `Instalar Mod RE-NASCIDO.exe` | Quem só vai entrar na partida de alguém |

### Sozinho, contra bots

1. Abra `Hospedar RE-NASCIDO`, clique em **Instalar servidor** e depois em **Abrir o RE:Nascido**.
2. Se o seu jogo não é o da Steam, vá em **Opções > Jogo**, mude a **Origem do jogo** para **Externo** e escolha a pasta.
3. Vá em **Jogar > Jogar com bots**. O servidor liga e o jogo abre sozinho.
4. No jogo, escolha **Partida Padrão**. Os bots entram com você.

### Com amigos: quem hospeda

1. Ligue o Radmin VPN.
2. Em **Jogadores**, coloque o IP do Radmin de cada pessoa. Pode colar a mensagem inteira, o launcher acha o IP nela.
3. Ainda em **Jogadores**, use **Copiar convite** e mande para elas. O seu IP já vai preenchido.
4. Vá em **Jogar > Jogar com amigos** e aceite o pedido do Windows. Ele aparece quando você abre a partida para os amigos e serve para liberar só os IPs da sua lista.
5. No jogo, crie uma partida com senha. O código aparece no overlay e no programa de quem foi convidado.

### Com amigos: quem entra

Escolha um dos dois jeitos:

- **Pelo instalador:** abra `Instalar Mod RE-NASCIDO`, cole o IP do host, clique em **Instalar mod** e depois em **Jogar**. Ele avisa quando o servidor abrir e mostra o código da sala.
- **Pelo launcher:** vá em **Jogar > Entrar no jogo de um amigo**, cole o IP do host e escolha **Conectar**. Se o host não estiver aberto ou não tiver colocado você na lista, o launcher avisa antes de abrir o jogo.

| Instalar o mod | Esperar a sala | Hospedar |
|---|---|---|
| ![Instalador do mod](instalador-amigos/imagens/1-instalar-mod.jpg) | ![Código da sala e botão Jogar](instalador-amigos/imagens/2-jogar.jpg) | ![Instalador do servidor](instalador-amigos/imagens/3-hospedar.jpg) |

## O launcher

### Menu principal

![Menu principal](instalador-amigos/imagens/7-menu.jpg)

No canto direito ficam o seu nome e um cardiograma, que mostra como está o servidor: parado, abrindo o jogo, tudo ligado ou em partida.

| Item | O que faz |
|---|---|
| **Jogar** | Bots, amigos, entrar no jogo de alguém ou só ligar o servidor |
| **Jogadores** | O seu IP, o convite e quem pode entrar |
| **Bots** | Dificuldade, nomes, personagens e comportamento |
| **Opções** | Partida, jogo, overlay, idioma e diagnóstico |
| **Sair** | Fecha o launcher e desliga o servidor. Se houver servidor ligado, ele pergunta antes |

**Controles**

| Ação | Teclado e mouse | Controle de Xbox |
|---|---|---|
| Andar pelo menu | Setas ou mouse | Direcional ou analógico esquerdo |
| Confirmar | Enter ou clique | A |
| Voltar | Esc ou botão direito | B |
| Trocar de aba | Q e E | LB e RB |
| Trocar de parte, em Bots | 1 e 3 | LT e RT |

### Jogar

![Menu Jogar](instalador-amigos/imagens/4-painel-jogar.jpg)

| Item | O que faz |
|---|---|
| **Jogar com bots** | Liga o servidor só neste PC e abre o jogo |
| **Jogar com amigos** | Abre o servidor só para a sua lista e abre o jogo |
| **Entrar no jogo de um amigo** | Conecta no servidor de quem convidou você. Não precisa ligar um servidor |
| **Ligar só o servidor** | Liga sem abrir o jogo. Com ele ligado, vira **Desligar servidor** |

![Entrar no jogo de um amigo](docs/midia/entrar-no-jogo.jpg)

### Opções > Partida

![Aba Partida](docs/midia/opcoes-partida.jpg)

| Opção | O que muda |
|---|---|
| **Seu nome** | O nome que os outros veem |
| **Bots** | De 1 a 5 |
| **Mapa** | Aleatório, Delegacia de Raccoon City, Casa dos Baker, Vilarejo, Tutorial ou Área de treino. Escolher o mapa é experimental |
| **Duração** | De 1 a 30 minutos. O padrão do jogo é 5, e mudar é experimental |
| **Bots com amigos** | Completa a sala privada com bots, guardando o lugar de cada convidado |
| **Quem hospeda** | **Você**, com bots que jogam por conta própria, ou uma **partida gravada**, com um bot que repete o que foi gravado |
| **Conteúdo do jogo** | Define quais personagens aparecem. A 3.5, recomendada, tem todos |

O mapa e a duração valem para o jogo com bots. Com amigos, vale o que for escolhido no jogo.

### Opções > Bots

![Aba Bots](instalador-amigos/imagens/9-painel-bots.jpg)

**Quem joga:** a dificuldade (Fácil, Médio ou Difícil), o nome e o personagem de cada bot. Os personagens são Leon, Claire, Hunk, Jill, Ada, Chris, Umber Eyes, Canine, Lobo, Night Howl e Tundra, ou aleatório.

| Comportamento | Ajuste fino |
|---|---|
| ![Comportamento dos bots](docs/midia/bots-comportamento.jpg) | ![Ajuste fino dos bots](docs/midia/bots-ajuste-fino.jpg) |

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

Mudar um ajuste fino deixa a dificuldade como **Personalizada**.

</details>

### Opções > Jogadores

![Aba Jogadores](instalador-amigos/imagens/5-painel-jogadores.jpg)

- **Copiar IP:** o seu endereço no Radmin.
- **Copiar convite:** a mensagem pronta para mandar, com o seu IP.
- **Copiar opção da Steam:** para quem abre o jogo pela Steam sem usar o instalador do mod.
- **Jogador 1 a 5:** o IP e o nome de quem pode entrar. Quem não está na lista não conecta. Apague o IP para tirar a pessoa.

### Opções > Jogo

![Aba Jogo](docs/midia/opcoes-jogo.jpg)

- **Origem do jogo:** **Steam** acha o jogo sozinha. **Externo** usa a pasta que você escolher, e reconhece o programa do jogo mesmo com outro nome.
- **Colocar a conta no máximo:** opcional. Leva o Passe de Batalha ao nível 120 e os pontos a 999.999. O seu progresso de antes fica guardado, e **Voltar ao meu progresso** traz tudo de volta.
- **Criar atalho:** na área de trabalho e no menu Iniciar.

### Opções > Overlay

![Aba Overlay](docs/midia/opcoes-overlay.jpg)

- **Tecla:** de F5 a F11, ou desligado. O padrão é **F8**.
- **Avisos rápidos:** mostram por cima do jogo quando a sala abre ou alguém entra, sai ou cai.
- **Ver como fica:** mostra o overlay na hora, sem abrir o jogo.

### Opções > Sistema

| Sistema | Testar tudo |
|---|---|
| ![Aba Sistema](docs/midia/opcoes-sistema.jpg) | ![Resultado do Testar tudo](instalador-amigos/imagens/6-testar-tudo.jpg) |

- **Idioma:** português, inglês ou espanhol.
- **Testar tudo:** confere o jogo, o endereço, o servidor, o Radmin, a lista de jogadores, o firewall e o overlay. Não muda nada.
- **Registro técnico:** o que o servidor anotou, para quem for ajudar você.
- **Limpar regras do firewall:** só aparece se alguma regra tiver sobrado.

| English | Español |
|---|---|
| ![Menu em inglês](docs/midia/menu-en.jpg) | ![Menu em espanhol](docs/midia/menu-es.jpg) |

## Dentro do jogo (F8)

<div align="center">
<img src="docs/midia/overlay.gif" alt="O overlay abrindo por cima do jogo, trocando o mapa e fechando" width="720">
</div>

O F8 abre o RE:Nascido por cima da partida, sem Alt+Tab. Use as setas e Enter, ou o mouse. O jogo não pausa.

- **Com bots:** muda a quantidade, o mapa e a duração da próxima partida, e desliga o servidor.
- **Com amigos:** mostra o código da sala e quem já entrou, copia o convite e fecha o servidor.
- **Quem só joga:** vê a janela do instalador com o código da sala.

A tecla só funciona com o jogo na frente. Fora dele, ela continua livre para os outros programas.

## Algo não funciona?

Comece por **Opções > Sistema > Testar tudo**.

<details>
<summary><b>O F8 não aparece</b></summary>

Nas opções de vídeo do jogo, use o modo janela sem bordas. Em tela cheia exclusiva, nenhuma janela aparece por cima. Confira também a tecla em **Opções > Overlay**.
</details>

<details>
<summary><b>"Jogo não encontrado"</b></summary>

Vá em **Opções > Jogo**. Com o jogo fora da Steam, mude para **Externo** e escolha a pasta que tem o `re_chunk_000.pak`. Se você mudou a pasta de lugar, use **Trocar pasta**.
</details>

<details>
<summary><b>"O host não respondeu"</b></summary>

Confira com o host se o Radmin está ligado nos dois PCs, se ele já escolheu **Jogar com amigos** e se o seu IP está na lista dele.
</details>

<details>
<summary><b>O jogo mostra "Falha ao conectar-se com a rede"</b></summary>

O servidor precisa estar ligado antes, e o jogo precisa ser aberto pelo launcher. Aberto direto pelo arquivo, ele não sabe em qual servidor entrar.
</details>

<details>
<summary><b>"O Windows protegeu o computador"</b></summary>

O programa não é assinado, então o aviso é esperado. Só continue se quem te convidou mandou o arquivo: **Mais informações > Executar assim mesmo**.
</details>

<details>
<summary><b>O antivírus acusou</b></summary>

Não libere nem crie exceção. Avise quem te mandou ou abra uma issue.
</details>

## Segurança

- **Fechado por padrão.** Com bots, o servidor só atende o seu próprio PC. Ele só abre para os amigos quando você manda, e volta fechado quando o launcher reabre.
- **Só a sua lista entra.** O servidor recusa qualquer IP que não esteja nela, e o código da sala só vai para quem está.
- **Firewall temporário.** O Windows pede permissão e o launcher libera duas portas (TCP 5080 e UDP 5070), só para a lista, e bloqueia o resto na rede do Radmin. As regras saem sozinhas alguns segundos depois de fechar.
- **Sem segredos nos registros.** Tíquetes da Steam e tokens não são anotados.
- **O jogo fica intacto.** Nenhum arquivo original muda e nada é colocado dentro do processo dele. O servidor apenas lê a posição dos jogadores, para os bots saberem onde você está.

<details>
<summary><b>O que os programas mudam no seu PC</b></summary>

<br>

- Colocam dois arquivos novos na pasta do jogo, com imagens e textos. Nenhum arquivo original muda.
- **Origem Steam:** escrevem o IP do host na opção de inicialização do Re:Verse. As outras opções ficam, e uma cópia do arquivo da Steam é guardada ao lado, em `localconfig.vdf.antes-do-RE-NASCIDO`.
- **Origem Externo:** a Steam não é usada nem alterada. A pasta do jogo e o IP do host ficam anotados em `HKEY_CURRENT_USER\Software\RE-NASCIDO`.
- **Só para quem hospeda:** criam a pasta `RE-Nascido`, dois atalhos e uma anotação na mesma chave do registro.
- **Só se você escolher "Colocar a conta no máximo":** mudam os pontos e o nível no seu progresso, e guardam o de antes em `conta-guardada`.

Os instaladores não pedem administrador, não baixam nada e não trazem o IP de ninguém. Para desfazer, abra o mesmo programa de novo.

</details>

## Tecnologias

| Parte | Feita com |
|---|---|
| **Servidor e bots** | [Go](https://go.dev), com HTTP, WebSocket e DTLS 1.2 sobre UDP |
| **Navegação dos bots** | Grades de caminho tiradas das colisões dos mapas, com busca A* |
| **Launcher** | Go com Win32, Direct2D e DirectWrite, sem navegador nem biblioteca de interface |
| **Controle** | XInput |
| **Overlay** | Janela Win32 comum, por cima do jogo |
| **Fundos do launcher** | Lidos do `re_chunk_000.pak` do jogo instalado, com [klauspost/compress](https://github.com/klauspost/compress) (zstd) |
| **Instaladores** | C# e Windows Forms, com o compilador que já vem no Windows |
| **Visual dentro do jogo** | [Node.js](https://nodejs.org) e ffmpeg |
| **Montagem e testes** | PowerShell e GitHub Actions |
| **Fontes** | Cutive, Saira, Hind e Special Elite, todas livres |

As imagens de fundo vêm do jogo instalado no seu PC, não do programa. Sem o jogo, o fundo fica liso.

### Como as peças se encaixam

```mermaid
flowchart LR
    subgraph PC["PC de quem hospeda"]
        L["Launcher<br>RE-Nascido.exe"]
        S["Servidor"]
        B["Bots"]
        J["Re:Verse"]
        O["Overlay (F8)"]
        L -- liga --> S
        L -- abre --> J
        L -- mostra --> O
        S --- B
        J <-- "TCP 5080 · UDP 5070" --> S
        O -. por cima .- J
    end
    subgraph Amigo["PC de um amigo da lista"]
        J2["Re:Verse"]
    end
    J2 <-- "Radmin VPN" --> S
```

O jogo aceita outro servidor por uma opção de inicialização dele mesmo, `/Rebe/HjmUriStr:http://<ip>:5080`. É ela que o launcher usa.

Para ir mais fundo, veja [arquitetura](terceiros/reverse-offline/docs/architecture.md), [protocolo](terceiros/reverse-offline/docs/protocol.md), [bots](terceiros/reverse-offline/docs/bots.md) e [navegação](terceiros/reverse-offline/docs/navigation.md), em inglês.

## Montar

1. Windows 10 ou 11 de 64 bits. O compilador dos instaladores já vem no Windows.
2. [Go 1.27.5](https://go.dev/dl/), instalado ou extraído em `ferramentas\go-1.27.5`.
3. No PowerShell, nesta pasta:

```powershell
powershell -ExecutionPolicy Bypass -File .\montar-tudo.ps1
```

Ele testa, compila e deixa em `prontos` a pasta `Instalar RE-NASCIDO` e o zip dela. Não baixa nada e não mexe na Steam nem no jogo. O GitHub roda o mesmo script a cada envio.

Para refazer a logo e os textos dentro do jogo também são necessários Node 22.15 ou mais novo, ffmpeg e o jogo instalado pela Steam.

### O que tem aqui

| Pasta | O que é |
|---|---|
| `terceiros/reverse-offline` | O servidor, os bots e o launcher (Go) |
| `instalador-amigos` | Os dois instaladores (C#), o `readme.txt` e as imagens que vão com eles |
| `mod-visual/fonte` | O que gera a logo e os textos dentro do jogo (Node) |
| `docs/midia` | As imagens e animações desta página |
| `logo`, `banner` | A marca do projeto |
| `ferramentas` | Script do ícone e do compilador |
| `CHANGELOG.md` | O que mudou em cada versão |
| `CONTEXTO.md`, `ANOTACOES.md` | Contexto para continuar o projeto e o histórico |

### Cuidados

- Não coloque aqui arquivos do jogo, saves, IPs, listas de jogadores nem registros. O `.gitignore` já cobre os que o programa cria.

## Créditos

- **[Ryan6795](https://github.com/Ryan6795)**, pelo [reverse-offline](https://github.com/Ryan6795/reverse-offline): o servidor, os bots e a engenharia reversa do protocolo. O servidor daqui é uma versão modificada, com licença MIT. Este crédito e o arquivo [`LICENSE`](terceiros/reverse-offline/LICENSE) precisam ficar.
- As fontes Cutive, Saira, Hind e Special Elite, com as licenças em [`fonts`](terceiros/reverse-offline/internal/launcher/fonts).
- Resident Evil e Resident Evil Re:Verse são marcas da Capcom. Este é um projeto de fã, sem ligação com ela.
