package launcher

import (
	"strconv"
	"strings"

	"renascido/internal/canvas"
)

var langs = map[string]int{"pt": 0, "en": 1, "es": 2}

// say is a text in a language, with its blanks filled in.
func say(lang, key string, args ...string) string {
	s := canvas.Marks(words[key][langs[lang]])
	for i, a := range args {
		s = strings.ReplaceAll(s, "{"+strconv.Itoa(i)+"}", a)
	}
	return s
}

// Language is the one to speak: the saved one, or the one of Windows while none was chosen.
func Language(saved string) string {
	if _, ok := langs[saved]; ok {
		return saved
	}
	return systemLanguage()
}

// Translate puts what is written in Portuguese outside this package in a language.
func Translate(lang, text string) string { return translate(lang, text) }

// answers are what internal/panel says, which is in Portuguese, in English and Spanish. A sentence may be made of
// several of these.
var answers = [][3]string{
	// the server of friends
	{"O servidor parou de responder. Quem entra pela rede de casa ou pelo Radmin não segue para outro PC: peça o código novo a quem continuou", "The server stopped answering. Those who join through the home network or Radmin do not follow to another PC: ask for the new code", "El servidor dejó de responder. Quien entra por la red de casa o por Radmin no sigue a otro PC: pide el código nuevo a quien continuó"},
	{"Quem hospedava caiu, e não havia ninguém que pudesse assumir o servidor", "The host dropped, and there was nobody who could take over the server", "Quien alojaba se desconectó, y no había nadie que pudiera asumir el servidor"},
	{"Ninguém aqui pode assumir o servidor. Escolha um sucessor, ou feche o servidor para todos", "Nobody here can take over the server. Choose who takes over, or close the server for everyone", "Nadie aquí puede asumir el servidor. Elige quién asume, o cierra el servidor para todos"},
	{"Quem hospedava caiu, e este PC não conseguiu assumir o servidor. ", "The host dropped, and this PC could not take over the server. ", "Quien alojaba se desconectó, y este PC no pudo asumir el servidor. "},
	{"Quem hospedava caiu, e este PC não conseguiu assumir: o servidor ", "The host dropped, and this PC could not take over: the server ", "Quien alojaba se desconectó, y este PC no pudo asumir: el servidor "},
	{"As escolhas foram salvas, mas só valem depois de reiniciar o servidor", "The choices were saved, but they only hold after the server is restarted", "Las opciones se guardaron, pero solo valen después de reiniciar el servidor"},
	{"Outra ação ainda está em andamento. Tente de novo em instantes", "Another action is still running. Try again in a moment", "Otra acción sigue en curso. Inténtalo de nuevo en un momento"},
	{"As portas do jogo estão em uso por outro programa neste PC", "The game's ports are in use by another program on this PC", "Los puertos del juego están en uso por otro programa en este PC"},
	{"Você ainda não está dentro do servidor", "You are not inside the server yet", "Aún no estás dentro del servidor"},
	{"Você não está em nenhum servidor", "You are not on any server", "No estás en ningún servidor"},
	{"Ninguém respondeu ao seu pedido", "Nobody answered your request", "Nadie respondió a tu pedido"},
	{"Quem hospeda não provou quem é, então a ligação foi desfeita", "The host did not prove who they are, so the connection was dropped", "Quien aloja no demostró quién es, así que la conexión se deshizo"},
	{"Os dois PCs não se ligaram. Peça um convite novo e tente de novo", "The two PCs did not connect. Ask for a new invite and try again", "Los dos PC no se conectaron. Pide una invitación nueva e inténtalo de nuevo"},
	{"O Windows não deixou abrir a ligação direta", "Windows did not let the direct connection open", "Windows no dejó abrir la conexión directa"},
	{"A ligação funciona, mas o servidor não respondeu", "The connection works, but the server did not answer", "La conexión funciona, pero el servidor no respondió"},
	{"Este PC está sem rede", "This PC has no network", "Este PC no tiene red"},
	{"Esse é um convite. Aqui entra a resposta de quem recebeu o convite", "That is an invite. What goes here is the answer of who got the invite", "Eso es una invitación. Aquí va la respuesta de quien la recibió"},
	{"Essa é uma resposta. Aqui entra o convite de quem está hospedando", "That is an answer. What goes here is the invite of who is hosting", "Eso es una respuesta. Aquí va la invitación de quien aloja"},
	{"Esse código não tem nenhum endereço. A outra pessoa está sem internet?", "That code has no address in it. Is the other person offline?", "Ese código no tiene ninguna dirección. ¿La otra persona no tiene internet?"},
	{"O servidor não respondeu", "The server did not answer", "El servidor no respondió"},
	{"Esse convite já foi usado", "That invite was already used", "Esa invitación ya se usó"},
	{"O servidor mudou e não dá mais para falar com ele", "The server changed and can no longer be reached", "El servidor cambió y ya no se puede hablar con él"},
	{"Não achei nenhum jogo com esse código. Confira o código e se o servidor ainda está aberto", "No game was found with that code. Check the code and whether the server is still open", "No se encontró ningún juego con ese código. Revisa el código y si el servidor sigue abierto"},
	{"Esse servidor não está mais na lista", "That server is no longer on the list", "Ese servidor ya no está en la lista"},
	{"O pedido não foi aceito", "The request was not accepted", "El pedido no fue aceptado"},
	{"O servidor parou de responder", "The server stopped answering", "El servidor dejó de responder"},
	{"O servidor desse código já foi fechado", "The server of that code was already closed", "El servidor de ese código ya se cerró"},
	{"Vocês se acharam, mas a internet de vocês não deixou os dois PCs se ligarem direto", "You found each other, but your internet did not let the two PCs connect directly", "Se encontraron, pero su internet no dejó que los dos PC se conectaran directamente"},
	{"Feche o jogo antes. Ele precisa abrir já no servidor de quem hospeda", "Close the game first. It has to open already on the host's server", "Cierra el juego antes. Tiene que abrirse ya en el servidor de quien aloja"},
	{"O código tem 10 letras e números, como ABCDE-FGHJK. Confira e digite de novo", "The code has 10 letters and numbers, like ABCDE-FGHJK. Check it and type it again", "El código tiene 10 letras y números, como ABCDE-FGHJK. Revísalo y escríbelo de nuevo"},
	{"O quadro público não respondeu. Confira se este PC está com internet", "The public board did not answer. Check that this PC is online", "El tablón público no respondió. Comprueba que este PC tiene internet"},
	{"Muita gente usou esse código agora há pouco. Espere uns minutos e tente de novo", "Many people used that code just now. Wait a few minutes and try again", "Mucha gente usó ese código hace poco. Espera unos minutos e inténtalo de nuevo"},
	{"Alguém bloqueou a entrada desse servidor. Espere um minuto e tente de novo, com a lista atualizada ou com um código novo", "Somebody blocked the entrance of that server. Wait a minute and try again, with the list refreshed or with a new code", "Alguien bloqueó la entrada de ese servidor. Espera un minuto e inténtalo de nuevo, con la lista actualizada o con un código nuevo"},
	{"Esse servidor tem senha", "That server has a password", "Ese servidor tiene contraseña"},
	{"Esse código agora é do servidor de outra pessoa", "That code now belongs to somebody else's server", "Ese código ahora es del servidor de otra persona"},
	{"Faça um convite novo e mande para quem vai entrar", "Make a new invite and send it to who is going to join", "Crea una invitación nueva y envíala a quien va a entrar"},
	{"Esse código não está completo. Copie de novo, do começo ao fim", "That code is not complete. Copy it again, from beginning to end", "Ese código no está completo. Cópialo de nuevo, de principio a fin"},
	{"Esse código é de outra versão do teste. Os dois precisam do mesmo arquivo", "That code is of another version. Both need the same version of RE:NASCIDO", "Ese código es de otra versión. Los dos necesitan la misma versión de RE:NASCIDO"},
	{"Essa pessoa não está mais aqui", "That person is no longer here", "Esa persona ya no está aquí"},
	{"Não consegui ler a lista de banidos, então o servidor não foi aberto", "The list of banned people could not be read, so the server was not opened", "No se pudo leer la lista de vetados, así que el servidor no se abrió"},
	{"Não achei o servidor com essa senha. Confira a senha. Se ela estiver certa, o servidor pode ter acabado de fechar", "The server was not found with that password. Check the password. If it is right, the server may have just closed", "No se encontró el servidor con esa contraseña. Revísala. Si es correcta, puede que el servidor acabe de cerrarse"},
	{"Vale a partir da próxima partida", "It holds from the next match on", "Vale a partir de la próxima partida"},
	{"Não consegui falar com o painel. Feche o RE:NASCIDO e abra de novo", "The panel could not be reached. Close RE:NASCIDO and open it again", "No se pudo hablar con el panel. Cierra RE:NASCIDO y ábrelo de nuevo"},

	{"Feche o jogo antes. Ele abre de novo sozinho, já no servidor de quem hospeda", "Close the game first. It opens again by itself, on the host's server", "Cierra el juego antes. Se abre de nuevo solo, ya en el servidor de quien aloja"},
	{"Feche o jogo antes", "Close the game first", "Cierra el juego antes"},
	{"Ninguém respondeu nesse endereço. Veja se vocês estão na mesma rede e se o servidor já está aberto", "Nobody answered at that address. Check that you are on the same network and that the server is already open", "Nadie respondió en esa dirección. Comprueba que estén en la misma red y que el servidor ya esté abierto"},
	{"Esse servidor não está mais na rede", "That server is no longer on the network", "Ese servidor ya no está en la red"},
	{"Esse é o seu próprio servidor", "That is your own server", "Ese es tu propio servidor"},
	{"Vocês estão com versões diferentes do RE:NASCIDO. Atualizem os dois para jogar juntos", "You have different versions of RE:NASCIDO. Update both to play together", "Tienen versiones distintas de RE:NASCIDO. Actualicen los dos para jugar juntos"},
	{"Esse não é um endereço válido", "That is not a valid address", "Esa no es una dirección válida"},
	{"Essa pessoa não está mais esperando", "That person is no longer waiting", "Esa persona ya no está esperando"},
	{"Essa pessoa não está mais na lista", "That person is no longer on the list", "Esa persona ya no está en la lista"},
	{"Nenhuma VPN está ligada neste PC. Ligue o Radmin VPN, ou escolha a rede de casa, e tente de novo", "No VPN is on in this PC. Turn on Radmin VPN, or choose your home network, and try again", "No hay ninguna VPN encendida en este PC. Enciende Radmin VPN, o elige la red de casa, e inténtalo de nuevo"},
	{" está em uso por outro programa", " is in use by another program", " está en uso por otro programa"},
	{"Aberto para a sua rede.", "Open to your network.", "Abierto para tu red."},
	{"Servidor aberto para a sua rede", "Server open to your network", "Servidor abierto para tu red"},
	{"Tudo pronto.", "All set.", "Todo listo."},
	{"Pronto.", "Done.", "Listo."},
	{"Salvo.", "Saved.", "Guardado."},
	{"Agora escolha a pasta do jogo.", "Now choose the game folder.", "Ahora elige la carpeta del juego."},
	{" O visual do RE:NASCIDO ficou de fora, porque já existe outro mod no lugar dele.", " The RE:NASCIDO look was left out, because another mod is already in its place.", " El aspecto de RE:NASCIDO quedó fuera, porque ya hay otro mod en su lugar."},
	{" O visual do RE:NASCIDO ficou de fora, porque os arquivos deste jogo não são os que o programa conhece.", " The RE:NASCIDO look was left out, because the files of this game are not the ones the program knows.", " El aspecto de RE:NASCIDO quedó fuera, porque los archivos de este juego no son los que el programa conoce."},
	{"Não consegui consultar a página do projeto. Veja a sua internet e tente de novo", "The project's page could not be reached. Check your internet and try again", "No se pudo consultar la página del proyecto. Revisa tu internet e inténtalo de nuevo"},
	{"A página do projeto ainda não está aberta ao público, então não há versão para comparar", "The project's page is not open to the public yet, so there is no version to compare", "La página del proyecto aún no está abierta al público, así que no hay versión para comparar"},
	{"Escolha a pasta do Resident Evil Re:Verse. É a que tem o arquivo re_chunk_000.pak.", "Choose the Resident Evil Re:Verse folder. It is the one with the file re_chunk_000.pak.", "Elige la carpeta de Resident Evil Re:Verse. Es la que tiene el archivo re_chunk_000.pak."},
	{"A tecla ", "The key ", "La tecla "},
	{" já está em uso por outro programa. Escolha outra em Opções, Sistema.", " is already used by another program. Choose another in Options, System.", " ya la usa otro programa. Elige otra en Opciones, Sistema."},

	// putting the program in its place and taking it away
	{"O RE:NASCIDO está aberto.\n\nFeche ele e abra este arquivo de novo.", "RE:NASCIDO is open.\n\nClose it and open this file again.", "RE:NASCIDO está abierto.\n\nCiérralo y abre este archivo de nuevo."},
	{"O RE:NASCIDO está aberto com um jogo ou servidor em andamento. Feche e tente de novo.", "RE:NASCIDO is open with a game or a server running. Close it and try again.", "RE:NASCIDO está abierto con un juego o un servidor en marcha. Ciérralo e inténtalo de nuevo."},
	{"Não consegui instalar: o Windows não deixou gravar na pasta do RE:NASCIDO.\n\nFeche o RE:NASCIDO e abra este arquivo de novo.", "It could not be installed: Windows did not allow writing in the RE:NASCIDO folder.\n\nClose RE:NASCIDO and open this file again.", "No se pudo instalar: Windows no dejó escribir en la carpeta de RE:NASCIDO.\n\nCierra RE:NASCIDO y abre este archivo de nuevo."},
	{"Não consegui instalar.", "It could not be installed.", "No se pudo instalar."},
	{"A pasta ", "The folder ", "La carpeta "},
	{" já tem outras coisas dentro, e eu não mexo nela.", " already has other things in it, so it was left alone.", " ya tiene otras cosas dentro, así que no se tocó."},
	{"O RE:NASCIDO não abriu.", "RE:NASCIDO did not open.", "RE:NASCIDO no se abrió."},
	{"O RE:NASCIDO não conseguiu abrir a janela.", "RE:NASCIDO could not open its window.", "RE:NASCIDO no pudo abrir su ventana."},
	{"Remover o RE:NASCIDO deste PC?\n\nSeu progresso no jogo fica como está.", "Remove RE:NASCIDO from this PC?\n\nYour game progress stays as it is.", "¿Quitar RE:NASCIDO de este PC?\n\nTu progreso en el juego se queda como está."},
	{"Quase tudo foi removido. Falta só apagar esta pasta:", "Almost everything was removed. Only this folder is left to delete:", "Se quitó casi todo. Solo falta borrar esta carpeta:"},
	{"O RE:NASCIDO foi removido.", "RE:NASCIDO was removed.", "RE:NASCIDO se quitó."},
	{"Não há versão nova", "There is no new version", "No hay versión nueva"},
	{"A nova versão não foi baixada. Nada mudou neste PC. Tente de novo mais tarde", "The new version was not downloaded. Nothing changed on this PC. Try again later", "La nueva versión no se descargó. Nada cambió en este PC. Inténtalo más tarde"},
	{"O Windows não deixou abrir a nova versão. A de antes continua aqui", "Windows did not let the new version open. The earlier one is still here", "Windows no dejó abrir la nueva versión. La anterior sigue aquí"},
	{"Esta cópia não foi instalada. Para remover, apague a pasta dela", "This copy was not installed. To remove it, delete its folder", "Esta copia no fue instalada. Para quitarla, borra su carpeta"},
	{"O Windows não recebeu a sua permissão, então nada foi removido", "Windows did not get your permission, so nothing was removed", "Windows no recibió tu permiso, así que no se quitó nada"},
	{"Não consegui confirmar a remoção das regras do firewall; tente de novo", "Could not confirm the firewall rules were removed; try again", "No se pudo confirmar que se quitaron las reglas del firewall; inténtalo de nuevo"},
	{"Já existe outro mod no lugar do visual do RE:NASCIDO, e eu não mexo nele. Continue sem o visual", "Another mod is already where the RE:NASCIDO look goes, and it was left alone. Continue without the look", "Ya hay otro mod en el lugar del aspecto de RE:NASCIDO, y no se tocó. Continúa sin el aspecto"},
	{"Não consegui montar o visual do RE:NASCIDO com os arquivos deste jogo. Continue sem o visual", "The RE:NASCIDO look could not be made from the files of this game. Continue without the look", "No se pudo montar el aspecto de RE:NASCIDO con los archivos de este juego. Continúa sin el aspecto"},
	{"O Windows não deixou gravar na pasta do jogo. Feche o jogo e tente de novo", "Windows did not allow writing in the game folder. Close the game and try again", "Windows no dejó escribir en la carpeta del juego. Cierra el juego e inténtalo de nuevo"},
	{"Tem um jogo da Steam aberto. Feche o jogo e tente de novo", "A Steam game is open. Close it and try again", "Hay un juego de Steam abierto. Ciérralo e inténtalo de nuevo"},
	{"A Steam não fechou. Feche pelo menu Steam, Sair, e tente de novo", "Steam did not close. Close it from the Steam menu, Exit, and try again", "Steam no se cerró. Ciérralo desde el menú Steam, Salir, e inténtalo de nuevo"},
	{"A Steam não fechou: ", "Steam did not close: ", "Steam no se cerró: "},
	{"Achei esse servidor, mas o PC de quem hospeda não responde. Ele deve ter sido desligado ou ficado sem internet", "Found that server, but the PC hosting it does not answer. It was probably turned off or lost its internet", "Encontré ese servidor, pero el PC del anfitrión no responde. Probablemente se apagó o se quedó sin internet"},
	{"O arquivo da Steam está em um formato que não conheço, então não mexi nele", "Steam's file is in an unknown format, so it was left alone", "El archivo de Steam tiene un formato desconocido, así que no se tocó"},
	{"Não está no jogo. Dá para jogar sem ele. Para colocar, use Opções, Jogo.", "Not in the game. You can play without it. To add it, use Options, Game.", "No está en el juego. Se puede jugar sin él. Para ponerlo, usa Opciones, Juego."},
	{"). Feche a Steam e o RE:NASCIDO, abra o RE:NASCIDO de novo e repita o teste.", "). Close Steam and RE:NASCIDO, open RE:NASCIDO again and repeat the test.", "). Cierra Steam y RE:NASCIDO, abre RE:NASCIDO de nuevo y repite la prueba."},
	{"Nenhuma VPN está ligada. Só faz falta para jogar com amigos.", "No VPN is on. It is only needed to play with friends.", "No hay ninguna VPN encendida. Solo hace falta para jugar con amigos."},
	{"Pronta: ", "Ready: ", "Lista: "},
	{"O servidor responde na rede.", "The server answers on the network.", "El servidor responde en la red."},
	{"O servidor não responde na rede. Feche para os amigos e abra de novo.", "The server does not answer on the network. Close it to friends and open it again.", "El servidor no responde en la red. Ciérralo para los amigos y ábrelo de nuevo."},
	{"Ligado, com a permissão do RE:NASCIDO.", "On, with RE:NASCIDO's permission.", "Encendido, con el permiso de RE:NASCIDO."},
	{"Ligado. O Windows pede a sua permissão na primeira vez que você hospedar.", "On. Windows asks for your permission the first time you host.", "Encendido. Windows pide tu permiso la primera vez que alojes."},
	{"Outra ação ainda está em andamento. Tente de novo em instantes.", "Another action is still running. Try again in a moment.", "Otra acción sigue en curso. Inténtalo de nuevo en un momento."},
	{"Servidor reiniciado", "Server restarted", "Servidor reiniciado"},
	{"Servidor já estava ligado", "The server was already running", "El servidor ya estaba encendido"},
	{"Servidor já estava desligado", "The server was already off", "El servidor ya estaba apagado"},
	{"Servidor desligado", "Server stopped", "Servidor apagado"},
	{"Servidor ligado", "Server running", "Servidor encendido"},
	{"Servidor não ligou: a porta ", "The server did not start: port ", "El servidor no se encendió: el puerto "},
	{" ou a UDP 5070 está em uso por outro programa", " or UDP 5070 is in use by another program", " o el UDP 5070 está en uso por otro programa"},
	{"Servidor não ligou, veja o registro técnico em Opções, Sistema, Avançado", "The server did not start, see the technical log in Options, System, Advanced", "El servidor no se encendió, mira el registro técnico en Opciones, Sistema, Avanzado"},
	{"Servidor não ligou: ", "The server did not start: ", "El servidor no se encendió: "},
	{"os mapas dos bots não puderam ser montados, porque os arquivos deste jogo não são os que o programa conhece", "the maps for the bots could not be made, because the files of this game are not the ones the program knows", "no se pudieron crear los mapas de los bots, porque los archivos de este juego no son los que el programa conoce"},
	{"os mapas dos bots não puderam ser montados: ", "the maps for the bots could not be made: ", "no se pudieron crear los mapas de los bots: "},
	{"Servidor não ligou", "The server did not start", "El servidor no se encendió"},
	{", falha ao gravar os registros", ", the logs could not be written", ", no se pudieron guardar los registros"},
	{", e o jogo já está aberto.", ", and the game is already open.", ", y el juego ya está abierto."},
	{", mas o jogo não abriu: ", ", but the game did not open: ", ", pero el juego no se abrió: "},
	{"O jogo não abriu: ", "The game did not open: ", "El juego no se abrió: "},
	{", abrindo o jogo pela Steam.", ", opening the game through Steam.", ", abriendo el juego por Steam."},
	{", abrindo o jogo.", ", opening the game.", ", abriendo el juego."},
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
	{"A Steam não foi encontrada neste PC.", "Steam was not found on this PC.", "No se encontró Steam en este PC."},
	{"a Steam não foi encontrada neste PC", "Steam was not found on this PC", "no se encontró Steam en este PC"},
	{"O Resident Evil Re:Verse não está instalado em nenhuma biblioteca da Steam.", "Resident Evil Re:Verse is not installed in any Steam library.", "Resident Evil Re:Verse no está instalado en ninguna biblioteca de Steam."},
	{"O Firewall do Windows está desligado ou liberado em alguma rede. Por segurança, o servidor não foi aberto", "Windows Firewall is off or open on some network. For safety, the server was not opened", "El Firewall de Windows está apagado o abierto en alguna red. Por seguridad, el servidor no se abrió"},
	{"O Windows não recebeu a sua permissão, então nada foi aberto", "Windows did not get your permission, so nothing was opened", "Windows no recibió tu permiso, así que no se abrió nada"},
	{"O Windows não recebeu a sua permissão, então as regras continuam lá.", "Windows did not get your permission, so the rules are still there.", "Windows no recibió tu permiso, así que las reglas siguen ahí."},
	{"As regras do firewall não ficaram prontas, então o servidor não foi aberto", "The firewall rules were not ready, so the server was not opened", "Las reglas del firewall no quedaron listas, así que el servidor no se abrió"},
	{"Feche o servidor para os amigos primeiro.", "Close the server to your friends first.", "Cierra el servidor para los amigos primero."},
	{"Regras removidas.", "Rules removed.", "Reglas quitadas."},
	{"O Windows não deixou abrir o painel do jogo.", "Windows did not let the in-game panel open.", "Windows no dejó abrir el panel del juego."},
	{"Aberto no canto da tela. Esc fecha.", "Open in the corner of the screen. Esc closes it.", "Abierto en la esquina de la pantalla. Esc lo cierra."},
	{"feche o jogo primeiro", "close the game first", "cierra el juego primero"},
	{"não consegui guardar o seu progresso, então não mudei nada: ", "your progress could not be kept, so nothing was changed: ", "no se pudo guardar tu progreso, así que no cambió nada: "},
	{"não consegui ler o progresso guardado, então não mudei nada: ", "the saved progress could not be read, so nothing was changed: ", "no se pudo leer el progreso guardado, así que no cambió nada: "},
	{"não achei progresso salvo dentro da pasta do jogo; abra o jogo uma vez e tente de novo", "no saved progress was found in the game folder; open the game once and try again", "no se encontró progreso guardado en la carpeta del juego; abre el juego una vez e inténtalo de nuevo"},
	{"não achei progresso salvo do jogo neste PC; abra o jogo uma vez e tente de novo", "no saved progress was found on this PC; open the game once and try again", "no se encontró progreso guardado en este PC; abre el juego una vez e inténtalo de nuevo"},
	{"não achei progresso salvo neste PC; abra o jogo uma vez e tente de novo", "no saved progress was found on this PC; open the game once and try again", "no se encontró progreso guardado en este PC; abre el juego una vez e inténtalo de nuevo"},
	{"esta conta da Steam ainda não tem progresso salvo no jogo; abra o jogo uma vez e tente de novo", "this Steam account has no saved progress in the game yet; open the game once and try again", "esta cuenta de Steam todavía no tiene progreso guardado en el juego; abre el juego una vez e inténtalo de nuevo"},
	{"há mais de uma conta da Steam com progresso neste PC; abra a Steam na conta certa e tente de novo", "more than one Steam account has progress on this PC; open Steam on the right account and try again", "hay más de una cuenta de Steam con progreso en este PC; abre Steam en la cuenta correcta e inténtalo de nuevo"},
	{"o save não está no formato que eu conheço, então não mexi nele", "the save is not in a format I know, so it was left alone", "el guardado no tiene un formato que conozca, así que no se tocó"},
	{"o save é de outra conta da Steam", "the save belongs to another Steam account", "el guardado es de otra cuenta de Steam"},
	{"o arquivo gravado não confere: ", "the written file does not match: ", "el archivo escrito no coincide: "},
	{"O Windows não deixou abrir a janela de pastas.", "Windows did not let the folder window open.", "Windows no dejó abrir la ventana de carpetas."},
	{"Não consegui ler o caminho dessa pasta.", "I could not read the path of that folder.", "No se pudo leer la ruta de esa carpeta."},
	{"há mais de um progresso salvo dentro da pasta do jogo, e não sei qual é o seu", "there is more than one saved progress in the game folder, and it is not clear which is yours", "hay más de un progreso guardado en la carpeta del juego y no se sabe cuál es el tuyo"},
	{"Conta no máximo. O seu progresso de antes está guardado. No jogo, abra o Passe de Batalha para receber as recompensas.", "The account is maxed out. Your earlier progress is kept. In the game, open the Battle Pass to get the rewards.", "La cuenta está al máximo. Tu progreso anterior está guardado. En el juego, abre el Pase de Batalla para recibir las recompensas."},
	{"Os itens do save foram liberados.", "The items in the save were unlocked.", "Se desbloquearon los artículos del guardado."},
	{"O Passe Premium e os pacotes não foram liberados agora: ", "The Premium Pass and the packs were not unlocked now: ", "El Pase Premium y los paquetes no se desbloquearon ahora: "},
	{"Não achei o Passe Premium e os pacotes dentro dos arquivos do jogo", "The Premium Pass and the packs were not found inside the game files", "No se encontraron el Pase Premium y los paquetes dentro de los archivos del juego"},
	{"O jogo está abrindo.", "The game is opening.", "El juego se está abriendo."},
	{"Essa pessoa não está no seu servidor", "That person is not on your server", "Esa persona no está en tu servidor"},
	{"Os itens da loja não foram liberados, porque o save está em um formato que eu não conheço; compre com os pontos.", "The shop items were not unlocked, because the save is in an unknown format; buy them with the points.", "Los artículos de la tienda no se desbloquearon, porque el guardado tiene un formato desconocido; cómpralos con los puntos."},
	{"A conquista do nível 10 do Passe também foi liberada.", "The achievement for Battle Pass level 10 was unlocked too.", "También se desbloqueó el logro del nivel 10 del Pase."},
	{"A conquista do nível 10 do Passe não saiu agora: ", "The achievement for Battle Pass level 10 could not be unlocked now: ", "El logro del nivel 10 del Pase no se pudo desbloquear ahora: "},
	{". Tente em Opções, Conquistas.", ". Try in Options, Achievements.", ". Inténtalo en Opciones, Logros."},
	{"a lista de conquistas deste PC não está em um formato que eu conheço, então não mexi nela", "the achievement list on this PC is in an unknown format, so it was left alone", "la lista de logros de este PC tiene un formato desconocido, así que no se tocó"},
	{"não achei a parte da Steam na pasta do jogo", "the Steam part was not found in the game folder", "no se encontró la parte de Steam en la carpeta del juego"},
	{"a versão do jogo na Steam mudou, e não sei falar com ela", "the game's version on Steam changed and cannot be talked to", "la versión del juego en Steam cambió y no se puede hablar con ella"},
	{"abra a Steam e entre na sua conta primeiro", "open Steam and sign in first", "abre Steam e inicia sesión primero"},
	{"a Steam não mandou as suas conquistas; veja se ela está conectada e se o jogo é desta conta", "Steam did not send your achievements; check that it is online and that the game belongs to this account", "Steam no envió tus logros; comprueba que esté conectado y que el juego sea de esta cuenta"},
	{"a Steam não aceitou a mudança", "Steam did not accept the change", "Steam no aceptó el cambio"},
	{"a Steam não respondeu", "Steam did not answer", "Steam no respondió"},
	{"Pronto, o seu progresso de antes voltou.", "Done, your earlier progress is back.", "Listo, tu progreso anterior volvió."},
	{" Pontos completos.", " Points topped up.", " Puntos completos."},
	{" Não consegui completar os seus pontos: ", " Your points could not be topped up: ", " No se pudieron completar tus puntos: "},

	// the test
	{"Não está na pasta escolhida. Escolha a pasta de novo em Origem do jogo.", "It is not in the chosen folder. Choose the folder again in Game source.", "No está en la carpeta elegida. Elige la carpeta de nuevo en Origen del juego."},
	{"Encontrado na pasta escolhida por você. A versão não é conferida.", "Found in the folder you chose. The version is not checked.", "Encontrado en la carpeta que elegiste. La versión no se comprueba."},
	{"Endereço do servidor", "Server address", "Dirección del servidor"},
	{"O jogo vai abrir no servidor deste PC.", "The game will open on this PC's server.", "El juego se abrirá en el servidor de este PC."},
	{"Visual do RE:NASCIDO", "RE:NASCIDO look", "Aspecto de RE:NASCIDO"},
	{"Instalado no jogo.", "Installed in the game.", "Instalado en el juego."},
	{"Não foi encontrada neste PC. Instale a Steam e entre na sua conta.", "Not found on this PC. Install Steam and sign in.", "No se encontró en este PC. Instala Steam e inicia sesión."},
	{"Instalada e aberta.", "Installed and open.", "Instalada y abierta."},
	{"Instalada. Está fechada agora, e abre sozinha quando você clicar em jogar.", "Installed. It is closed now and opens by itself when you play.", "Instalada. Está cerrada ahora y se abre sola cuando juegues."},
	{"O Resident Evil Re:Verse não está instalado na Steam deste PC.", "Resident Evil Re:Verse is not installed in Steam on this PC.", "Resident Evil Re:Verse no está instalado en Steam en este PC."},
	{"Instalado, mas a Steam ainda está baixando ou atualizando. Espere terminar.", "Installed, but Steam is still downloading or updating it. Wait for it to finish.", "Instalado, pero Steam todavía lo está descargando o actualizando. Espera a que termine."},
	{"Instalado, em uma versão que ainda não testamos (", "Installed, in a version we have not tested (", "Instalado, en una versión que aún no probamos ("},
	{"). A testada é a ", "). The tested one is ", "). La probada es la "},
	{"Instalado pela Steam, na versão testada.", "Installed through Steam, in the tested version.", "Instalado por Steam, en la versión probada."},
	{"A Steam ainda aponta o jogo para outro host (", "Steam still points the game at another host (", "Steam todavía dirige el juego a otro host ("},
	{"Ligado e respondendo.", "Running and answering.", "Encendido y respondiendo."},
	{"Ligou, respondeu e foi desligado de novo. Está pronto.", "It started, answered and was stopped again. It is ready.", "Se encendió, respondió y se apagó de nuevo. Está listo."},
	{"Está ligado, mas não respondeu. Feche o RE:NASCIDO, abra de novo e repita o teste.", "It is running, but did not answer. Close RE:NASCIDO, open it again and repeat the test.", "Está encendido, pero no respondió. Cierra RE:NASCIDO, ábrelo de nuevo y repite la prueba."},
	{"Aberto para os amigos", "Open to friends", "Abierto para los amigos"},
	{"Firewall do Windows", "Windows Firewall", "Firewall de Windows"},
	{"Está desligado ou liberado em alguma rede. O modo amigos só abre com ele ligado.", "It is off or open on some network. Playing with friends only works with it on.", "Está apagado o abierto en alguna red. El modo amigos solo se abre con él encendido."},
	{"Painel no jogo", "In-game panel", "Panel en el juego"},
	{" abre o RE:NASCIDO por cima do jogo.", " opens RE:NASCIDO over the game.", " abre RE:NASCIDO sobre el juego."},
	{"Desligado por você em Opções, Sistema.", "Turned off by you in Options, System.", "Apagado por ti en Opciones, Sistema."},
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
var whole = map[string][3]string{"Rede": {"", "Network", "Red"}, "Jogo": {"", "Game", "Juego"}, "Servidor": {"", "Server", "Servidor"}, "Ligado.": {"", "On.", "Encendido."}}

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
