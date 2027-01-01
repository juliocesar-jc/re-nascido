package panel

import (
	"strings"
	"sync"
)

// NoRegion is the choice of not saying where the server is.
const NoRegion = "none"

// HomeRegion is the part of the world of this PC, one of listing.Regions, or "" if it cannot be told. It comes from the
// country chosen in the settings of Windows: nothing is asked of the internet, and only the continent is ever shown.
var HomeRegion = sync.OnceValue(func() string { return regionOf(country()) })

// countries of each region, by the two letters of ISO 3166.
var countries = map[string]string{
	"sa": "AR BO BR CL CO EC FK GF GY PE PY SR UY VE",
	"na": "AG AI AW BB BL BM BQ BS BZ CA CR CU CW DM DO GD GL GP GT HN HT JM KN KY LC MF MQ MS MX NI PA PM PR SV SX TC TT US VC VG VI",
	"eu": "AD AL AT AX BA BE BG BY CH CY CZ DE DK EE ES FI FO FR GB GG GI GR HR HU IE IM IS IT JE LI LT LU LV MC MD ME MK MT NL NO PL PT RO RS RU SE SI SJ SK SM UA VA XK",
	"af": "AO BF BI BJ BW CD CF CG CI CM CV DJ DZ EG EH ER ET GA GH GM GN GQ GW KE KM LR LS LY MA MG ML MR MU MW MZ NA NE NG RE RW SC SD SH SL SN SO SS ST SZ TD TG TN TZ UG YT ZA ZM ZW",
	"as": "AE AF AM AZ BD BH BN BT CC CN CX GE HK ID IL IN IQ IR JO JP KG KH KP KR KW KZ LA LB LK MM MN MO MV MY NP OM PH PK PS QA SA SG SY TH TJ TL TM TR TW UZ VN YE",
	"oc": "AS AU CK FJ FM GU KI MH MP NC NF NR NU NZ PF PG PN PW SB TK TO TV UM VU WF WS",
}

func regionOf(country string) string {
	if len(country) == 2 && !strings.Contains(country, " ") {
		for r, l := range countries {
			if strings.Contains(l, strings.ToUpper(country)) {
				return r
			}
		}
	}
	return ""
}
