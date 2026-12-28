# RE:NASCIDO: o código

Aqui fica o programa inteiro, em Go: o servidor local do Resident Evil Re:Verse, os bots, o launcher, o painel dentro do jogo (F8), a instalação e a atualização. Tudo vira um arquivo só, o `RE-NASCIDO.exe`.

Para saber o que é o projeto e como jogar, leia o [README principal](../README.md).

## Onde está cada coisa

| Pasta | O que tem |
| --- | --- |
| `cmd/re-nascido` | o ponto de entrada do programa |
| `internal/launcher` | a interface (Direct2D), com os textos em português, inglês e espanhol |
| `internal/panel` | o que o launcher manda fazer: ligar o servidor, abrir o jogo, ajustes |
| `internal/server`, `internal/httpapi`, `internal/lobby`, `internal/signaling` | o servidor: login, salas, partidas e a conversa entre os jogos |
| `internal/bots`, `internal/brain`, `internal/nav` | os bots: como entram na partida, como decidem e como andam pelo mapa |
| `internal/overlay` | o painel que abre por cima do jogo |
| `internal/setup`, `internal/update` | instalação, visual, pacotes e atualização |
| `docs` | arquitetura, protocolo, bots e navegação (em inglês) |

## Montar

Use o `montar-tudo.ps1` da raiz do repositório: ele testa e gera o `prontos/RE-NASCIDO.exe`. Só o programa, dentro desta pasta:

```
go vet ./... && go test -count=1 ./internal/... && go build -trimpath -ldflags "-H windowsgui" -o RE-Nascido.exe ./cmd/re-nascido
```

## Licença

MIT, no arquivo [`LICENSE`](LICENSE). Projeto de fã, sem ligação com a Capcom.
