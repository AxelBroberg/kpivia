# SQL im SQL-Editor schreiben

Der SQL-Editor ist für Personen, die SQL beherrschen. Sie schreiben eine Abfrage gegen eine Datenquelle, führen sie aus und sehen das Ergebnis als Diagramm oder Tabelle. Abfragen können nur lesen: Alles, was Daten verändern würde, wird abgelehnt.

::: tip Was Sie brauchen
Die Rolle **Editor** (die Berechtigung, SQL auszuführen) und Zugriff auf mindestens eine Datenquelle. Fehlt die Option **SQL**, wenden Sie sich an Ihre Administration.
:::

## Eine Abfrage ausführen

1. Wählen Sie **Dokumente**, legen Sie ein Dokument an (oder öffnen Sie eines) und wählen Sie **Abfragen bearbeiten…**. Fügen Sie eine Abfrage hinzu und stellen Sie sie auf **SQL** um.
2. Wählen Sie die **Datenquelle**.
3. Geben Sie Ihre Abfrage ein. Der Tab **Schema** links listet Tabellen auf; klappen Sie eine auf, um ihre Spalten zu sehen. Die automatische Vervollständigung schlägt beim Tippen Tabellen- und Spaltennamen vor.
4. Wählen Sie **Ausführen** oder drücken Sie **Strg Eingabe** (**Cmd Eingabe** auf einem Mac). Um nur einen Teil des Textes auszuführen, markieren Sie ihn zuerst und wählen Sie **Auswahl ausführen**.
5. Wählen Sie **Abbrechen**, um eine Abfrage zu stoppen, die zu lange dauert. **Formatieren** räumt das SQL auf.

![Der SQL-Editor mit einer Abfrage und ihrem Diagramm](../images/en/10-sql-editor.png)

Unter dem Editor sehen Sie die Zeilenzahl und die benötigte Zeit. *Zwischengespeichert* bedeutet, dass die Antwort von einer kürzlichen identischen Abfrage stammt. *Zeilenlimit erreicht* bedeutet, dass das Ergebnis abgeschnitten wurde: Fügen Sie ein `LIMIT` oder ein engeres `WHERE` hinzu.

Der Editor lässt sich allein mit der Tastatur bedienen: Drücken Sie **Escape** und dann **Tab**, um ihn zu verlassen.

## Variablen

Setzen Sie einen Namen in doppelte geschweifte Klammern, um aus einem Wert eine Eingabe zu machen, zum Beispiel `WHERE country = {{country}}`. Unter dem Editor erscheint ein Feld **Variablen** mit einem Eingabefeld pro Variable. Wählen Sie ihren Typ (**Text**, **Zahl** oder **Datum**), geben Sie einen Wert ein und führen Sie die Abfrage jederzeit mit einem anderen Wert erneut aus.

![Eine Abfrage mit einer Variable „country“, die auf Norwegen gesetzt ist](../images/en/13-sql-variables.png)

Werte werden sicher als einzelnes Literal des gewählten Typs eingefügt, sodass ein Wert nie die Struktur der Abfrage verändern kann. Lassen Sie eine Variable leer, werden Sie aufgefordert, sie auszufüllen.

## Verlauf

Der Tab **Verlauf** listet die von Ihnen ausgeführten Abfragen auf, die neueste zuerst, und zeigt, ob sie erfolgreich war, fehlgeschlagen ist, abgebrochen wurde oder eine Zeitüberschreitung hatte. Wählen Sie einen Eintrag, um sein SQL erneut in den Editor zu laden.

![Der Verlauf Ihrer Abfragen](../images/en/14-sql-history.png)

## Snippets

Der Tab **Snippets** enthält Ausgangspunkte wie *Zeilenzahl*, *Gruppieren und zählen* und *Neueste Zeilen*. Um eine eigene Abfrage aufzubewahren, geben Sie einen Namen ein und wählen Sie **Abfrage als Snippet speichern**. Snippets werden in Ihrem Browser gespeichert; sie werden also nicht mit Kolleginnen und Kollegen geteilt und bleiben zurück, wenn Sie den Computer wechseln. Löschen Sie eines mit seiner Löschen-Schaltfläche.

## Gute Gewohnheiten

- Filtern und begrenzen Sie immer. Große Tabellen sind langsam, und der Editor hält ohnehin beim Zeilenlimit an.
- Um eine Antwort zu teilen, bauen Sie sie im [Query Builder](asking-questions.md) und speichern Sie sie als Frage; der SQL-Editor dient zum Erkunden.
- Bevorzugen Sie den [Query Builder](asking-questions.md), wenn ein Modell existiert: Definitionen wie „Umsatz“ bleiben für alle gleich.
- Geben Sie nie Passwörter oder personenbezogene Daten in eine Abfrage oder ein Snippet ein; der Verlauf wird gespeichert.

## Wenn etwas schiefgeht

| Was Sie sehen | Was zu tun ist |
| --- | --- |
| *Sie haben keine Berechtigung, SQL auszuführen* | Bitten Sie um die Editor-Rolle. |
| *Keine Tabellen gefunden* | Das Schema wurde nicht synchronisiert. Bitten Sie eine Quellenverwaltung, **Schema synchronisieren** zu wählen. |
| Ein Fehler, der eine Spalte oder Tabelle nennt | Prüfen Sie die Schreibweise anhand des Tabs **Schema**; Namen können in Ihrer Datenbank zwischen Groß- und Kleinschreibung unterscheiden. |
| *Die Abfrage wurde abgebrochen* oder eine Zeitüberschreitung | Grenzen Sie die Abfrage ein oder fragen Sie Ihre Administration, ob ein [Extrakt](concepts.md) sie schnell machen könnte. |
