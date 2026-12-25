# Changelog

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

### Créditos
Feito a partir do [reverse-offline](https://github.com/Ryan6795/reverse-offline), de [Ryan6795](https://github.com/Ryan6795) (MIT).
