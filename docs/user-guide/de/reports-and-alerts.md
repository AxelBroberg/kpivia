# Berichte, Warnungen und Zusammenfassungen

Kpivia kann die Zahlen zu Ihnen bringen. Ein **geplanter Bericht** sendet eine gespeicherte Frage nach einem Zeitplan. Eine **Warnung** beobachtet eine gespeicherte Frage und sagt Ihnen Bescheid, wenn etwas geschieht. Eine **verfolgte Metrik** sendet eine kurze Zusammenfassung, wie sich eine Zahl bewegt hat und warum. Alle drei finden Sie im Menü unter **Zeitpläne**.

::: tip Was Sie brauchen
- Eine gespeicherte Frage für Berichte und Warnungen (siehe [Fragen mit dem Query Builder stellen](asking-questions.md)).
- Empfänger können Kpivia-Benutzer sein. E-Mail-Adressen und Chat-Kanäle werden nur angeboten, wenn Ihre Administration E-Mail, Slack oder Teams eingerichtet hat.
:::

## Wer was erhält

Jeder Empfänger erhält nur, was er selbst öffnen könnte. Kpivia wertet die Frage einmal pro Empfänger mit dessen Zugriff aus. Ein Empfänger ohne Zugriff wird übersprungen, und ihm wird nichts gesendet. Personen ohne Kpivia-Konto und Chat-Kanäle erhalten eine Benachrichtigung mit einem Link statt der Daten, es sei denn, die Eigentümerin oder der Eigentümer hat **Als Eigentümer senden** eingeschaltet: Dann werden die Daten gesendet, die die Eigentümerin oder der Eigentümer sehen kann; verwenden Sie das also nur, wenn Sie sicher sind, dass es zulässig ist.

## Einen Bericht planen

1. Wählen Sie **Zeitpläne** und dann auf dem Tab **Berichte** **Neuer Bericht**.
2. Geben Sie ihm einen **Namen** und wählen Sie die **Gespeicherte Frage**. Mit **Frage suchen** grenzen Sie eine lange Liste ein. Die Frage lässt sich danach nicht mehr ändern.
3. Wählen Sie den **Zeitplan**: täglich, werktags oder montags um 08:00, stündlich oder einen **Eigenen Cron-Ausdruck** (fünf Felder, zum Beispiel `0 8 * * 1` für montags um 08:00; Läufe müssen mindestens fünf Minuten auseinanderliegen). Wählen Sie Ihre **Zeitzone**, damit „08:00“ Ihre 08:00 Uhr bedeutet, einschließlich Sommerzeit.
4. Wählen Sie ein **Anhangsformat**: kein Anhang (nur ein Link), **CSV** oder **Excel (xlsx)**. Ergebnisse über der Größenbegrenzung werden als Link gesendet.
5. Fügen Sie Empfänger hinzu: Wählen Sie einen Typ und eine Person (oder Adresse oder Kanal) und wählen Sie **Empfänger hinzufügen**. Sie können bis zu 50 hinzufügen.
6. Fügen Sie auf Wunsch eine **Nachricht** hinzu und wählen Sie **Speichern**.

![Ein geplanter Bericht für Montagmorgen](../images/en/40-new-report.png)

Der Bericht erscheint in der Liste mit seinem Status und dem **Nächsten Lauf**. Jede Zeile hat Schaltflächen, um ihn jetzt auszuführen, zu pausieren oder fortzusetzen, letzte Läufe anzusehen, zu bearbeiten und zu löschen.

![Die Liste der geplanten Berichte](../images/en/41-reports.png)

**Letzte Läufe** zeigt, was für jeden Empfänger geschah: *Gesendet*, *Übersprungen* (zum Beispiel kein Zugriff) oder *Fehlgeschlagen*, mit einem kurzen Code, der den Grund nennt. Ein Lauf ist *Teilweise zugestellt*, wenn einige Empfänger ihn erhielten und andere nicht.

## Eine Warnung erstellen

Eine Warnung prüft eine gespeicherte Frage nach einem Zeitplan und benachrichtigt die Empfänger, wenn ihre **Bedingung** zutrifft.

1. Öffnen Sie den Tab **Warnungen** und wählen Sie **Neue Warnung**.
2. Wählen Sie die Frage und einen **Bedingungstyp**:
   - **Schwellenwert**: Der Wert wird mit einer festen Zahl verglichen, zum Beispiel *Summe von orders.revenue ist kleiner als 150000*. Nennen Sie die **Spalte**, wählen Sie, wie die Zeilen **aggregiert** werden (erste Zeile, Summe, Minimum, Maximum, Durchschnitt oder Anzahl), den **Operator** und den **Wert**.
   - **Änderung**: Der Wert hat sich seit der vorherigen Prüfung um einen bestimmten Prozentsatz bewegt, in beliebiger Richtung, als Anstieg oder Rückgang. Die erste Prüfung ist die Ausgangsbasis.
   - **Fehlende Daten**: Die Frage liefert keine Zeilen oder einen leeren Wert, was oft bedeutet, dass ein Datenfeed stehen geblieben ist.
   - **Anomalie**: Der letzte Punkt einer Zeitreihe ist für seinen Wochentag oder seine Stunde ungewöhnlich. Die Frage muss eine Zeitspalte und eine Wertspalte liefern; wählen Sie eine **Empfindlichkeit**.
3. Legen Sie **Zeitplan** und **Zeitzone** für die Prüfungen fest.
4. **Wiederholen alle (Minuten)** bestimmt, wie oft Sie erinnert werden, solange die Warnung weiter ausgelöst wird; 0 benachrichtigt einmal pro Änderung. Lassen Sie **Benachrichtigen, wenn wieder normal** angehakt, um zu erfahren, wenn sich die Lage erholt.
5. Fügen Sie Empfänger hinzu und wählen Sie **Speichern**.

![Eine Schwellenwert-Warnung zum Umsatz](../images/en/42-new-alert.png)

![Die Liste der Warnungen und ihr Zustand](../images/en/43-alerts.png)

Eine Warnung ist *OK*, *Ausgelöst* oder *Keine Daten*. Mit **Jetzt auswerten** prüfen Sie sie sofort, mit **Zurückstellen** pausieren Sie Benachrichtigungen für eine Stunde, einen Tag oder eine Woche, während Sie der Sache nachgehen, und mit **Verlauf** sehen Sie Zustandsänderungen und welche Benachrichtigungen gesendet, zurückgehalten wurden oder fehlgeschlagen sind.

## Eine Metrik verfolgen

Auf dem Tab **Verfolgte Metriken** sendet **Metrik verfolgen** eine regelmäßige Zusammenfassung: den Wert, die Veränderung seit dem vorherigen Zeitraum, einen Trend und die wichtigsten Treiber. Wählen Sie die **Metrik** und ihre **Zeitdimension**, eine **Häufigkeit** (täglich, wöchentlich oder monatlich) und die Uhrzeit. Lassen Sie die Empfänger leer für eine persönliche Zusammenfassung. Jede Nachricht enthält Links, um die Häufigkeit zu ändern oder sich abzumelden.

## Kanäle und Aktualisierungsjobs

- **Kanäle** sind Slack-, Microsoft-Teams- oder Webhook-Ziele, die Berichte und Warnungen nutzen können. Eine Administration oder ein Benutzer mit der passenden Berechtigung fügt sie mit einer https-Adresse hinzu, die verschlüsselt gespeichert und nie wieder angezeigt wird.
- **Aktualisierungsjobs** halten die Ergebnisse einer Frage für ausgewählte Benutzer im Cache aktuell oder schreiben sie in eine Tabelle. Sie sind vor allem für Administratoren gedacht; wie Kopien von Daten aktuell gehalten werden, steht unter [Extrakte](extracts.md).

## Wenn etwas schiefgeht

| Was Sie sehen | Was zu tun ist |
| --- | --- |
| Kein E-Mail- oder Kanaltyp zur Auswahl | Ihre Administration hat E-Mail, Slack oder Teams nicht eingerichtet. Fragen Sie sie; Benutzer können trotzdem Empfänger sein. |
| Ein Empfänger zeigt *Übersprungen* | Er hat keinen Zugriff auf die Frage (oder ihre Daten). Teilen Sie sie zuerst mit ihm. |
| Ein Bericht lief nicht | Prüfen Sie den **Nächsten Lauf** und dass er nicht pausiert ist; ein Server, der ausgefallen war, führt einen verpassten Bericht einmal aus. |
| Eine Warnung wird nie ausgelöst | Prüfen Sie mit **Jetzt auswerten** den Spaltennamen und den Operator und sehen Sie sich den **Verlauf** an. |
| Sie erhalten eine Warnung zu oft | Erhöhen Sie **Wiederholen alle (Minuten)** oder stellen Sie sie zurück. |
