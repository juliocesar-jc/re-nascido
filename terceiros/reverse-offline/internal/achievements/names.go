package achievements

// names are the titles and what each one asks for, in Portuguese, English and Spanish.
var names = map[string][3]Text{
	"1": {{"Sobreviventes de Raccoon City", "Termine em 1º uma vez com cada um: Chris, Jill, Leon, Claire, Ada e Hunk."},
		{"Raccoon City Survival Squad", "Finish first once with each: Chris, Jill, Leon, Claire, Ada and Hunk."},
		{"Supervivientes de Raccoon City", "Termina en 1.º una vez con cada uno: Chris, Jill, Leon, Claire, Ada y Hunk."}},
	"2": {{"Abate M-m-monstruoso", "Faça uma sequência de 5 abates."},
		{"Mmmonster Kill", "Get a streak of 5 kills."},
		{"Matanza monstruosa", "Consigue una racha de 5 bajas."}},
	"3": {{"Acaba com Eles", "Faça 10 abates em uma só partida."},
		{"Knock 'em Dead", "Get 10 kills in one match."},
		{"Acaba con ellos", "Consigue 10 bajas en una sola partida."}},
	"4": {{"Você Vai se Arrepender Disso", "Vingue-se como criatura duas vezes em uma partida."},
		{"You're Gonna Regret That", "Take revenge as a creature twice in one match."},
		{"Te vas a arrepentir", "Véngate como criatura dos veces en una partida."}},
	"5": {{"Eu Gosto É das Criaturas", "Morra como humano 5 vezes em uma partida."},
		{"I Only Like the Creatures", "Die as a human 5 times in one match."},
		{"A mí me gustan las criaturas", "Muere como humano 5 veces en una partida."}},
	"6": {{"Desafiante em Ascensão", "Chegue ao nível 10 no Passe de Batalha."},
		{"A Rising Challenger", "Reach level 10 of the Battle Pass."},
		{"Aspirante en ascenso", "Llega al nivel 10 del Pase de Batalla."}},
	"7": {{"Grandes Esperanças", "Conclua o tutorial."},
		{"High Hopes for This One", "Finish the tutorial."},
		{"Grandes esperanzas", "Completa el tutorial."}},
	"8": {{"Já Virou Veterano", "Chegue a 1.300 de MMR."},
		{"Newbie No More", "Reach an MMR of 1,300."},
		{"Ya eres veterano", "Llega a 1300 de MMR."}},
	"9": {{"Oficial em Treinamento", "Termine entre os 3 primeiros no R.P.D."},
		{"Officer in Training", "Finish in the top 3 at the R.P.D."},
		{"Agente en prácticas", "Termina entre los 3 primeros en el R.P.D."}},
	"10": {{"Jacaré de Esgoto Honorário", "Termine entre os 3 primeiros na Casa dos Baker."},
		{"Mold Buster", "Finish in the top 3 at the Baker House."},
		{"Caimán de alcantarilla honorario", "Termina entre los 3 primeros en la casa de los Baker."}},
	"11": {{"Finalizando o Serviço", "Derrote um jogador com o golpe final de uma criatura."},
		{"Finishing the Job", "Defeat a player with a creature's finishing move."},
		{"Rematando el trabajo", "Derrota a un jugador con el golpe final de una criatura."}},
	"12": {{"Hehehe, Obrigado!", "Gaste 10.000 PR."},
		{"Hee-Hee-Hee Thank You!", "Spend 10,000 RP."},
		{"¡Je, je, je, gracias!", "Gasta 10 000 PR."}},
}

// Name is what an achievement is called in a language: "pt", "en" or "es".
func Name(id, lang string) Text { return names[id][map[string]int{"en": 1, "es": 2}[lang]] }

// Names is the same for all of them.
func Names(lang string) func(string) Text { return func(id string) Text { return Name(id, lang) } }
