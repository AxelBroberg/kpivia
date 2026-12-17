# Erste Schritte

In etwa zehn Minuten verbinden Sie eine Datenbank, stellen eine Frage dazu und speichern die Antwort. Die Beispiele verwenden einen kleinen Demo-Webshop; nutzen Sie stattdessen Ihre eigene Datenquelle.

::: tip Was Sie brauchen
- Ein Kpivia-Konto (siehe [Anmelden](signing-in.md)).
- Die Berechtigung, Datenquellen hinzuzufügen, oder eine Datenquelle, die bereits jemand hinzugefügt hat. Wenn **Datenquellen** nicht in Ihrem Menü steht, bitten Sie Ihre Administration, eine hinzuzufügen, und machen Sie bei [Die erste Frage stellen](#die-erste-frage-stellen) weiter.
- Ein Datenbank-Login mit **ausschließlich lesenden** Rechten. Kpivia liest nur, aber ein Login mit Leserechten ist am sichersten.
:::

## Die Startseite

Nach dem Anmelden landen Sie auf **Start**. Dort sehen Sie die drei Schritte dieses Handbuchs: eine Datenquelle verbinden, Ihre Daten erkunden und ein Dashboard erstellen.

![Die Kpivia-Startseite mit den drei Schritten für den Einstieg](../images/en/03-home.png)

Über das Menü links erreichen Sie alles Weitere. Drücken Sie **Strg K** (auf einem Mac **Cmd K**), um zu suchen oder zu einer beliebigen Seite zu springen.

## Eine Datenquelle verbinden

1. Wählen Sie im Menü **Datenquellen** und dann **Datenquelle hinzufügen**.
2. Wählen Sie den **Typ**, zum Beispiel PostgreSQL. Dateien wie CSV, Excel und Parquet laden Sie hoch, nachdem Sie die Quelle angelegt haben.
3. Füllen Sie **Name** (was Ihre Kolleginnen und Kollegen sehen), **Host**, **Port**, **Datenbank**, **Benutzername** und **Passwort** aus.
4. Lassen Sie **TLS** auf *Zertifikat und Hostnamen prüfen*, sofern Ihre Administration nichts anderes sagt.
5. Wählen Sie **Datenquelle hinzufügen**.

![Das Formular „Datenquelle hinzufügen“, ausgefüllt für den Demo-Shop](../images/en/04-add-data-source.png)

Das Passwort wird verschlüsselt und nie wieder angezeigt. Die Einstellungen können Sie später mit **Verbindung testen** auf dem Tab **Einstellungen** der Quelle prüfen.

Anschließend liest Kpivia, welche Tabellen und Spalten vorhanden sind; das nennt sich **Schema-Synchronisierung**. Wählen Sie auf der Seite der Quelle **Schema synchronisieren**, falls sie nicht von selbst gestartet ist. Wenn dort *Synchronisiert* mit einer Anzahl von Tabellen steht, können Sie diese auf dem Tab **Schema** durchsehen.

![Der Tab „Schema“ mit den Tabellen des Demo-Shops](../images/en/06-schema.png)

Ihre Quellen sind unter **Datenquellen** mit Typ, Ort und Synchronisierungsstatus aufgelistet.

![Die Liste der Datenquellen](../images/en/05-data-sources.png)

## Die erste Frage stellen

Wählen Sie **Dokumente**, legen Sie ein Dokument an und wählen Sie **Abfragen bearbeiten…**. Eine Abfrage lässt sich mit einem von zwei Werkzeugen erstellen:

- dem **Query Builder**, in dem Sie Metriken und Gruppierungen auswählen und ein Diagramm erhalten, ganz ohne SQL;
- dem **SQL-Editor** für Personen, die SQL schreiben.

Explore, die ältere Einzelabfrage-Ansicht, wurde durch Dokumente ersetzt; alte Explore-Adressen öffnen die Dokumentliste. Die Zeilen jedes Blocks lassen sich über die Download-Schaltfläche am Block als CSV-Datei speichern, auch im Lesemodus.

### Mit dem Query Builder

1. Fügen Sie eine Abfrage hinzu und wählen Sie **Visueller Builder**.
2. Haken Sie unter **Metriken** **Umsatz** an.
3. Wählen Sie unter **Gruppieren nach** über **Gruppierung hinzufügen…** das **Bestelldatum**. Datumswerte werden nach Monat gruppiert; ändern Sie die Zeiteinheit (Tag, Woche, Quartal, Jahr) neben dem Feld.
4. Das Diagramm erscheint und wird bei jeder Änderung aktualisiert. Mit **Als Tabelle anzeigen** sehen Sie die Zahlen, und über die Liste **Diagrammtyp** ändern Sie das Diagramm.

![Der Query Builder zeigt den Umsatz nach Monat als Liniendiagramm](../images/en/08-query-builder.png)

Ist die Liste **Metriken** leer, gibt es noch kein Modell: siehe [Wichtige Begriffe](concepts.md#modell).

Um das Ergebnis einzugrenzen, wählen Sie **Filter hinzufügen**, dann ein Feld, eine Bedingung wie *ist* oder *ist mindestens* und einen Wert. Mit **Sortierung und Limit** zeigen Sie die höchsten Werte zuerst an oder begrenzen die Zeilenzahl.

### Mit dem SQL-Editor

1. Fügen Sie eine Abfrage hinzu, stellen Sie sie auf **SQL** um und wählen Sie die **Datenquelle**.
2. Geben Sie Ihre Abfrage ein. Der Tab **Schema** links listet die Tabellen zum Durchklicken auf, und die automatische Vervollständigung schlägt beim Tippen Namen vor.
3. Wählen Sie **Ausführen** oder drücken Sie **Strg Eingabe** (**Cmd Eingabe**). Es werden nur lesende Abfragen ausgeführt.

![Der SQL-Editor mit einer Abfrage und ihrem Diagramm](../images/en/10-sql-editor.png)

Ihre letzten Abfragen finden Sie auf dem Tab **Verlauf**, fertige Ausgangspunkte auf **Snippets**.

## Die Frage speichern

1. Wählen Sie im Dokument **Speichern**. Die Abfragen werden im Dokument gespeichert, einen separaten Schritt gibt es nicht.
2. Geben Sie dem Dokument beim Anlegen einen klaren Namen, zum Beispiel „Umsatz nach Monat“.

Das Dokument ist zunächst nur für Sie sichtbar. Öffnen Sie **Dokumente**, um es wiederzufinden. Früher gespeicherte Fragen funktionieren weiter und lassen sich über **Sammlungen** öffnen; mit **Als Dokument öffnen** auf einer Fragenseite machen Sie daraus ein Dokument.

![Die gespeicherte Frage in der Liste der Sammlungen](../images/en/11-collections.png)

Eine gespeicherte Frage behält ihre Abfrage und Diagrammeinstellungen, nicht die Ergebnisse; sie zeigt also jedes Mal aktuelle Zahlen. Jedes Speichern erzeugt eine neue Version, zu der Sie zurückgehen können.

## Wie es weitergeht

- Lernen Sie das Vokabular in [Wichtige Begriffe](concepts.md) kennen.
- Erstellen Sie [Dashboards](dashboards.md), [teilen Sie sie](sharing.md) und richten Sie [Berichte und Warnungen](reports-and-alerts.md) ein; [analysieren Sie Daten wie in einer Tabellenkalkulation](spreadsheet-analysis.md); beschleunigen Sie alles mit [Extrakten](extracts.md).
- Sie kommen auf einer Seite nicht weiter? Die Schaltfläche **Hilfe** (ein Fragezeichen) in der oberen Leiste öffnet die Handbuchseite zur aktuellen Ansicht, und kurze Tipps bei der ersten Nutzung verweisen ebenfalls hierher. Ihre Administration kann diese Links ausschalten oder auf eine Kopie dieses Handbuchs in Ihrem Netzwerk umleiten.

## Wenn etwas schiefgeht

| Was Sie sehen | Was zu tun ist |
| --- | --- |
| *Verbindung fehlgeschlagen* beim Testen einer Datenquelle | Prüfen Sie Host, Port, Benutzername und Passwort. Fragen Sie Ihre Administration, ob der Kpivia-Server die Datenbank erreichen darf und ob TLS erforderlich ist. |
| *Synchronisierung fehlgeschlagen* | Lesen Sie die Meldung unter dem Status, korrigieren Sie die Einstellungen und wählen Sie erneut **Schema synchronisieren**. |
| *Noch keine Modelle zum Erkunden* | Nutzen Sie den SQL-Editor oder bitten Sie jemanden mit der Editor-Rolle, ein Modell zu definieren. |
| *Sie benötigen die Berechtigung …* | Bitten Sie Ihre Administration um die Rolle, die sie enthält. |
