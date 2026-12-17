// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package schedule

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/AxelBroberg/kpivia/internal/insight"
)

// condMsgs word an alert's condition ("sum of revenue is 5 (> 3)") and the
// anomaly detector's explanation in the recipient's language.
type condMsgs struct {
	decimalComma bool
	weekdays     [7]string // Sunday first, like time.Weekday
	aggregates   map[string]string
	directions   map[string]string

	unusual      string // column, explanation
	threshold    string // aggregate, column, value, op, limit
	change       string // aggregate, column, value, direction, percent
	conditionMet string

	annotated           string // number, label
	notEnough           string // have, need
	notEnoughComparable string
	judged              string // score, above/below, norm, value, expected
	above, below        string
	normRecent          string
	normDay             string // weekday
	normHour            string // hour, two digits
	pastLimit           string
	withinLimit         string
	inARow              string // periods
}

var condTexts = map[string]condMsgs{
	"en": {
		weekdays:   [7]string{"Sunday", "Monday", "Tuesday", "Wednesday", "Thursday", "Friday", "Saturday"},
		aggregates: map[string]string{"first": "first", "sum": "sum", "min": "min", "max": "max", "avg": "avg", "count": "count"},
		directions: map[string]string{"increase": "increase", "decrease": "decrease", "any": "any"},
		unusual:    "%s is unusual: %s", threshold: "%s of %s is %s (%s %s)", change: "%s of %s is %s, a %s of at least %s%% since the last check", conditionMet: "condition met",
		annotated: "%s is explained by the annotation %q.", notEnough: "Not enough history yet: %d points, %d needed.", notEnoughComparable: "Not enough history yet: %d comparable points, %d needed.",
		judged: "%s standard deviations %s the %s (value %s, expected about %s)", above: "above", below: "below", normRecent: "recent norm", normDay: "%s norm", normHour: "%s:00 norm",
		pastLimit: ", past the %s limit", withinLimit: ", within the %s limit", inARow: " for %d periods in a row",
	},
	"sv": {
		decimalComma: true,
		weekdays:     [7]string{"söndags", "måndags", "tisdags", "onsdags", "torsdags", "fredags", "lördags"},
		aggregates:   map[string]string{"first": "första värdet", "sum": "summan", "min": "minsta värdet", "max": "största värdet", "avg": "genomsnittet", "count": "antalet"},
		directions:   map[string]string{"increase": "ökning", "decrease": "minskning", "any": "förändring"},
		unusual:      "%s är ovanligt: %s", threshold: "%s av %s är %s (%s %s)", change: "%s av %s är %s, en %s på minst %s %% sedan senaste kontrollen", conditionMet: "villkoret är uppfyllt",
		annotated: "%s förklaras av anteckningen %q.", notEnough: "Ännu för lite historik: %d punkter, %d krävs.", notEnoughComparable: "Ännu för lite historik: %d jämförbara punkter, %d krävs.",
		judged: "%s standardavvikelser %s %s (värde %s, väntat cirka %s)", above: "över", below: "under", normRecent: "den senaste normen", normDay: "normen för %s", normHour: "normen kl. %s:00",
		pastLimit: ", utanför gränsen %s", withinLimit: ", inom gränsen %s", inARow: " under %d perioder i rad",
	},
	"de": {
		decimalComma: true,
		weekdays:     [7]string{"Sonntags", "Montags", "Dienstags", "Mittwochs", "Donnerstags", "Freitags", "Samstags"},
		aggregates:   map[string]string{"first": "Erster Wert", "sum": "Summe", "min": "Minimum", "max": "Maximum", "avg": "Durchschnitt", "count": "Anzahl"},
		directions:   map[string]string{"increase": "Anstieg", "decrease": "Rückgang", "any": "Änderung"},
		unusual:      "%s ist ungewöhnlich: %s", threshold: "%s von %s ist %s (%s %s)", change: "%s von %s ist %s, ein %s von mindestens %s %% seit der letzten Prüfung", conditionMet: "Bedingung erfüllt",
		annotated: "%s wird durch die Anmerkung %q erklärt.", notEnough: "Noch zu wenig Verlauf: %d Punkte, %d nötig.", notEnoughComparable: "Noch zu wenig Verlauf: %d vergleichbare Punkte, %d nötig.",
		judged: "%s Standardabweichungen %s %s (Wert %s, erwartet etwa %s)", above: "über", below: "unter", normRecent: "dem jüngsten Normalwert", normDay: "dem Normalwert für %s", normHour: "dem Normalwert um %s:00 Uhr",
		pastLimit: ", jenseits der Grenze %s", withinLimit: ", innerhalb der Grenze %s", inARow: " über %d Zeiträume in Folge",
	},
	"fr": {
		decimalComma: true,
		weekdays:     [7]string{"dimanche", "lundi", "mardi", "mercredi", "jeudi", "vendredi", "samedi"},
		aggregates:   map[string]string{"first": "première valeur", "sum": "somme", "min": "minimum", "max": "maximum", "avg": "moyenne", "count": "nombre"},
		directions:   map[string]string{"increase": "hausse", "decrease": "baisse", "any": "variation"},
		unusual:      "%s est inhabituel : %s", threshold: "%s de %s est %s (%s %s)", change: "%s de %s est %s, une %s d’au moins %s %% depuis la dernière vérification", conditionMet: "condition remplie",
		annotated: "%s s’explique par l’annotation %q.", notEnough: "Pas encore assez d’historique : %d points, %d nécessaires.", notEnoughComparable: "Pas encore assez d’historique : %d points comparables, %d nécessaires.",
		judged: "%s écarts types %s %s (valeur %s, attendu environ %s)", above: "au-dessus de", below: "en dessous de", normRecent: "la norme récente", normDay: "la norme du %s", normHour: "la norme de %s h",
		pastLimit: ", au-delà de la limite de %s", withinLimit: ", dans la limite de %s", inARow: " pendant %d périodes de suite",
	},
	"nl": {
		decimalComma: true,
		weekdays:     [7]string{"zondag", "maandag", "dinsdag", "woensdag", "donderdag", "vrijdag", "zaterdag"},
		aggregates:   map[string]string{"first": "eerste waarde", "sum": "som", "min": "minimum", "max": "maximum", "avg": "gemiddelde", "count": "aantal"},
		directions:   map[string]string{"increase": "stijging", "decrease": "daling", "any": "verandering"},
		unusual:      "%s is ongewoon: %s", threshold: "%s van %s is %s (%s %s)", change: "%s van %s is %s, een %s van ten minste %s %% sinds de laatste controle", conditionMet: "voorwaarde voldaan",
		annotated: "%s wordt verklaard door de aantekening %q.", notEnough: "Nog te weinig geschiedenis: %d punten, %d nodig.", notEnoughComparable: "Nog te weinig geschiedenis: %d vergelijkbare punten, %d nodig.",
		judged: "%s standaarddeviaties %s %s (waarde %s, verwacht ongeveer %s)", above: "boven", below: "onder", normRecent: "de recente norm", normDay: "de norm voor %s", normHour: "de norm van %s:00 uur",
		pastLimit: ", voorbij de grens van %s", withinLimit: ", binnen de grens van %s", inARow: " gedurende %d perioden op rij",
	},
}

func init() {
	for lang, c := range condTexts {
		m := allMsgs[lang]
		m.cond = c
		allMsgs[lang] = m
	}
}

func (m msgs) num(s string) string {
	if m.cond.decimalComma {
		return strings.Replace(s, ".", ",", 1)
	}
	return s
}

func (m msgs) aggregate(a string) string {
	if w, ok := m.cond.aggregates[a]; ok {
		return w
	}
	return a
}

func (m msgs) direction(d string) string {
	if w, ok := m.cond.directions[d]; ok {
		return w
	}
	return d
}

// explainVerdict words an anomaly verdict in the message language. In
// English it equals insight's own Explanation.
func (m msgs) explainVerdict(v insight.Verdict) string {
	c := m.cond
	switch {
	case v.Suppressed != "":
		return fmt.Sprintf(c.annotated, m.num(insight.FormatNumber(v.Latest.V)), v.Suppressed)
	case v.Learning && v.Comparable:
		return fmt.Sprintf(c.notEnoughComparable, v.HavePoints, v.NeedPoints)
	case v.Learning:
		return fmt.Sprintf(c.notEnough, v.HavePoints, v.NeedPoints)
	}
	dir := c.above
	if v.Score < 0 {
		dir = c.below
	}
	norm := c.normRecent
	switch v.Season {
	case insight.SeasonDayOfWeek:
		norm = fmt.Sprintf(c.normDay, c.weekdays[v.Latest.T.UTC().Weekday()])
	case insight.SeasonHourOfDay:
		norm = fmt.Sprintf(c.normHour, fmt.Sprintf("%02d", v.Latest.T.UTC().Hour()))
	}
	thr := m.num(strconv.FormatFloat(v.Threshold, 'f', -1, 64))
	s := fmt.Sprintf(c.judged, m.num(strconv.FormatFloat(math.Abs(v.Score), 'f', 1, 64)), dir, norm,
		m.num(insight.FormatNumber(v.Latest.V)), m.num(insight.FormatNumber(v.Expected)))
	if v.Anomalous {
		s += fmt.Sprintf(c.pastLimit, thr)
		if v.Consecutive > 1 {
			s += fmt.Sprintf(c.inARow, v.Consecutive)
		}
	} else {
		s += fmt.Sprintf(c.withinLimit, thr)
	}
	return s + "."
}
