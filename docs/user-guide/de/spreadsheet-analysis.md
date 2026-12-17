# Daten wie in einer Tabellenkalkulation analysieren

Mit dem **Analyse-Grid** arbeiten Sie mit Abfrageergebnissen so, wie Sie es in einer Tabellenkalkulation tun würden: sortieren, filtern, Formelspalten hinzufügen, nach Gruppen summieren, Werte in Klassen einteilen und pivotieren. Jede Aktion wird zu einem **Schritt** in einer sichtbaren Liste, sodass Sie sehen können, wie die Zahlen entstanden sind, einen Schritt ändern, ausschalten oder rückgängig machen können. Ihre Originaldaten werden nie verändert.

::: tip Was Sie brauchen
- Die Rolle **Analyst** oder höher und mindestens ein [Modell](concepts.md#modell), oder nutzen Sie die eingebauten Beispielbestellungen zum Üben.
- Die Adresse des Grids: Ihre Kpivia-Adresse gefolgt von `/analysis`. In Ihrer Installation kann es auch im Menü oder in der Befehlspalette (**Strg K**) verlinkt sein.
:::

## Die Ausgangsdaten wählen

1. Öffnen Sie das Analyse-Grid. Haken Sie unter **Dimensionen** die Felder an, nach denen Sie aufteilen möchten, zum Beispiel **Land** und **Vertriebskanal**. Haken Sie unter **Metriken** die Zahlen an, zum Beispiel **Umsatz** und **Bestellungen**.
2. Wählen Sie **Im Grid öffnen**.

![Dimensionen und Metriken als Ausgangspunkt wählen](../images/en/18-analysis-start.png)

Das Grid füllt sich mit einer Zeile pro Kombination. Die Spaltennamen zeigen Modell und Feld, etwa `orders.country`. Die Zeile unter dem Grid nennt die Zeilenzahl, und ein langes Ergebnis wird seitenweise angezeigt (**Vorherige Seite**, **Nächste Seite**). Um ohne Datenquelle auszuprobieren, wählen Sie **Beispielbestellungen ausprobieren**. **Daten ändern** führt zurück zur obigen Auswahl.

![Das Grid mit Land, Kanal, Umsatz und Bestellungen](../images/en/19-analysis-grid.png)

Klicken Sie auf eine Zelle oder ziehen Sie über mehrere, um sie auszuwählen; die Zeile unter dem Grid zeigt die Zahl der ausgewählten Zeilen und ihre Summe, und beim Kopieren erhalten Sie die ausgewählten Zeilen zum Einfügen in eine Tabellenkalkulation.

## Mit Schritten arbeiten

Die Schaltflächen über dem Grid fügen Schritte hinzu. Jede öffnet einen kleinen Dialog; wählen Sie **Schritt hinzufügen**, um ihn anzuwenden. Die Liste **Schritte** rechts hält alles fest: Mit den Pfeilen ordnen Sie um, mit dem Kontrollkästchen überspringen Sie einen Schritt, mit dem Stift bearbeiten Sie ihn und mit dem Papierkorb entfernen Sie ihn. **Rückgängig** und **Wiederholen** gehen einen Schritt zurück bzw. vor.

### Filtern

**Filter** behält nur die passenden Zeilen: Wählen Sie eine Spalte, eine Bedingung (*ist größer als*, *ist mindestens*, *ist kleiner als*, *ist höchstens*, *enthält*, *ist leer*, *ist nicht leer* sowie *ist* und *ist nicht*) und einen Wert. Nach einer Gruppierung behält ein Filter nur die Gruppen, die ihn bestehen.

### Gruppieren und summieren

**Gruppieren und summieren** bildet Summen Ihrer Daten pro Gruppe, gewissermaßen der schnelle Verwandte der Pivot-Tabelle.

1. Haken Sie die Spalte(n) für **Gruppieren nach** an, zum Beispiel **orders.country**.
2. Wählen Sie unter **Berechnen**, was gebildet werden soll: Summe, Durchschnitt, Anzahl, Anzahl eindeutiger Werte, Minimum, Maximum oder Median, und von welcher Spalte. **Weitere hinzufügen** ergänzt weitere.
3. Haken Sie **Zeile mit Gesamtsumme hinzufügen** an, wenn Sie unten eine Gesamtsumme möchten.
4. Legen Sie unter **Nur Gruppen behalten, bei denen** einen Schwellenwert fest, zum Beispiel *ist größer als* 36 000, um nur die relevanten Gruppen zu zeigen.

![Umsatz nach Land gruppieren](../images/en/22-group-sum.png)

### In Gruppen einteilen (Klassen und Stufen)

**In Gruppen einteilen** macht aus einer Zahl benannte Klassen, etwa kleine, mittlere und große Bestellungen:

- **An eigenen Schwellenwerten**: Geben Sie Grenzen wie `100, 500` ein und erhalten Sie *unter 100*, *100 bis 500* und *500 und mehr*;
- **Gleiche Breiten**: Klassen gleicher Breite;
- **Gleich große Gruppen (Quantile)**: zum Beispiel Quartile, jedes mit derselben Zeilenzahl;
- **Eigene Stufen (IF-Stil)**: Schreiben Sie jede Bedingung selbst (`[Revenue] >= 1000`) und geben Sie ihr eine Bezeichnung; die erste passende Stufe gewinnt.

Sie können die Klasse nur als neue Spalte hinzufügen oder jede Klasse gleich summieren. **Gruppen aus Werten erstellen** (im Menü einer Spalte) fasst Textwerte zusammen, zum Beispiel mehrere Länder zu „Nordics“.

### Top N

**Top N** behält die höchsten oder niedrigsten Zeilen, insgesamt oder innerhalb jeder Gruppe (die drei besten Kunden pro Land), und kann den Rest als **Sonstige** zusammenfassen.

### Pivot

**Pivot** setzt ein Feld an die Seite und ein anderes nach oben, mit einer Zusammenfassung in der Mitte.

1. Wählen Sie **Pivot**.
2. Ziehen Sie Felder in **Zeilen** und **Spalten**, oder nutzen Sie **Zu Zeilen hinzufügen** und **Zu Spalten hinzufügen**, wenn Sie Menüs bevorzugen.
3. Wählen Sie die Zusammenfassung unter **Werte** (Summe, Durchschnitt, …) und ob die Werte unverändert oder als Prozentsatz der Zeile, Spalte oder Gesamtsumme angezeigt werden. Mit **Wert hinzufügen** zeigen Sie mehr als einen an.
4. Lassen Sie **Summen hinzufügen** angehakt, um Summen pro Zeile und Spalte zu erhalten.

![Der Pivot-Dialog mit Ländern in den Zeilen und Kanälen in den Spalten](../images/en/20-pivot-dialog.png)

![Das Pivot-Ergebnis](../images/en/21-pivot-result.png)

Würde ein Pivot zu viele Spalten haben, zeigt Kpivia die ersten und sagt, wie viele weggelassen sind; wählen Sie ein Feld mit weniger Werten.

## Eine Formelspalte hinzufügen

Geben Sie unter **Neue Spalte** einen Namen und im Feld **Formel** eine Formel ein und drücken Sie dann **Eingabe** oder wählen Sie **Spalte hinzufügen**. Die Leiste sagt Ihnen sofort, wenn etwas nicht stimmt und wo. Zum Beispiel der Anteil jedes Landes am Gesamtumsatz nach einem Gruppieren und Summieren:

```
[Sum orders.revenue] / SUM([Sum orders.revenue])
```

![Eine Formel für den Anteil jedes Landes an der Gesamtsumme](../images/en/23-formula.png)

**Funktionen** öffnet die Liste aller Funktionen mit Beispielen; die vollständige Liste steht in der [Funktionsreferenz](function-reference.md), die Regeln unter [Formeln schreiben](writing-formulas.md). Das Menü einer Spalte (der Pfeil neben ihrem Namen) bietet außerdem Sortieren, **Filtern…**, **Gruppieren und summieren…**, **Schnellberechnung** und **Spalte ausblenden**.

### Schnellberechnungen

**Schnellberechnung** im Menü einer Spalte fügt gängige Berechnungen ohne Formel hinzu: laufende Summe, Prozent der Gesamtsumme, Differenz zum Vorwert, Änderung zum Vorwert, Rang, gleitender Durchschnitt, seit Jahresbeginn und Veränderung zum Vorjahr. Bei Berechnungen, die von der Reihenfolge abhängen (laufende Summe, vorherige Zeile), wählen Sie, wonach **Zeilen ordnen nach** erfolgt, zum Beispiel das Datum, und optional **Neu beginnen bei jeder** Gruppe.

## Sehen, wie berechnet wird

Jeder Schritt wird in der Liste **Schritte** in einfacher Sprache angezeigt, und **SQL anzeigen** unter dem Grid zeigt das kompilierte SQL und wo es lief. Sensible Daten bleiben geschützt: Sie sehen immer nur, was Ihre Datenrichtlinien erlauben.

![Das Ergebnis mit seiner Schrittliste](../images/en/24-analysis-steps.png)

**Schritte als JSON kopieren** kopiert die Schritte, zum Beispiel zum Teilen mit einer Kollegin, einem Kollegen oder der Administration.

## Eine Analyse speichern und wieder öffnen

1. Wählen Sie **Speichern**, geben Sie der Analyse einen **Namen** und speichern Sie. Gespeichert werden die Schritte, nie die Ergebnisse, und jedes Speichern fügt eine Version hinzu.
2. Wählen Sie später **Öffnen**, um Ihre gespeicherten Analysen und die mit Ihnen geteilten zu finden. Wählen Sie **Als neue Analyse speichern**, um eine Kopie abzuzweigen.

![Eine Analyse speichern](../images/en/25-save-analysis.png)

Wer eine gespeicherte Analyse öffnet, sieht nur die Daten, die er sehen darf; das Teilen einer Analyse legt also nie mehr offen, als es sollte.

## Wenn etwas schiefgeht

| Was Sie sehen | Was zu tun ist |
| --- | --- |
| *Es gibt keine Spalte namens …* in der Formelleiste | Vergleichen Sie den Namen mit den Spaltenköpfen; verwenden Sie `[eckige Klammern]` für Namen mit Leerzeichen, Punkten oder Symbolen. Nach einem Gruppieren und Summieren haben die Summen neue Namen wie `Sum orders.revenue`. |
| *Schritt fehlgeschlagen* in der Liste | Öffnen Sie den Schritt mit dem Stift, korrigieren Sie ihn oder schalten Sie ihn mit seinem Kontrollkästchen aus. |
| *Noch keine Modelle* | Es gibt kein Modell als Ausgangspunkt. Nutzen Sie die Beispielbestellungen oder bitten Sie einen Editor, eines anzulegen. |
| Einige Zellen zeigen Fehler oder sind leer | Division durch null und unbekannte Werte ergeben leere Zellen, keine Fehler. Mit `ISBLANK(x)` prüfen Sie auf leer. |
| Pivot-Spalten sind abgeschnitten | Wählen Sie eine Spalte mit weniger verschiedenen Werten. |
