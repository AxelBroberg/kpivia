# Mit der Herkunft nachvollziehen, woher Daten stammen

Die **Herkunft** zeigt, wie Dinge in Kpivia zusammenhängen: welche Datenquellen welche Modelle speisen, welche Fragen diese Modelle nutzen und welche Dashboards, Warnungen und Berichte diese Fragen anzeigen. Damit beantworten Sie zwei alltägliche Fragen: „Woher kommt diese Zahl?“ und „Was geht kaputt, wenn ich dies ändere?“

::: tip Was Sie brauchen
- Zugriff auf die Objekte, die Sie ansehen möchten. Die Herkunft zeigt nur, was Sie öffnen dürfen; etwas, das Sie nicht sehen können, erscheint also nie. Das bedeutet, dass die Liste der von einer Änderung betroffenen Dinge länger sein kann als die, die Sie sehen.
:::

## Die Herkunftsseite öffnen

Wählen Sie im Menü **Herkunft**. Die Seite zeichnet einen Graphen von Datenquellen bis zu Dashboards, und Sie können ihn eingrenzen:

- Mit **Objekte suchen** finden Sie eine Datenquelle, Tabelle, ein Modell, eine Frage, ein Dashboard oder einen Extrakt anhand des Namens.
- Mit dem Filter nach Art (**Alle**, oder eine Art wie **Frage**) konzentrieren Sie sich auf einen Objekttyp.
- Wählen Sie ein Objekt, um sich darauf zu konzentrieren. Wählen Sie **Alle Objekte**, um zum Gesamtbild zurückzukehren.

Durchgezogene Linien sind exakt. Gestrichelte Linien stammen aus dem Lesen von gespeichertem SQL und sind eine Schätzung nach bestem Wissen, angezeigt mit einem Prozentwert bei **Bestmögliche Schätzung**: Sie können unvollständig oder falsch sein, weil von Hand geschriebenes SQL schwer vollständig zu analysieren ist.

## Woher kommt das?

Wählen Sie ein Objekt, zum Beispiel die Frage einer Dashboard-Karte. Zwei Listen erscheinen:

- **Hängt ab von**: alles Vorgelagerte, etwa das Modell, die Tabelle und die Datenquelle dahinter.
- **Verwendet von**: alles Nachgelagerte, das es nutzt, etwa Dashboards, Warnungen und Berichte.

Unter **Auswirkung einer Änderung** sehen Sie alles, was Sie öffnen dürfen und was betroffen wäre, wenn sich das Objekt änderte, mit der Anzahl der Schritte dazwischen.

## Vertrauenssignale

Objekte können Abzeichen tragen, die Ihnen sagen, ob Sie sich darauf verlassen sollten:

- **Zertifiziert**: Eine Eigentümerin oder ein Eigentümer bürgt für dieses Modell.
- **Veraltet**: Es wird auslaufen. Darauf aufgebaute Inhalte zeigen **Auf Veraltetem aufgebaut**, damit die Eigentümer wissen, dass sie umziehen müssen.
- **Nicht aktuell**: Die Daten sind womöglich alt, zum Beispiel weil eine Aktualisierung immer wieder fehlschlägt (**Nicht aktuell: Aktualisierung schlägt fehl**), die Daten älter sind als erlaubt (**Nicht aktuell: Daten zu alt**), sie nie geladen wurden oder Fragen aus einem veralteten Extrakt beantwortet werden. Darauf aufgebaute Inhalte zeigen **Auf nicht aktuellen Daten aufgebaut**. Wie Sie Aktualisierungen reparieren, steht unter [Extrakte](extracts.md).

Jedes Objekt zeigt außerdem seinen **Eigentümer**, wann seine Daten **zuletzt geladen** und wann es **zuletzt geändert** wurde.

## Bevor Sie ein Modell ändern

Dürfen Sie Modelle bearbeiten, zeigt das Speichern einer Änderung, die anderen Inhalt beschädigen könnte, zuerst **Diese Änderung betrifft andere Inhalte**. Es listet **Was sich ändert** auf (zum Beispiel ein Feld, das **entfernt** wurde, dessen **Bedeutung geändert** wurde oder dessen **Quelle geändert** wurde) und die Inhalte, die Sie sehen können und die davon abhängen, mit den Eigentümern.

- Wählen Sie **Zurück**, um die Änderung zu überdenken.
- Wählen Sie **Trotzdem speichern**, wenn sie beabsichtigt ist. Die Eigentümer der betroffenen Fragen, Dashboards, Warnungen und Berichte werden dann per E-Mail informiert, jeweils nur über ihre eigenen Inhalte (wenn auf Ihrem Server E-Mail eingerichtet ist).

Administratoren können auch grundsätzlich verhindern, dass zertifizierte Modelle brechende Änderungen erhalten. Sagt die Seite, dass ein Modell zertifiziert ist und brechende Änderungen nicht erlaubt sind, entfernen Sie die Zertifizierung oder vermeiden Sie die brechende Änderung.

## Fehlerbehebung

**Die Seite sagt Noch nichts anzuzeigen.** Verbinden Sie eine Datenquelle und speichern Sie Modelle, Fragen oder Dashboards; die Herkunft erscheint, sobald sie zusammen verwendet werden.

**Objekt nicht gefunden.** Es existiert nicht mehr, oder Sie haben keinen Zugriff darauf.

**Eine Abhängigkeit fehlt.** Gestrichelte Linien (Schätzung nach bestem Wissen) können in von Hand geschriebenem SQL Dinge übersehen. Fragen Sie die Eigentümerin oder den Eigentümer der Frage, oder bauen Sie sie mit dem [Query Builder](asking-questions.md), der exakte Verknüpfungen liefert.
