// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package schedule

import (
	"context"
	"strings"

	"github.com/google/uuid"
)

// msgs are the texts of report and alert messages in one language. Messages
// are written in the recipient's language: their saved interface language,
// else the instance default, else English. Regional variants (nl-BE, fr-BE,
// de-BE) use their parent's texts.
type msgs struct {
	reportSubject   string // %s report name
	notice          string // %s report name; no data
	reportRan       string // %s report name
	attachedAs      string // " It is attached as a %s."
	tooLarge        string
	rows            string // %d rows
	truncated       string
	fileFailed      string
	fileTooLarge    string
	fileCSV         string
	fileXLSX        string
	filePDF         string
	alertFiring     string // subject, %s alert name
	alertFiringText string // %s name, %s description
	alertNoData     string
	alertNoDataText string // %s name
	alertOK         string
	alertOKText     string // %s name, %s previous state
	alertValue      string // %s value
	cond            condMsgs
}

var allMsgs = map[string]msgs{
	"en": {
		reportSubject: "Report: %s", notice: "The scheduled report \"%s\" ran. This message contains no data; open the report in Kpivia to view it.",
		reportRan: "The report \"%s\" ran.", attachedAs: " It is attached as a %s.", tooLarge: " The file is too large to attach; open the report in Kpivia.",
		rows: "%d rows.", truncated: " The result was truncated at the row limit.", fileFailed: " The file could not be created.", fileTooLarge: " The file is too large to attach; open the report in Kpivia.",
		fileCSV: "CSV file", fileXLSX: "Excel file", filePDF: "PDF",
		alertFiring: "Alert firing: %s", alertFiringText: "%s is firing: %s.", alertNoData: "Alert has no data: %s", alertNoDataText: "%s: the question returned no data to evaluate.",
		alertOK: "Alert recovered: %s", alertOKText: "%s is back to normal (was %s).", alertValue: " Value: %s.",
	},
	"sv": {
		reportSubject: "Rapport: %s", notice: "Den schemalagda rapporten \"%s\" har körts. Det här meddelandet innehåller ingen data; öppna rapporten i Kpivia för att se den.",
		reportRan: "Rapporten \"%s\" har körts.", attachedAs: " Den bifogas som %s.", tooLarge: " Filen är för stor för att bifogas; öppna rapporten i Kpivia.",
		rows: "%d rader.", truncated: " Resultatet kortades vid radgränsen.", fileFailed: " Filen kunde inte skapas.", fileTooLarge: " Filen är för stor för att bifogas; öppna rapporten i Kpivia.",
		fileCSV: "CSV-fil", fileXLSX: "Excel-fil", filePDF: "PDF",
		alertFiring: "Larm utlöst: %s", alertFiringText: "%s har utlösts: %s.", alertNoData: "Larmet saknar data: %s", alertNoDataText: "%s: frågan gav ingen data att utvärdera.",
		alertOK: "Larm normaliserat: %s", alertOKText: "%s är tillbaka till det normala (var %s).", alertValue: " Värde: %s.",
	},
	"de": {
		reportSubject: "Bericht: %s", notice: "Der geplante Bericht \"%s\" wurde ausgeführt. Diese Nachricht enthält keine Daten; öffnen Sie den Bericht in Kpivia, um ihn anzusehen.",
		reportRan: "Der Bericht \"%s\" wurde ausgeführt.", attachedAs: " Er ist als %s angehängt.", tooLarge: " Die Datei ist zu groß für den Anhang; öffnen Sie den Bericht in Kpivia.",
		rows: "%d Zeilen.", truncated: " Das Ergebnis wurde am Zeilenlimit abgeschnitten.", fileFailed: " Die Datei konnte nicht erstellt werden.", fileTooLarge: " Die Datei ist zu groß für den Anhang; öffnen Sie den Bericht in Kpivia.",
		fileCSV: "CSV-Datei", fileXLSX: "Excel-Datei", filePDF: "PDF",
		alertFiring: "Warnung ausgelöst: %s", alertFiringText: "%s wurde ausgelöst: %s.", alertNoData: "Warnung ohne Daten: %s", alertNoDataText: "%s: Die Abfrage lieferte keine Daten zur Auswertung.",
		alertOK: "Warnung behoben: %s", alertOKText: "%s ist wieder normal (war %s).", alertValue: " Wert: %s.",
	},
	"fr": {
		reportSubject: "Rapport : %s", notice: "Le rapport planifié « %s » s’est exécuté. Ce message ne contient aucune donnée ; ouvrez le rapport dans Kpivia pour le consulter.",
		reportRan: "Le rapport « %s » s’est exécuté.", attachedAs: " Il est joint au format %s.", tooLarge: " Le fichier est trop volumineux pour être joint ; ouvrez le rapport dans Kpivia.",
		rows: "%d lignes.", truncated: " Le résultat a été tronqué à la limite de lignes.", fileFailed: " Le fichier n’a pas pu être créé.", fileTooLarge: " Le fichier est trop volumineux pour être joint ; ouvrez le rapport dans Kpivia.",
		fileCSV: "fichier CSV", fileXLSX: "fichier Excel", filePDF: "PDF",
		alertFiring: "Alerte déclenchée : %s", alertFiringText: "%s est déclenchée : %s.", alertNoData: "Alerte sans données : %s", alertNoDataText: "%s : la question n’a renvoyé aucune donnée à évaluer.",
		alertOK: "Alerte résolue : %s", alertOKText: "%s est revenue à la normale (état précédent : %s).", alertValue: " Valeur : %s.",
	},
	"nl": {
		reportSubject: "Rapport: %s", notice: "Het geplande rapport \"%s\" is uitgevoerd. Dit bericht bevat geen gegevens; open het rapport in Kpivia om het te bekijken.",
		reportRan: "Het rapport \"%s\" is uitgevoerd.", attachedAs: " Het is bijgevoegd als %s.", tooLarge: " Het bestand is te groot om bij te voegen; open het rapport in Kpivia.",
		rows: "%d rijen.", truncated: " Het resultaat is afgekapt bij de rijlimiet.", fileFailed: " Het bestand kon niet worden gemaakt.", fileTooLarge: " Het bestand is te groot om bij te voegen; open het rapport in Kpivia.",
		fileCSV: "CSV-bestand", fileXLSX: "Excel-bestand", filePDF: "PDF",
		alertFiring: "Waarschuwing actief: %s", alertFiringText: "%s is actief: %s.", alertNoData: "Waarschuwing zonder gegevens: %s", alertNoDataText: "%s: de vraag leverde geen gegevens op om te beoordelen.",
		alertOK: "Waarschuwing hersteld: %s", alertOKText: "%s is weer normaal (was %s).", alertValue: " Waarde: %s.",
	},
}

func baseLang(tag string) (string, bool) {
	base, _, _ := strings.Cut(tag, "-")
	base = strings.ToLower(base)
	_, ok := allMsgs[base]
	return base, ok
}

// msgsFor picks the texts for a person's saved language, else the instance
// default, else English.
func (s *Service) msgsFor(saved string) msgs {
	if l, ok := baseLang(saved); ok && saved != "" {
		return allMsgs[l]
	}
	if l, ok := baseLang(s.deps.DefaultLanguage); ok && s.deps.DefaultLanguage != "" {
		return allMsgs[l]
	}
	return allMsgs["en"]
}

// msgsForRecipient looks up a recipient's saved language (a person by id or
// by address); other recipients get the instance default.
func (s *Service) msgsForRecipient(ctx context.Context, userID *uuid.UUID, email *string) msgs {
	saved := ""
	switch {
	case userID != nil:
		if u, err := s.deps.Directory.User(ctx, *userID); err == nil {
			saved = u.Language
		}
	case email != nil:
		if u, ok, err := s.deps.Directory.UserByEmail(ctx, *email); err == nil && ok {
			saved = u.Language
		}
	}
	return s.msgsFor(saved)
}
