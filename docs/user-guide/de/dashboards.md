# Dashboards erstellen und nutzen

Ein **Dashboard** bringt mehrere gespeicherte Fragen und Notizen mit gemeinsamen Filtern auf einer Seite zusammen, damit ein Team dieselben Zahlen betrachten kann. Dashboards zeigen bei jedem Öffnen aktuelle Daten: Sie speichern die Fragen, nicht die Ergebnisse.

::: tip Was Sie brauchen
- Mindestens eine [gespeicherte Frage](asking-questions.md#die-frage-speichern). Dashboards werden aus Fragen aufgebaut.
- Um ein Dashboard zu erstellen oder zu ändern: die Berechtigung, es zu bearbeiten (Sie haben es angelegt, oder es wurde mit **Darf bearbeiten** mit Ihnen geteilt). Zum bloßen Ansehen genügt **Darf ansehen**.
:::

## Ein Dashboard anlegen

1. Wählen Sie im Menü **Dashboards** und dann **Neues Dashboard**.
2. Geben Sie ihm einen **Namen** und wählen Sie im Dialog **Neues Dashboard**.

![Der Dialog für ein neues Dashboard](../images/en/30-new-dashboard.png)

Sie landen im Bearbeitungsmodus auf einem ersten Tab namens **Übersicht**. Vorhandene Dashboards stehen auf der Seite **Dashboards**.

![Die Liste der Dashboards](../images/en/30-dashboards.png)

## Karten hinzufügen

Wählen Sie **Karte hinzufügen** und dann:

- **Fragekarte**, um eine gespeicherte Frage anzuzeigen. Wählen Sie sie in der Liste unter **Frage wählen** aus. Es werden nur Fragen aufgelistet, die Sie öffnen dürfen.
- **Textkarte** für Überschriften und Erklärungen. Wählen Sie den Stift oder **Text bearbeiten**, um in Markdown zu schreiben: Überschriften, Listen, Fett, Kursiv, Code und Links. HTML wird als einfacher Text angezeigt.

Jede Karte hat oben links einen Griff. Mit **Ziehen** verschieben Sie die Karte; ziehen Sie die untere rechte Ecke, um die Größe zu ändern. Die Symbole auf einer Karte duplizieren oder entfernen sie, und eine Fragekarte hat **Als Tabelle anzeigen**, um die Zahlen hinter dem Diagramm zu sehen.

Mit **Tab hinzufügen** legen Sie eine zweite Seite an (zum Beispiel „Vertrieb“ und „Betrieb“); einen Tab benennen Sie um oder entfernen ihn mit dem Feld und der Schaltfläche über den Karten.

![Ein Dashboard im Bearbeitungsmodus mit zwei Diagrammen und einer Textkarte](../images/en/31-dashboard-edit.png)

## Filter hinzufügen

Ein **Dashboard-Filter** grenzt alle Karten gleichzeitig ein. Wählen Sie **Filter bearbeiten** und dann **Filter hinzufügen**.

1. Geben Sie dem Filter einen **Namen**, zum Beispiel „Land“.
2. Wählen Sie den **Typ** (Text, Zahl, Datum oder Ja/Nein) und wie er **Entspricht**: *ist*, *ist nicht*, *ist einer von*, *ist keiner von*, *enthält* oder *beginnt mit* bei Text, und *ist größer als*, *ist mindestens*, *liegt zwischen* usw. bei Zahlen und Datumswerten.
3. Wählen Sie unter **Gilt für** **Modell hinzufügen** und dann das Modell und das Feld darin, nach dem gefiltert wird. Karten, die aus einem Modell ohne zugeordnetes Feld stammen, bleiben ungefiltert.
4. Wählen Sie **Filter speichern** und dann **Fertig**.

![Einen Länderfilter hinzufügen, der für das Modell „orders“ gilt](../images/en/32-dashboard-filter.png)

Wenn alles passt, wählen Sie **Speichern**. Mit **Änderungen verwerfen** verwerfen Sie, was Sie seit dem letzten Speichern getan haben. Hat in der Zwischenzeit jemand anderes das Dashboard gespeichert, fordert Kpivia Sie auf, neu zu laden.

## Ein Dashboard nutzen

Öffnen Sie es über **Dashboards**. Die Filter erscheinen über den Karten: Setzen Sie einen, und alle Karten aktualisieren sich; **Filter zurücksetzen** setzt sie zurück. Die Filterauswahl von Betrachtern wird nicht im Dashboard gespeichert.

![Das fertige Dashboard](../images/en/33-dashboard-view.png)

- **Vollbild** zeigt das Dashboard ohne Menü, etwa für eine Besprechung.
- **TV-Modus** zeigt es im Vollbild und wechselt von selbst durch die Tabs, für eine Wandanzeige.
- **Bearbeiten** (wenn Sie die Berechtigung haben) wechselt in den Bearbeitungsmodus.
- Eine Karte mit *Diese Karte konnte nicht geladen werden* hat ein Problem mit ihrer Frage; eine mit *Sie haben keinen Zugriff auf diese Frage* verwendet eine Frage, die Sie nicht öffnen dürfen. Fragen Sie ihre Eigentümerin oder ihren Eigentümer oder Ihre Administration.

### Was-wäre-wenn-Parameter

Deklarieren Ihre Modelle Parameter (zum Beispiel eine angenommene Wachstumsrate), kann ein Dashboard-Editor **Was-wäre-wenn-Parameter** hinzufügen. Betrachter bewegen einen Schieberegler oder geben einen Wert ein, und die Karten rechnen neu; die Werte werden nicht gespeichert. Mit **Parameter zurücksetzen** kehren Sie zu den Standardwerten zurück.

## Eingabeformulare und Tabellen

Editoren können auch ein **Eingabeformular** oder eine **bearbeitbare Tabelle** hinzufügen, damit Personen Zahlen eingeben, etwa Ziele oder Budgets, die andere Karten verwenden. Wer die Daten ändern darf, legt eine Administration fest; siehe die Administrationsdokumentation zu [Eingabetabellen](../../operations/input-tables.md) (auf Englisch).

## Änderungen nachverfolgen

Jedes Speichern erzeugt eine neue Version, sodass frühere Stände erhalten bleiben. Das Löschen eines Dashboards (**Dashboard löschen**) löscht auch seinen Verlauf und lässt sich nicht rückgängig machen.

## Wenn etwas schiefgeht

| Was Sie sehen | Was zu tun ist |
| --- | --- |
| *Dieses Dashboard existiert nicht oder Sie dürfen es nicht öffnen* | Der Link ist falsch, oder niemand hat es mit Ihnen geteilt. Bitten Sie die Eigentümerin oder den Eigentümer, es zu [teilen](sharing.md). |
| Eine Karte ist nach dem Filtern leer | Nichts entspricht dem Filter, oder das Modell der Karte ist unter **Filter bearbeiten** nicht zugeordnet. |
| *Jemand anderes hat dieses Dashboard gespeichert* | Laden Sie die Seite neu, um deren Version zu sehen, und wiederholen Sie dann Ihre Änderung. |
| Zahlen weichen von denen einer Kollegin oder eines Kollegen ab | Sie sehen womöglich andere Daten: Ihre [Datenrichtlinien](../../semantic/policies.md) gelten für Sie. |
