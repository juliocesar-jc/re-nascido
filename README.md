# RE:NASCIDO

Projeto de fã que faz o multiplayer do Resident Evil Re:Verse (Steam) funcionar de novo depois que o servidor oficial foi desligado. Dá para jogar com amigos pelo Radmin VPN ou contra bots. Sem ligação com a Capcom.

## Só quero jogar
Você precisa do Re:Verse instalado pela Steam e do [Radmin VPN](https://www.radmin-vpn.com). O jogo não vem aqui.

Peça a pasta `Instalar RE-NASCIDO` a quem te convidou, ou baixe em **Actions**, na última montagem que passou. O `readme.txt` dentro dela tem os passos.

## O que os programas mudam no PC
- Colocam dois arquivos novos na pasta do jogo (imagens e textos). Nenhum arquivo original muda.
- Escrevem o IP do host na opção de inicialização do Re:Verse na Steam. As outras opções ficam, e uma cópia do arquivo da Steam é guardada ao lado, em `localconfig.vdf.antes-do-RE-NASCIDO`.
- Só para quem hospeda: criam a pasta `RE-Nascido`, dois atalhos e uma anotação em `HKEY_CURRENT_USER\Software\RE-NASCIDO`.
- Só se você clicar em "Colocar no máximo", nos Ajustes do painel: mudam os pontos e o nível no seu progresso, e guardam o de antes em `conta-guardada`.

Os instaladores não pedem administrador, não baixam nada e não trazem o IP de ninguém. Para desfazer, abra o mesmo programa de novo.

## Segurança
- O servidor começa fechado. Ele só abre para os IPs que o host coloca na lista, e volta fechado quando o painel reabre.
- Ao abrir, o Windows pede permissão e cria regras temporárias no firewall: libera só as duas portas do jogo, só para a lista, e bloqueia o resto na rede do Radmin. As regras saem quando o servidor fecha.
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
| `instalador-amigos` | Os dois instaladores e o `readme.txt` que vai com eles (C#) |
| `mod-visual/fonte` | O que gera a logo e os textos dentro do jogo (Node) |
| `logo`, `banner` | As imagens |
| `ferramentas` | Script do ícone e do compilador |
| `CONTEXTO.md`, `ANOTACOES.md` | Contexto para continuar o projeto e o histórico |

## Cuidados
- Mantenha o repositório privado: o `logo.pak.gz` e as imagens de `mod-visual/fonte` têm arte do jogo, que é da Capcom.
- Não coloque aqui arquivos do jogo, saves, IPs, listas de jogadores nem registros. O `.gitignore` já cobre os que o programa cria.
- O servidor é uma versão modificada do [reverse-offline](https://github.com/Ryan6795/reverse-offline), de Ryan6795, com licença MIT. O crédito e o arquivo `LICENSE` precisam ficar.
