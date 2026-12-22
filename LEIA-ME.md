# RE:NASCIDO

Projeto de fã que faz o Resident Evil Re:Verse (Steam) funcionar de novo depois que a Capcom desligou o servidor. Dá para jogar contra bots ou com amigos pelo Radmin VPN. Sem ligação com a Capcom.

## Continuar o projeto
Abra esta pasta no seu editor ou assistente. O contexto está em `CONTEXTO.md`, com tudo o que já foi feito, as decisões e o que falta.

## O que tem aqui
| Pasta | O que é |
|---|---|
| `terceiros/reverse-offline` | O servidor e o painel RE:Nascido (Go) |
| `instalador-amigos` | Os dois instaladores: só jogar e hospedar (C#) |
| `mod-visual/fonte` | O que gera a logo e os textos dentro do jogo (Node) |
| `logo`, `banner` | As imagens |
| `ferramentas` | Script do ícone e do compilador |
| `ANOTACOES.md` | O histórico do que foi descoberto e testado |

## Preparar o PC
1. Windows 10 ou 11 de 64 bits. O compilador dos instaladores já vem no Windows.
2. Baixe o Go 1.27.5 em https://go.dev/dl/ (`go1.27.5.windows-amd64.zip`) e extraia em `ferramentas\go-1.27.5`, para existir `ferramentas\go-1.27.5\go\bin\go.exe`. Se você já tem o Go instalado, ele também serve.
3. Para baixar e enviar mudanças pelo GitHub, instale o Git.
4. Só para refazer a logo dentro do jogo: Node 22.15 ou mais novo, ffmpeg e o jogo instalado.

## Montar tudo
No PowerShell, dentro desta pasta:

```powershell
powershell -ExecutionPolicy Bypass -File .\montar-tudo.ps1
```

Ele testa, compila e deixa em `prontos` o `RE-Nascido.exe` e os dois zips para mandar aos amigos. Não baixa nada e não mexe na Steam nem no jogo.

## Rodar
O jeito mais simples é usar o `Hospedar RE-NASCIDO.zip` que sai em `prontos`: ele instala o painel numa pasta à parte e cria o atalho. Não rode o `RE-Nascido.exe` dentro da pasta do código, porque ele grava os seus ajustes ali.

## Cuidados
- Mantenha o repositório privado. O `logo.pak` e as imagens de `mod-visual/fonte` têm arte do jogo, que é da Capcom.
- Lista de jogadores, ajustes, registros e progresso do jogo não entram no repositório. O `.gitignore` já cuida disso.
- O servidor é uma versão modificada do [reverse-offline](https://github.com/Ryan6795/reverse-offline), de Ryan6795, com licença MIT. Mantenha o crédito e o arquivo `LICENSE`.
