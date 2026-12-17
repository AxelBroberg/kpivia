# Dateien hochladen

Sie können eine Tabelle oder einen Datenexport ohne Datenbank analysieren. Laden Sie eine Datei hoch, und Kpivia macht daraus eine Tabelle, die Sie wie jede andere erkunden können.

::: tip Was Sie brauchen
- Eine Datenquelle vom Typ **Hochgeladene Dateien**. Haben Sie keine, legen Sie sie einmalig an: siehe unten.
- Eine CSV-, TSV-, Excel- oder Parquet-Datei. Bei Excel wird das erste Blatt verwendet.
:::

## Eine Quelle für hochgeladene Dateien anlegen

1. Wählen Sie **Datenquellen** und dann **Datenquelle hinzufügen**.
2. Wählen Sie den Typ **Hochgeladene Dateien** und geben Sie einen **Namen** an, zum Beispiel „Hochgeladene Dateien“ oder „Marketing-Tabellen“.
3. Wählen Sie **Datenquelle hinzufügen**.

![Eine Datenquelle vom Typ „Hochgeladene Dateien“ hinzufügen](../images/en/15-upload-source.png)

Ihre Administration muss auf dem Server den Speicher für hochgeladene Dateien aktiviert haben. Schlägt das Hochladen sofort mit einem Serverfehler fehl, bitten Sie sie zu prüfen, ob ein Datenverzeichnis konfiguriert ist.

## Eine Datei hochladen

1. Öffnen Sie die Quelle. Der Tab **Dateien** wird angezeigt.
2. Wählen Sie unter **Datei** die Datei von Ihrem Computer aus.
3. Prüfen Sie den **Tabellen**namen. Kpivia schlägt einen aus dem Dateinamen vor. Verwenden Sie Kleinbuchstaben, Ziffern und Unterstriche, beginnend mit einem Buchstaben.
4. Legen Sie fest, was geschieht, **Falls die Tabelle existiert**:
   - **Abbrechen**: Nichts ändert sich, wenn bereits eine Tabelle mit diesem Namen existiert (die sichere Voreinstellung);
   - **Ersetzen**: Die neue Datei tritt an die Stelle der Tabelle;
   - **Zeilen anhängen**: Die Zeilen werden angehängt, zum Beispiel der Export des nächsten Monats.
5. Legen Sie optional **Behalten für Tage** fest. Nach dieser Zahl von Tagen wird die Tabelle automatisch entfernt. Leer oder 0 behält sie.
6. Wählen Sie **Vorschau**, um die ersten Zeilen und die von Kpivia erkannten Spaltentypen zu sehen.

![Die Vorschau von customers.csv mit erkannten Spaltentypen](../images/en/16-upload-preview.png)

7. Wenn es richtig aussieht, wählen Sie **Hochladen**.

Die neue Tabelle erscheint in der Liste mit ihrer Zeilenzahl und dem Zeitpunkt der letzten Aktualisierung.

![Die Liste der hochgeladenen Tabellen](../images/en/17-uploaded-tables.png)

## Die Tabelle verwenden

Öffnen Sie den [SQL-Editor](sql-editor.md), wählen Sie die hochgeladene Quelle und fragen Sie die Tabelle über ihren Namen ab. Um sie im Query Builder zu verwenden, beschreibt zuvor jemand mit der Editor-Rolle sie in einem [Modell](concepts.md#modell).

## Tipps für gute Dateien

- Schreiben Sie die Spaltennamen in die erste Zeile und nichts darüber. Vermeiden Sie verbundene Zellen und Summenzeilen am Ende.
- Halten Sie pro Spalte eine Art von Werten: alle Datumswerte im selben Format, Zahlen ohne Einheiten oder Tausendertrennzeichen.
- Um eine Tabelle zu entfernen, wählen Sie in der Liste ihre Löschen-Schaltfläche. Dadurch werden auch die gespeicherten Daten entfernt.
