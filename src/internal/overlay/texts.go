package overlay

import "fmt"

// texts are what the overlay says, by the Portuguese one: in English and in Spanish. The menus of the game have the
// names the game gives them in each language.
var texts = map[string][2]string{
	"%s fecha":           {"%s closes", "%s cierra"},
	"ainda não entrou":   {"not here yet", "aún no entró"},
	"com o jogo aberto":  {"with the game open", "con el juego abierto"},
	"procurando partida": {"searching for a match", "buscando partida"},
	"na sala":            {"in the room", "en la sala"},
	"na partida":         {"in the match", "en la partida"},
	"sem resposta":       {"no answer", "sin respuesta"},
	"saiu do jogo":       {"left the game", "salió del juego"},
	"a conexão caiu":     {"connection dropped", "se cayó la conexión"},
	"Aleatório":          {"Random", "Aleatorio"},
	"Delegacia":          {"Police station", "Comisaría"},
	"Casa dos Baker":     {"Baker House", "Casa Baker"},
	"Vilarejo":           {"Village", "Aldea"},
	"Tutorial":           {"Tutorial", "Tutorial"},
	"Área de treino":     {"Training area", "Área de entrenamiento"},
	"Outro":              {"Other", "Otro"},
	"Bots":               {"Bots", "Bots"},
	"Dificuldade":        {"Difficulty", "Dificultad"},
	"Fácil":              {"Easy", "Fácil"},
	"Médio":              {"Medium", "Medio"},
	"Difícil":            {"Hard", "Difícil"},
	"Pesadelo":           {"Nightmare", "Pesadilla"},
	"Personalizada":      {"Custom", "Personalizada"},
	"Já está valendo. Os ajustes dela ficam no launcher.": {"It is already on. Its settings are in the launcher.", "Ya está activa. Sus ajustes están en el launcher."},
	"Dificuldade trocada. Já está valendo.":               {"Difficulty changed. It is already on.", "Dificultad cambiada. Ya está activa."},
	"Mapa":                  {"Map", "Mapa"},
	"Duração":               {"Duration", "Duración"},
	"Aceitar %s":            {"Accept %s", "Aceptar a %s"},
	"Recusar %s":            {"Refuse %s", "Rechazar a %s"},
	"Voltar ao jogo":        {"Back to the game", "Volver al juego"},
	"Copiar senha da sala":  {"Copy room password", "Copiar contraseña de la sala"},
	"Aplicar mudanças":      {"Apply changes", "Aplicar cambios"},
	"Fechar para os amigos": {"Close for friends", "Cerrar para los amigos"},
	"Completar Partida Padrão com bots: ligado":                {"Fill Standard Match with bots: on", "Bots en Partida para clasificación: activado"},
	"Completar Partida Padrão com bots: desligado":             {"Fill Standard Match with bots: off", "Bots en Partida para clasificación: desactivado"},
	"Bots completam a Partida Padrão, nunca a sala com senha.": {"Bots fill the Standard Match, never a password room.", "Bots solo en Partida para clasificación, nunca con contraseña."},
	"Bots desligados.":                                 {"Bots off.", "Bots desactivados."},
	"Desligar servidor":                                {"Stop server", "Apagar servidor"},
	"Ligar o servidor só neste PC":                     {"Start the server on this PC only", "Encender el servidor solo en este PC"},
	"Abrir o RE:NASCIDO":                               {"Open RE:NASCIDO", "Abrir RE:NASCIDO"},
	"Reinicia o servidor e sai da partida. Confirmar?": {"Restarts the server and leaves the match. Confirm?", "Reinicia el servidor y sale de la partida. ¿Confirmar?"},
	"Encerra a partida de todos. Confirmar?":           {"Ends the match for everyone. Confirm?", "Termina la partida de todos. ¿Confirmar?"},
	"Tira você da partida. Confirmar?":                 {"Takes you out of the match. Confirm?", "Te saca de la partida. ¿Confirmar?"},
	"No servidor de %s":                                {"On %s's server", "En el servidor de %s"},
	"Partida Padrão > Organizar partida. Sem senha.":   {"Standard Match > Start Matchmaking. No password.", "Partida para clasificación > Iniciar matchmaking."},
	"Sala %s":                                               {"Room %s", "Sala %s"},
	"Entrar na Sala: %s digita a senha.":                    {"Join Room: %s types the password.", "Acceder a sala: %s la escribe."},
	"Digitar a senha no jogo":                               {"Type the password in the game", "Escribir la contraseña en el juego"},
	"Senha da sala: %s. Na caixa da senha, aperte %s":       {"Room password: %s. In the password box, press %s", "Contraseña de la sala: %s. En su casilla, pulsa %s"},
	"Não deu para digitar a senha. Digite %s.":              {"The password could not be typed. Type %s.", "No se pudo escribir la contraseña. Escribe %s."},
	"Servidor desligado":                                    {"Server off", "Servidor apagado"},
	"O jogo só conecta com ele ligado.":                     {"The game only connects while it is on.", "El juego solo se conecta con él encendido."},
	"%s quer entrar":                                        {"%s wants to join", "%s quiere entrar"},
	"Você só precisa aceitar uma vez.":                      {"You only need to accept once.", "Solo tienes que aceptar una vez."},
	"%d pessoas querem entrar":                              {"%d people want to join", "%d personas quieren entrar"},
	"Você só precisa aceitar cada uma vez.":                 {"You only need to accept each one once.", "Solo tienes que aceptar a cada una una vez."},
	"%d pessoas. Aqui não entram bots.":                     {"%d people. No bots join here.", "%d personas. Aquí no entran bots."},
	"1 pessoa. Aqui não entram bots: chame um amigo.":       {"1 person. No bots join here: invite a friend.", "1 persona. Aquí no entran bots: invita a un amigo."},
	"Aberto para os amigos":                                 {"Open to friends", "Abierto para los amigos"},
	"%s já está procurando. Só falta você.":                 {"%s is already searching. Join in.", "%s ya está buscando. Solo faltas tú."},
	"Todos: Partida Padrão > Organizar partida. Sem senha.": {"Everyone: Standard Match > Start Matchmaking.", "Todos: Partida para clasificación, Iniciar matchmaking."},
	"Servidor ligado":                                       {"Server running", "Servidor encendido"},
	"No jogo: Partida Padrão > Organizar partida.":          {"In the game: Standard Match > Start Matchmaking.", "Partida para clasificación > Iniciar matchmaking."},
	"O servidor foi desligado":                              {"The server was stopped", "El servidor se apagó"},
	"Senha da sala: %s":                                     {"Room password: %s", "Contraseña de la sala: %s"},
	". %s para aceitar":                                     {". %s to accept", ". %s para aceptar"},
	"%s entrou no jogo":                                     {"%s opened the game", "%s entró al juego"},
	"%s já está procurando partida":                         {"%s is already searching for a match", "%s ya está buscando partida"},
	"%s: na sala":                                           {"%s: in the room", "%s: en la sala"},
	"%s: saiu do jogo":                                      {"%s: left the game", "%s: salió del juego"},
	"%s: a conexão caiu":                                    {"%s: connection dropped", "%s: se cayó la conexión"},
	"%s abre o RE:NASCIDO por cima do jogo":                 {"%s opens RE:NASCIDO over the game", "%s abre RE:NASCIDO sobre el juego"},
	"Segure %s para abrir o RE:NASCIDO":                     {"Hold %s to open RE:NASCIDO", "Mantén %s para abrir RE:NASCIDO"},
	"Conquista desbloqueada":                                {"Achievement unlocked", "Logro desbloqueado"},
	"Direcional e A. B fecha. O jogo não pausa.":            {"D-pad and A. B closes. The game does not pause.", "Cruceta y A. B cierra. El juego no se pausa."},
	"Não deu para copiar. Tente de novo.":                   {"It could not be copied. Try again.", "No se pudo copiar. Inténtalo de nuevo."},
	"Copiado. Cole no chat do pessoal.":                     {"Copied. Paste it in your group chat.", "Copiado. Pégalo en el chat del grupo."},
	"Um momento…":                                           {"One moment…", "Un momento…"},
	"Setas e Enter, ou o mouse. O jogo não pausa.":          {"Arrows and Enter, or the mouse. The game does not pause.", "Flechas y Enter, o el ratón. El juego no se pausa."},
}

// tr says a text in a language, with its blanks filled in.
func tr(lang, text string, args ...any) string {
	if w, ok := texts[text]; ok && lang == "en" {
		text = w[0]
	} else if ok && lang == "es" {
		text = w[1]
	}
	if len(args) == 0 {
		return text
	}
	return fmt.Sprintf(text, args...)
}

// Tr is a text of the overlay in a language ("pt", "en" or "es").
func Tr(lang, text string) string { return tr(lang, text) }
