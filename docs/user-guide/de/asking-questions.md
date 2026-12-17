# Fragen mit dem Query Builder stellen

Mit dem Query Builder stellen Sie Fragen an Ihre Daten, indem Sie auswählen, nicht indem Sie tippen. Sie wählen **Metriken** (was gezählt oder aufsummiert werden soll), **Gruppierungen** (wie es aufgeteilt werden soll) und **Filter** (welche Zeilen enthalten sein sollen), und Kpivia zeichnet das Diagramm. Dafür ist ein [Modell](concepts.md#modell) nötig, das die Daten beschreibt; ist die Liste **Metriken** leer, bitten Sie eine Kollegin oder einen Kollegen mit der Editor-Rolle, eines anzulegen, oder nutzen Sie den [SQL-Editor](sql-editor.md).

::: tip Was Sie brauchen
Die Rolle **Analyst** oder höher und mindestens ein Modell.
:::

## Eine Frage erstellen

1. Wählen Sie **Dokumente**, legen Sie ein Dokument an (oder öffnen Sie eines) und wählen Sie **Abfragen bearbeiten…**. Fügen Sie eine Abfrage hinzu und wählen Sie **Visueller Builder**.
2. Haken Sie unter **Metriken** eine oder mehrere an, zum Beispiel **Umsatz**.
3. Wählen Sie unter **Gruppieren nach** über **Gruppierung hinzufügen…** ein Feld, zum Beispiel **Bestelldatum**.
4. Das Diagramm wird bei jeder Änderung aktualisiert. Eine Schaltfläche „Ausführen“ ist nicht nötig.

![Der Query Builder zeigt den Umsatz nach Monat](../images/en/08-query-builder.png)

Die Zeile über dem Diagramm nennt, wie viele Zeilen zurückkamen und wie lange es gedauert hat. Wählen Sie **Als Tabelle anzeigen**, um statt des Diagramms die Zahlen zu sehen.

### Datumswerte: die Zeiteinheit wählen

Wenn Sie nach einem Datum gruppieren, wählt eine Liste daneben die Zeiteinheit: Sekunde, Minute, Stunde, Tag, Woche, Monat, Quartal oder Jahr. **Exakter Wert** hält jeden Zeitstempel getrennt. Monate sind voreingestellt, weil sie in Diagrammen gut funktionieren.

### Mehr als eine Gruppierung

Fügen Sie eine zweite Gruppierung hinzu, zum Beispiel **Vertriebskanal** nach **Bestelldatum**, um jeden Monat in Linien oder Balken pro Kanal aufzuteilen. Entfernen Sie eine Gruppierung mit ihrem **×**.

## Filtern

1. Wählen Sie **Filter hinzufügen**.
2. Wählen Sie das **Feld zum Filtern**, eine Bedingung und einen Wert.
3. Wählen Sie erneut **Filter hinzufügen**, um weitere hinzuzufügen. Alle Filter gelten gemeinsam.

Die Bedingungen sind *ist*, *ist nicht*, *ist einer von*, *ist keiner von*, *ist größer als*, *ist mindestens*, *ist kleiner als*, *ist höchstens*, *liegt zwischen*, *enthält*, *enthält nicht*, *beginnt mit*, *ist leer* und *ist nicht leer*. Bei „ist einer von“ trennen Sie die Werte mit Kommas.

## Sortieren und begrenzen

Wählen Sie unter **Sortierung und Limit** bei **Sortieren nach** eine Metrik oder Gruppierung und die Richtung, **Hoch nach niedrig** oder **Niedrig nach hoch**. **Maximale Zeilenzahl** begrenzt, wie viele Zeilen zurückgegeben werden; der Standardwert ist 1000.

![Der Builder mit einem Länderfilter und Sortierung nach Umsatz](../images/en/12-builder-filter.png)

## Ein Diagramm wählen

Kpivia wählt ein Diagramm, das zur Form des Ergebnisses passt (**Automatisches Diagramm**). Um selbst zu wählen, öffnen Sie die Liste **Diagrammtyp**: Tabelle, Pivot-Tabelle, Balken, Linie, Fläche, Kombination, Kreis, Streuung, Zahl, Tachometer, Trichter, Heatmap, Karte, Sankey, Wasserfall oder Treemap. Nur Typen, die für Ihr Ergebnis sinnvoll sind, sind nützlich; probieren Sie einen anderen, wenn das Diagramm leer aussieht.

## Detailanalyse eines Werts

Ist das Ergebnis gruppiert, erscheint unter dem Diagramm das Steuerelement **Detailanalyse für …**. Wählen Sie einen Wert der ersten Gruppierung, wählen Sie unter **und aufschlüsseln nach** ein Feld und wählen Sie **Detailanalyse**. Der Builder filtert dann auf diesen Wert und gruppiert nach dem neuen Feld. So beantworten Sie schnell „Warum ist der März gestiegen?“, ohne die Frage neu aufzubauen.

## Die Frage speichern

Wählen Sie im Dokument **Speichern**. Das Dokument behält seine Abfragen (Metriken, Gruppierungen und Filter), nicht die Zahlen, ist also stets aktuell. Es ist nur für Sie sichtbar, bis Sie es teilen. Siehe [Erste Schritte](getting-started.md#die-frage-speichern).

## Wenn etwas schiefgeht

| Was Sie sehen | Was zu tun ist |
| --- | --- |
| *Noch keine Modelle zum Erkunden* | Es fehlt ein Modell. Fragen Sie einen Editor oder nutzen Sie den SQL-Editor. |
| *Wählen Sie etwas, um ein Diagramm zu sehen* | Wählen Sie mindestens eine Metrik oder Gruppierung. |
| Das Diagramm ist leer | Ein Filter schließt womöglich alles aus. Entfernen Sie Filter einzeln. |
| *Zeilenlimit erreicht* | Das Ergebnis wurde bei **Maximale Zeilenzahl** abgeschnitten. Fügen Sie einen Filter hinzu oder erhöhen Sie das Limit. |
| Ein erwartetes Feld fehlt | Es ist womöglich durch eine Datenrichtlinie ausgeblendet oder nicht im Modell. Fragen Sie Ihre Administration. |
