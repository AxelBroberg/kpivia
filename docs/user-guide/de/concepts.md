# Wichtige Begriffe

Einige Wörter kommen in Kpivia immer wieder vor. Diese Seite erklärt sie in der Reihenfolge, in der Sie ihnen begegnen.

## Datenquelle

Eine **Datenquelle** ist eine Datenbank oder eine Menge von Dateien, die Kpivia lesen kann, zum Beispiel die PostgreSQL-Datenbank Ihres Unternehmens oder eine hochgeladene Tabelle. Kpivia liest nur daraus und verändert Ihre Daten nie. Datenquellen werden von Personen mit der passenden Berechtigung hinzugefügt, meist von der Administration. Alle anderen sehen nur, was sie sehen dürfen.

## Modell

Ein **Modell** beschreibt eine Tabelle in der Sprache des Geschäfts. Es legt fest, nach welchen Spalten Sie **gruppieren** können (zum Beispiel Land, Bestelldatum oder Vertriebskanal) und welche Zahlen Sie **aufsummieren** können (zum Beispiel Umsatz oder Anzahl der Bestellungen). Weil ein Modell nur einmal definiert wird, bedeutet „Umsatz“ in jedem Diagramm, Dashboard und jeder Warnung dasselbe.

Sie wählen im Query Builder aus den Feldern des Modells. Gibt es noch keine Modelle, bitten Sie eine Kollegin oder einen Kollegen mit der Editor-Rolle, eines anzulegen, oder nutzen Sie in der Zwischenzeit den SQL-Editor.

## Frage

Eine **Frage** ist eine gespeicherte Abfrage mit ihren Diagrammeinstellungen: „Umsatz nach Monat“, „Bestellungen nach Vertriebskanal“. Sie speichert, wie die Antwort ermittelt wird, nicht die Antwort selbst; deshalb ist sie beim Öffnen immer aktuell. Fragen stellen Sie im **Query Builder** (Klicken und Auswählen) oder im **SQL-Editor** (für Personen, die SQL schreiben).

## Sammlung

Eine **Sammlung** ist ein Ordner für Fragen und Dashboards. Sammlungen steuern außerdem, wer ihre Inhalte sehen darf. Eine Frage, die ohne Sammlung gespeichert wird, ist nur für Sie (und die Administration) sichtbar, bis Sie sie in eine Sammlung verschieben.

## Dashboard

Ein **Dashboard** ordnet mehrere Fragen mit gemeinsamen Filtern auf einer Seite an, damit ein Team die Zahlen, die ihm wichtig sind, gemeinsam sehen kann.

## Wo was zu finden ist

| Wo | Was Sie dort tun |
| --- | --- |
| **Start** | Die drei Schritte für den Einstieg sehen. |
| **Dokumente** | Fragen mit dem Query Builder oder dem SQL-Editor stellen und die Ergebnisse zu Tabellen, Diagrammen und Kennzahlen formen. |
| **Dashboards** | Dashboards öffnen und erstellen. |
| **Sammlungen** | Gespeicherte Fragen und Dashboards finden. |
| **Zeitpläne** | Berichte und Warnungen, die an Sie gesendet werden. |
| **Datenquellen** | Sehen und hinzufügen, was Kpivia abfragen kann. |
| **Modelle** | Felder und Metriken für den Query Builder definieren. |
