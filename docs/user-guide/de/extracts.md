# Fragen mit Extrakten schnell machen

Ein **Extrakt** ist eine Kopie einer Tabelle oder eines semantischen Modells, die Kpivia nach einem Zeitplan aktuell hält. Fragen, die die Kopie nutzen können, werden schnell beantwortet und belasten Ihr Quellsystem nicht. Dieses Kapitel erklärt, wann sich das lohnt, wie Sie es einrichten und wie Sie erkennen, wie aktuell die Zahlen sind.

::: tip Was Sie brauchen
- Um Extrakte und ihre Aktualität zu sehen: die Rolle **Analyst**, **Editor** oder **Admin** und Zugriff auf die Datenquelle.
- Um Extrakte zu erstellen, zu ändern, zu aktualisieren oder zu löschen und um den Modus einer Datenquelle zu ändern: die Rolle **Admin** (die Berechtigung `extracts.manage`) und Verwaltungsrechte an der Datenquelle.
- Eine Administration muss den Extrakt-Speicher auf dem Server eingerichtet haben. Sehen Sie einen Hinweis, dass der Extrakt-Speicher nicht konfiguriert ist, wenden Sie sich an Ihre Administration (`KPIVIA_EXTRACTS_DIR` im [Betriebshandbuch](../../operations/extracts.md)).
:::

## Live oder Extrakt?

Standardmäßig läuft jede Frage **live**: Kpivia sendet die Abfrage jedes Mal an die Datenquelle. Das ist immer aktuell, aber eine große Tabelle oder ein langsames entferntes System kann Diagramme und Dashboards träge wirken lassen.

| | Live | Extrakt |
| --- | --- | --- |
| Die Zahlen sind | aktuell | so alt wie die letzte Aktualisierung |
| Geschwindigkeit | hängt von der Quelle ab | schnell, nach einem kleinen festen Startaufwand |
| Last auf der Quelle | jede Abfrage | ein Lesevorgang pro Aktualisierung |
| Gut für | kleine Tabellen, Daten, die genau jetzt exakt sein müssen | große Tabellen, entfernte oder stark genutzte Quellen, Dashboards, die viele öffnen |

Extrakte lohnen sich bei großen Tabellen und bei entfernten oder stark genutzten Quellen. Bei einer kleinen Tabelle in einer schnellen Datenbank kann eine Live-Abfrage genauso schnell sein, dann ist nichts zu gewinnen.

Zwei Einschränkungen sind wissenswert:

- Nur Fragen, die mit dem [Query Builder](asking-questions.md) auf einem semantischen Modell erstellt wurden, können einen Extrakt nutzen. **SQL, das Sie selbst schreiben, läuft immer live.**
- Eine Frage, die mehrere Modelle mischt oder ein Modell mit rohem SQL in seinen Feldern verwendet, läuft ebenfalls live.

## Einen Extrakt erstellen

1. Wählen Sie im Menü **Extrakte** und dann **Neuer Extrakt**.
2. Geben Sie ihm einen **Namen**.
3. Wählen Sie die **Quelle**: eine **Tabelle** in einer Datenquelle oder ein **Semantisches Modell**. Ein Modell zu kopieren ist der einfachste Weg, die Fragen zu beschleunigen, die Personen im Query Builder erstellen.
4. Legen Sie den **Zeitplan (Cron)** fest, zum Beispiel `0 * * * *` für stündlich, und die **Zeitzone**.
5. Legen Sie die **Maximale Veraltung (Minuten)** fest: wie alt die Kopie werden darf, bevor Fragen sie im Modus **Automatisch** nicht mehr nutzen.
6. Wählen Sie **Extrakt erstellen**.

![Der Dialog für einen neuen Extrakt](../images/en/50-new-extract.png)

Unter **Aktualisierungsstrategie** können Sie **Vollständige Aktualisierung** belassen (jedes Mal alles kopieren). Bei Tabellen, die nur wachsen, liest **Anhängen** nur die neuen Zeilen nach einer **Watermark-Spalte** (ein Datum oder eine stetig steigende Zahl), und **Upsert** aktualisiert zusätzlich geänderte Zeilen anhand des Schlüssels. Sie sind bei sehr großen Tabellen schneller. Optionale Felder begrenzen, welche **Spalten** und Zeilen (**Filter**) kopiert werden, und die Größen- und Aufbewahrungsgrenzen schützen den Serverspeicher.

Die Seite **Extrakte** listet jede Kopie mit Status, Größe sowie letzter und nächster Aktualisierung auf. Die Symbole in einer Zeile bearbeiten den Extrakt, aktualisieren ihn jetzt (**Jetzt aktualisieren**), pausieren oder löschen ihn. Wählen Sie nach dem Anlegen **Jetzt aktualisieren**, um ihn sofort zu füllen.

![Die Liste der Extrakte](../images/en/51-extracts.png)

Schlägt eine Aktualisierung fehl, wird weiter die alte Kopie verwendet, und der Status zeigt **Fehlgeschlagen** mit der Anzahl der Fehlschläge in Folge. Kpivia versucht es mit wachsender Verzögerung erneut.

## Einen Modus für die Datenquelle wählen

Ein Extrakt wird nur verwendet, wenn die Datenquelle dazu angewiesen ist. Öffnen Sie **Datenquellen**, wählen Sie die Quelle und suchen Sie auf dem Tab **Einstellungen** **Abfragebeschleunigung** und **Extrakt-Modus**:

- **Live**: Die Datenquelle immer abfragen (die Voreinstellung).
- **Extrakt**: Nur Extrakte verwenden, die aktuell genug sind; andernfalls schlägt die Frage fehl, statt alte Zahlen zu zeigen.
- **Automatisch**: Einen Extrakt verwenden, wenn er aktuell genug ist und die Frage abdeckt, und sonst auf die Live-Quelle zurückfallen. Das ist für die meisten Teams die beste Wahl.

![Der Extrakt-Modus einer Datenquelle](../images/en/52-extract-mode.png)

Ein an einem einzelnen Modell gesetzter Modus überschreibt den Modus der Datenquelle.

## Sehen, wie aktuell die Zahlen sind

Stammt ein Ergebnis aus einem Extrakt, sagt das ein Abzeichen:

- **Extrakt, Stand …** neben der Zeilenzahl im Query Builder zeigt, wann die Kopie erstellt wurde.
- **Daten aktualisieren** fordert sofort eine neue Aktualisierung an, wenn Sie Extrakte verwalten dürfen.
- Dashboards zeigen dieselbe Aktualität, sodass alle wissen, wie aktuell die Seite ist.

![Ein aus einem Extrakt geliefertes Ergebnis](../images/en/53-extract-freshness.png)

Ergebnisse ohne Abzeichen kamen live aus der Quelle. Die Seite Extrakte zeigt für jede Kopie **Daten vom …**. Herkunft und Katalog kennzeichnen Daten als **Nicht aktuell**, wenn eine Aktualisierung fehlschlägt oder überfällig ist.

## Fehlerbehebung

**Die Zahlen wirken alt.** Prüfen Sie, ob das Abzeichen **Extrakt, Stand …** zeigt. Wählen Sie **Daten aktualisieren** oder warten Sie auf die nächste geplante Aktualisierung. Brauchen Sie exakte Zahlen, stellen Sie die Quelle auf **Live** um oder schreiben Sie eine SQL-Frage.

**Eine Frage ist immer noch langsam.** Sie läuft womöglich live. SQL-Fragen, Fragen über mehrere Modelle und Quellen im Modus **Live** nutzen keine Extrakte. Prüfen Sie den Modus der Datenquelle und ob ein Extrakt das Modell oder die Tabelle abdeckt.

**Der Extrakt zeigt Fehlgeschlagen.** Öffnen Sie die Zeile: Sie nennt, wie viele Aktualisierungen in Folge fehlgeschlagen sind. Häufige Ursachen sind eine ausgefallene Quelle, eine geänderte Tabelle oder ein Filter, der plötzlich deutlich weniger Zeilen liefert als zuvor (Kpivia lehnt eine Kopie ab, die verdächtig schrumpft). Beheben Sie die Ursache und wählen Sie **Jetzt aktualisieren**; die alte Kopie wird in der Zwischenzeit weiter verwendet. Bitten Sie Ihre Administration, das Serverprotokoll auf Details zu prüfen.

**Eine Aktualisierung hängt.** Verwenden Sie das Abbrechen-Symbol in der Zeile; eine laufende Aktualisierung stoppt innerhalb von Sekunden.

**Sie sehen Extrakte oder Neuer Extrakt nicht.** Ihrer Rolle fehlt die Berechtigung. Fragen Sie eine Administration.

## Weitere Wege, Fragen schnell zu halten

- Verlangen Sie weniger Zeilen: Fügen Sie Filter hinzu und nutzen Sie das Zeilenlimit im [Query Builder](asking-questions.md).
- Gruppieren Sie nach Monat oder Woche statt nach Tag oder einzelnem Datensatz, wenn Sie nur einen Trend brauchen.
- Verwenden Sie in Dashboards weniger Karten pro Tab; jede Karte führt ihre eigene Frage aus.
- Wiederholte Fragen werden kurz zwischengespeichert, sodass ein zweiter Blick meist sofort geht.
- Laden Sie bei umfangreichen Dateien nur die Spalten [hoch](uploading-files.md), die Sie brauchen.
