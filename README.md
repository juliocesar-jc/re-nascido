# RE:NASCIDO

Projeto de fã que faz o multiplayer do Resident Evil Re:Verse (Steam) funcionar de novo depois que o servidor oficial foi desligado. Dá para jogar com amigos pelo Radmin VPN ou contra bots. Sem ligação com a Capcom.

> **Este projeto existe por causa do [reverse-offline](https://github.com/Ryan6795/reverse-offline), de [Ryan6795](https://github.com/Ryan6795).** O servidor, os bots e o estudo de como o jogo conversa com a rede são a base que ele fez e liberou com licença MIT. O RE:NASCIDO coloca por cima o painel em português, os instaladores, o modo amigos com firewall, o overlay e o visual. Obrigado, Ryan!
>
> *This project is built on [reverse-offline](https://github.com/Ryan6795/reverse-offline) by [Ryan6795](https://github.com/Ryan6795) (MIT). The server, the bots and the protocol research are his work.*

## Só quero jogar
Você precisa do Re:Verse e do [Radmin VPN](https://www.radmin-vpn.com). O jogo não vem aqui.

Em **Origem do jogo**, escolha **Steam**, que acha o jogo sozinha, ou **Externo**, para apontar a pasta onde ele está. É a pasta que tem o arquivo `re_chunk_000.pak`; o programa do jogo é reconhecido mesmo com outro nome.

Peça a pasta `Instalar RE-NASCIDO` a quem te convidou, ou baixe em **Releases**. O `readme.txt` dentro dela tem os passos.

## Dentro do jogo
- **F8** abre o RE:NASCIDO por cima do jogo: código da sala, quem entrou, bots, mapa e duração da próxima partida. Quem só joga vê a janela do instalador com o código da sala.
- Avisos rápidos mostram quando alguém entra, sai ou cai.
- A tecla e os avisos mudam em **Ajustes**. Se nada aparecer, use o modo janela sem bordas nas opções de vídeo do jogo.
- É uma janela comum do Windows. Nada entra no processo do jogo, e a tecla só é usada com ele aberto.

Alguma coisa não funciona? No RE:Nascido, abra **Opções > Sistema > Testar tudo**.

## Como é
As imagens usam nomes e IPs inventados. No lugar do jogo há um fundo de demonstração.

| Quem joga | Quem hospeda |
|---|---|
| ![Instalar o mod](instalador-amigos/imagens/1-instalar-mod.jpg) | ![Instalar o servidor](instalador-amigos/imagens/3-hospedar.jpg) |
| ![Código da sala e botão JOGAR](instalador-amigos/imagens/2-jogar.jpg) | ![Overlay aberto com F8](instalador-amigos/imagens/8-overlay-F8.jpg) |

**O launcher**

| Menu | Jogar | Testar tudo |
|---|---|---|
| ![Menu principal](instalador-amigos/imagens/7-menu.jpg) | ![Menu Jogar](instalador-amigos/imagens/4-painel-jogar.jpg) | ![Testar tudo](instalador-amigos/imagens/6-testar-tudo.jpg) |

| Jogadores | Bots | Partida |
|---|---|---|
| ![Aba Jogadores](instalador-amigos/imagens/5-painel-jogadores.jpg) | ![Aba Bots](instalador-amigos/imagens/9-painel-bots.jpg) | ![Aba Partida](instalador-amigos/imagens/10-painel-ajustes.jpg) |

As imagens de fundo vêm do jogo instalado no seu PC, não do programa. As fontes são livres: Cutive, Saira, Hind e Special Elite, com as licenças em `terceiros/reverse-offline/internal/launcher/fonts`.

A lista de jogadores, os ajustes e o IP do host ficam salvos entre uma partida e outra.

## O que os programas mudam no PC
- Colocam dois arquivos novos na pasta do jogo (imagens e textos). Nenhum arquivo original muda.
- Escrevem o IP do host na opção de inicialização do Re:Verse na Steam. As outras opções ficam, e uma cópia do arquivo da Steam é guardada ao lado, em `localconfig.vdf.antes-do-RE-NASCIDO`.
- Com a origem Externo, a Steam não é usada nem alterada. A pasta do jogo e o IP do host ficam anotados em `HKEY_CURRENT_USER\Software\RE-NASCIDO`, e o jogo recebe o endereço quando é aberto pelo botão JOGAR.
- Só para quem hospeda: criam a pasta `RE-Nascido`, dois atalhos e uma anotação em `HKEY_CURRENT_USER\Software\RE-NASCIDO`.
- Só se você clicar em "Colocar no máximo", em Opções > Jogo: mudam os pontos e o nível no seu progresso, e guardam o de antes em `conta-guardada`.

Os instaladores não pedem administrador, não baixam nada e não trazem o IP de ninguém. Para desfazer, abra o mesmo programa de novo.

## Segurança
- O servidor começa fechado. Ele só abre para os IPs que o host coloca na lista, e volta fechado quando o painel reabre.
- Ao abrir, o Windows pede permissão e cria regras temporárias no firewall: libera só as duas portas do jogo, só para a lista, e bloqueia o resto na rede do Radmin. As regras saem quando o servidor fecha.
- O código da sala só é entregue a quem está na lista do host.
- Tíquetes da Steam e tokens não vão para os registros.
- O programa não é assinado, então o Windows pode mostrar um aviso azul. Se o antivírus acusar, não crie exceção: abra uma issue.

## Montar
1. Windows 10 ou 11 de 64 bits. O compilador dos instaladores já vem no Windows.
2. [Go 1.27.5](https://go.dev/dl/), instalado ou extraído em `ferramentas\go-1.27.5`.
3. No PowerShell, nesta pasta:

```powershell
powershell -ExecutionPolicy Bypass -File .\montar-tudo.ps1
```

Ele testa, compila e deixa em `prontos` a pasta `Instalar RE-NASCIDO` e o zip dela. Não baixa nada e não mexe na Steam nem no jogo. O GitHub roda o mesmo script a cada envio.

Para refazer a logo e os textos dentro do jogo também são necessários Node 22.15 ou mais novo, ffmpeg e o jogo instalado pela Steam.

## O que tem aqui
| Pasta | O que é |
|---|---|
| `terceiros/reverse-offline` | O servidor e o painel (Go) |
| `instalador-amigos` | Os dois instaladores (C#), o `readme.txt` e as imagens que vão com eles |
| `mod-visual/fonte` | O que gera a logo e os textos dentro do jogo (Node) |
| `logo`, `banner` | As imagens |
| `ferramentas` | Script do ícone e do compilador |
| `CONTEXTO.md`, `ANOTACOES.md` | Contexto para continuar o projeto e o histórico |

## Cuidados
- Mantenha o repositório privado: o `logo.pak.gz` e as imagens de `mod-visual/fonte` têm arte do jogo, que é da Capcom.
- Não coloque aqui arquivos do jogo, saves, IPs, listas de jogadores nem registros. O `.gitignore` já cobre os que o programa cria.
- O servidor é uma versão modificada do [reverse-offline](https://github.com/Ryan6795/reverse-offline), de Ryan6795, com licença MIT. O crédito do começo desta página e o arquivo `LICENSE` precisam ficar.
