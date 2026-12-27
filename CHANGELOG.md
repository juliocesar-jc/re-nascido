# Changelog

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

### Créditos
Feito a partir do [reverse-offline](https://github.com/Ryan6795/reverse-offline), de [Ryan6795](https://github.com/Ryan6795) (MIT).
