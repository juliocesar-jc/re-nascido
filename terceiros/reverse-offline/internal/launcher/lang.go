package launcher

import (
	"strconv"
	"strings"
)

var langs = map[string]int{"pt": 0, "en": 1, "es": 2}

// say is a text in a language, with its blanks filled in.
func say(lang, key string, args ...string) string {
	s := words[key][langs[lang]]
	for i, a := range args {
		s = strings.ReplaceAll(s, "{"+strconv.Itoa(i)+"}", a)
	}
	return s
}

// answers are what internal/panel says, which is in Portuguese, in English and Spanish. A sentence may be made of
// several of these.
var answers = [][3]string{
	{"Outra ação ainda está em andamento. Tente de novo em instantes.", "Another action is still running. Try again in a moment.", "Otra acción sigue en curso. Inténtalo de nuevo en un momento."},
	{"Servidor aberto só para a sua lista", "Server open only to your list", "Servidor abierto solo para tu lista"},
	{"Servidor reiniciado com a lista nova.", "Server restarted with the new list.", "Servidor reiniciado con la lista nueva."},
	{"Servidor reiniciado", "Server restarted", "Servidor reiniciado"},
	{"Servidor já estava ligado", "The server was already running", "El servidor ya estaba encendido"},
	{"Servidor já estava desligado", "The server was already off", "El servidor ya estaba apagado"},
	{"Servidor desligado", "Server stopped", "Servidor apagado"},
	{"Servidor ligado", "Server running", "Servidor encendido"},
	{"Servidor não ligou: a porta ", "The server did not start: port ", "El servidor no se encendió: el puerto "},
	{" ou a UDP 5070 está em uso por outro programa", " or UDP 5070 is in use by another program", " o el UDP 5070 está en uso por otro programa"},
	{"Servidor não ligou, veja o registro técnico em Ajustes", "The server did not start, see the technical log in System", "El servidor no se encendió, mira el registro técnico en Sistema"},
	{"Servidor não ligou", "The server did not start", "El servidor no se encendió"},
	{", falha ao gravar os registros", ", the logs could not be written", ", no se pudieron guardar los registros"},
	{", e o jogo já está aberto.", ", and the game is already open.", ", y el juego ya está abierto."},
	{", mas o jogo não abriu: ", ", but the game did not open: ", ", pero el juego no se abrió: "},
	{"O jogo não abriu: ", "The game did not open: ", "El juego no se abrió: "},
	{", abrindo o jogo pela Steam.", ", opening the game through Steam.", ", abriendo el juego por Steam."},
	{", abrindo o jogo.", ", opening the game.", ", abriendo el juego."},
	{"Conectando ao host ", "Connecting to host ", "Conectando al host "},
	{"IP inválido. Use o IP do Radmin do host (começa com 26).", "Invalid IP. Use the host's Radmin IP (it starts with 26).", "IP no válida. Usa la IP de Radmin del host (empieza con 26)."},
	{"O host não respondeu. Veja se o seu Radmin está ligado, se o host já abriu o servidor e se o seu IP está na lista dele.",
		"The host did not answer. Check that your Radmin is on, that the host has opened the server and that your IP is on their list.",
		"El host no respondió. Comprueba que tu Radmin esté encendido, que el host haya abierto el servidor y que tu IP esté en su lista."},
	{"Escolha a pasta do jogo antes de conectar.", "Choose the game folder before connecting.", "Elige la carpeta del juego antes de conectar."},
	{"Feche o jogo antes de trocar a origem.", "Close the game before changing where it comes from.", "Cierra el juego antes de cambiar el origen."},
	{"Nada mudou.", "Nothing changed.", "Nada cambió."},
	{"O jogo vai abrir pela Steam.", "The game will open through Steam.", "El juego se abrirá por Steam."},
	{"O jogo vai abrir por ", "The game will open with ", "El juego se abrirá con "},
	{", na pasta escolhida.", ", in the chosen folder.", ", en la carpeta elegida."},
	{"Escolha a pasta onde o Resident Evil Re:Verse está.", "Choose the folder where Resident Evil Re:Verse is.", "Elige la carpeta donde está Resident Evil Re:Verse."},
	{"O jogo não está mais em ", "The game is no longer in ", "El juego ya no está en "},
	{" Escolha a pasta de novo.", " Choose the folder again.", " Elige la carpeta de nuevo."},
	{"Escolha uma pasta deste PC.", "Choose a folder on this PC.", "Elige una carpeta de este PC."},
	{"Esta não é a pasta do jogo: falta o arquivo ", "This is not the game folder: it lacks the file ", "Esta no es la carpeta del juego: falta el archivo "},
	{" Escolha a pasta onde ele está.", " Choose the folder it is in.", " Elige la carpeta donde está."},
	{"Achei os arquivos do Re:Verse, mas nenhum programa que abra o jogo nesta pasta.", "The Re:Verse files are here, but no program that opens the game.", "Los archivos de Re:Verse están aquí, pero ningún programa que abra el juego."},
	{"a Steam não foi encontrada neste PC", "Steam was not found on this PC", "no se encontró Steam en este PC"},
	{"O Radmin VPN não está ligado neste PC. Abra o Radmin, ligue e tente de novo", "Radmin VPN is not running on this PC. Open Radmin, turn it on and try again", "Radmin VPN no está encendido en este PC. Abre Radmin, enciéndelo e inténtalo de nuevo"},
	{"Coloque o IP do Radmin de quem vai jogar", "Enter the Radmin IP of whoever will play", "Pon la IP de Radmin de quien va a jugar"},
	{"O Firewall do Windows está desligado ou liberado em alguma rede. Por segurança, o servidor não foi aberto", "Windows Firewall is off or open on some network. For safety, the server was not opened", "El Firewall de Windows está apagado o abierto en alguna red. Por seguridad, el servidor no se abrió"},
	{"O Windows não recebeu a sua permissão, então nada foi aberto", "Windows did not get your permission, so nothing was opened", "Windows no recibió tu permiso, así que no se abrió nada"},
	{"O Windows não recebeu a sua permissão, então as regras continuam lá.", "Windows did not get your permission, so the rules are still there.", "Windows no recibió tu permiso, así que las reglas siguen ahí."},
	{"As regras do firewall não ficaram prontas, então o servidor não foi aberto", "The firewall rules were not ready, so the server was not opened", "Las reglas del firewall no quedaron listas, así que el servidor no se abrió"},
	{"Esse é o seu próprio IP. Coloque o IP do Radmin de quem vai jogar", "That is your own IP. Enter the Radmin IP of whoever will play", "Esa es tu propia IP. Pon la IP de Radmin de quien va a jugar"},
	{"Feche o servidor para os amigos primeiro.", "Close the server to your friends first.", "Cierra el servidor para los amigos primero."},
	{"Regras removidas.", "Rules removed.", "Reglas quitadas."},
	{"O Windows não deixou abrir o overlay.", "Windows did not let the overlay open.", "Windows no dejó abrir el overlay."},
	{"Aberto no canto da tela. Esc fecha.", "Open in the corner of the screen. Esc closes it.", "Abierto en la esquina de la pantalla. Esc lo cierra."},
	{"feche o jogo primeiro", "close the game first", "cierra el juego primero"},
	{"não consegui guardar o seu progresso, então não mudei nada: ", "your progress could not be kept, so nothing was changed: ", "no se pudo guardar tu progreso, así que no cambió nada: "},
	{"não consegui ler o progresso guardado, então não mudei nada: ", "the saved progress could not be read, so nothing was changed: ", "no se pudo leer el progreso guardado, así que no cambió nada: "},
	{"não achei progresso salvo dentro da pasta do jogo; abra o jogo uma vez e tente de novo", "no saved progress was found in the game folder; open the game once and try again", "no se encontró progreso guardado en la carpeta del juego; abre el juego una vez e inténtalo de nuevo"},
	{"não achei progresso salvo neste PC; abra o jogo uma vez e tente de novo", "no saved progress was found on this PC; open the game once and try again", "no se encontró progreso guardado en este PC; abre el juego una vez e inténtalo de nuevo"},
	{"há mais de um progresso salvo dentro da pasta do jogo, e não sei qual é o seu", "there is more than one saved progress in the game folder, and it is not clear which is yours", "hay más de un progreso guardado en la carpeta del juego y no se sabe cuál es el tuyo"},
	{"Conta no máximo. O seu progresso de antes está guardado. No jogo, abra o Passe de Batalha para receber as recompensas grátis.", "The account is maxed out. Your earlier progress is kept. In the game, open the Battle Pass to get the free rewards.", "La cuenta está al máximo. Tu progreso anterior está guardado. En el juego, abre el Pase de Batalla para recibir las recompensas gratis."},
	{"Pronto, o seu progresso de antes voltou.", "Done, your earlier progress is back.", "Listo, tu progreso anterior volvió."},
	{" Pontos completos.", " Points topped up.", " Puntos completos."},
	{" Não consegui completar os seus pontos: ", " Your points could not be topped up: ", " No se pudieron completar tus puntos: "},

	// the test
	{"Não está na pasta escolhida. Escolha a pasta de novo em Origem do jogo.", "It is not in the chosen folder. Choose the folder again in Game source.", "No está en la carpeta elegida. Elige la carpeta de nuevo en Origen del juego."},
	{"Encontrado na pasta escolhida por você. A versão não é conferida.", "Found in the folder you chose. The version is not checked.", "Encontrado en la carpeta que elegiste. La versión no se comprueba."},
	{"Endereço do servidor", "Server address", "Dirección del servidor"},
	{"O jogo vai abrir no servidor deste PC.", "The game will open on this PC's server.", "El juego se abrirá en el servidor de este PC."},
	{"Visual do RE:Nascido", "RE:Nascido look", "Aspecto de RE:Nascido"},
	{"Instalado no jogo.", "Installed in the game.", "Instalado en el juego."},
	{"Não está no jogo. Dá para jogar sem ele. Para colocar, use o instalador.", "Not in the game. You can play without it. To add it, use the installer.", "No está en el juego. Se puede jugar sin él. Para ponerlo, usa el instalador."},
	{"Não foi encontrada neste PC. Instale a Steam e entre na sua conta.", "Not found on this PC. Install Steam and sign in.", "No se encontró en este PC. Instala Steam e inicia sesión."},
	{"Instalada e aberta.", "Installed and open.", "Instalada y abierta."},
	{"Instalada. Está fechada agora, e abre sozinha quando você clicar em jogar.", "Installed. It is closed now and opens by itself when you play.", "Instalada. Está cerrada ahora y se abre sola cuando juegues."},
	{"O Resident Evil Re:Verse não está instalado na Steam deste PC.", "Resident Evil Re:Verse is not installed in Steam on this PC.", "Resident Evil Re:Verse no está instalado en Steam en este PC."},
	{"Instalado, mas a Steam ainda está baixando ou atualizando. Espere terminar.", "Installed, but Steam is still downloading or updating it. Wait for it to finish.", "Instalado, pero Steam todavía lo está descargando o actualizando. Espera a que termine."},
	{"Instalado, em uma versão que ainda não testamos (", "Installed, in a version we have not tested (", "Instalado, en una versión que aún no probamos ("},
	{"). A testada é a ", "). The tested one is ", "). La probada es la "},
	{"Instalado pela Steam, na versão testada.", "Installed through Steam, in the tested version.", "Instalado por Steam, en la versión probada."},
	{"A Steam ainda aponta o jogo para outro host (", "Steam still points the game at another host (", "Steam todavía dirige el juego a otro host ("},
	{"). Para hospedar aqui, abra o Hospedar RE-NASCIDO e clique em atualizar.", "). To host here, open Hospedar RE-NASCIDO and click update.", "). Para hospedar aquí, abre Hospedar RE-NASCIDO y haz clic en actualizar."},
	{"Ligado e respondendo.", "Running and answering.", "Encendido y respondiendo."},
	{"Ligou, respondeu e foi desligado de novo. Está pronto.", "It started, answered and was stopped again. It is ready.", "Se encendió, respondió y se apagó de nuevo. Está listo."},
	{"Está ligado, mas não respondeu. Feche o RE:Nascido, abra de novo e repita o teste.", "It is running, but did not answer. Close RE:Nascido, open it again and repeat the test.", "Está encendido, pero no respondió. Cierra RE:Nascido, ábrelo de nuevo y repite la prueba."},
	{"Não está ligado. Só faz falta para jogar com amigos.", "Not running. It is only needed to play with friends.", "No está encendido. Solo hace falta para jugar con amigos."},
	{"Lista de jogadores", "Player list", "Lista de jugadores"},
	{"Está vazia. Para jogar com amigos, coloque o IP deles na aba Jogadores.", "It is empty. To play with friends, put their IPs in the Players tab.", "Está vacía. Para jugar con amigos, pon sus IP en la pestaña Jugadores."},
	{" na lista.", " on the list.", " en la lista."},
	{"Aberto para os amigos", "Open to friends", "Abierto para los amigos"},
	{"O servidor responde no seu IP do Radmin.", "The server answers on your Radmin IP.", "El servidor responde en tu IP de Radmin."},
	{"O servidor não responde no seu IP do Radmin. Feche para os amigos e abra de novo.", "The server does not answer on your Radmin IP. Close it to friends and open it again.", "El servidor no responde en tu IP de Radmin. Ciérralo para los amigos y ábrelo de nuevo."},
	{"Firewall do Windows", "Windows Firewall", "Firewall de Windows"},
	{"Ligado. As regras são criadas quando você abre para os amigos.", "On. The rules are made when you open to friends.", "Encendido. Las reglas se crean cuando abres para los amigos."},
	{"Está desligado ou liberado em alguma rede. O modo amigos só abre com ele ligado.", "It is off or open on some network. Playing with friends only works with it on.", "Está apagado o abierto en alguna red. El modo amigos solo se abre con él encendido."},
	{"Overlay no jogo", "In-game overlay", "Overlay en el juego"},
	{" abre o RE:Nascido por cima do jogo.", " opens RE:Nascido over the game.", " abre RE:Nascido sobre el juego."},
	{"Desligado por você nos Ajustes.", "Turned off by you in Options.", "Apagado por ti en Opciones."},
}

var translators = func() (r [3]*strings.Replacer) {
	for l := 1; l < 3; l++ {
		var pairs []string
		for _, a := range answers {
			pairs = append(pairs, a[0], a[l])
		}
		r[l] = strings.NewReplacer(pairs...)
	}
	return r
}()

// whole are answers too short to be looked for inside others.
var whole = map[string][3]string{"Jogo": {"", "Game", "Juego"}, "Servidor": {"", "Server", "Servidor"}, "Ligado.": {"", "On.", "Encendido."}}

// translate puts what internal/panel said in the launcher's language.
func translate(lang, s string) string {
	l := langs[lang]
	if l == 0 {
		return s
	}
	if w, ok := whole[s]; ok {
		return w[l]
	}
	return translators[l].Replace(s)
}
