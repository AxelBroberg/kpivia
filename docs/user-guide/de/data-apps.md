# Daten mit Apps erfassen und freigeben

Eine **Daten-App** ist eine Menge von Seiten, die Diagramme und Tabellen mit Formularen und einem **Freigabeablauf** verbindet. Personen reichen Zahlen wie Budgets oder Prognosen ein, eine freigebende Person akzeptiert oder lehnt sie ab, und Kpivia führt einen Verlauf darüber, wer was getan hat. Andere Fragen und Dashboards können dann die freigegebenen Zahlen verwenden.

::: tip Was Sie brauchen
- Um eine App zu nutzen: Zugriff darauf (sie wurde mit Ihnen geteilt, oder Sie haben sie angelegt). Was Sie sehen, hängt von Ihrer Rolle ab: Die Person, die die App gebaut hat, bestimmt, welche Seiten, Karten und Aktionen jede Rolle erhält. Eine fehlende Schaltfläche bedeutet meist, dass Ihre Rolle sie nicht umfasst.
- Um eine App zu bauen oder zu ändern: Bearbeitungszugriff darauf. Apps werden derzeit als Text (JSON) definiert; bitten Sie eine Administration oder einen Analysten, eine einzurichten, oder lesen Sie das [Betriebshandbuch](../../operations/data-apps.md).
:::

## Daten eingeben

Daten landen meist in einer **Eingabetabelle**, einer Tabelle, die Kpivia verwaltet und die von Ihren Quellsystemen getrennt ist. Wer sie ändern darf, bestimmt eine Administration. Apps und [Dashboards](dashboards.md) können ein **Eingabeformular** (eine Zeile ausfüllen) oder eine **bearbeitbare Tabelle** (Zeilen direkt ändern) anzeigen. Änderungen werden mit Ihrem Namen und der Zeit gespeichert, und andere Fragen und Diagramme können die Tabelle wie alle anderen Daten lesen.

## Eine App öffnen

Wählen Sie im Menü **Apps** und öffnen Sie eine. Eine App hat eine oder mehrere **Seiten**; sehen Sie **Nichts anzuzeigen**, wird für Ihre Rolle keine ihrer Seiten angezeigt. Seiten enthalten Karten wie ein Dashboard: Diagramme, Tabellen, Formulare und eine Liste von Anfragen.

## Um Freigabe bitten

Hat die App einen Freigabeablauf:

1. Wählen Sie unter **Um Freigabe bitten** eine **Zeile** und reichen Sie sie ein. Eine Zeile kann jeweils nur eine offene Anfrage haben.
2. Die Anfrage ist **Ausstehend**, bis eine freigebende Person entscheidet. Dann zeigt sie **Freigegeben** oder **Abgelehnt**.
3. Eine freigebende Person gibt sie frei oder lehnt sie ab und muss möglicherweise einen Kommentar hinzufügen. Die Namen der Schaltflächen legt fest, wer die App gebaut hat. Eine Anfrage, die Sie selbst eingereicht haben, können Sie nie selbst entscheiden.
4. Alle, die die App dazu berechtigt, können einen **Kommentar** hinzufügen oder die Anfrage einer Kollegin oder einem Kollegen **zuweisen**.

Wählen Sie bei einer Anfrage **Verlauf anzeigen**, um jeden Schritt zu sehen: wer **Eingereicht**, **Freigegeben**, **Abgelehnt**, **Kommentiert** oder **Zugewiesen** hat und wann. Der Verlauf lässt sich weder bearbeiten noch löschen, was ihn als Nachweis nützlich macht.

::: warning Kommentare bleiben erhalten
Kommentare bleiben beim Verlauf. Geben Sie darin keine persönlichen oder geheimen Informationen an.
:::

## Benachrichtigungen an andere Systeme

Eine App kann eine Webadresse (einen Webhook) aufrufen, wenn eine Aktion geschieht, zum Beispiel um in einen Chat-Kanal zu posten. Das richtet die Person ein, die die App baut; die Nachricht enthält nur Kennungen, nie Zeilenwerte oder Kommentare.

## Fehlerbehebung

**Ich sehe die App, eine Seite oder eine Schaltfläche nicht.** Ihre Rolle umfasst sie womöglich nicht, oder die App wurde nicht mit Ihnen geteilt. Fragen Sie die Eigentümerin oder den Eigentümer.

**Ich kann die Tabelle nicht ändern.** Das Bearbeiten einer Eingabetabelle erfordert eine gesonderte Berechtigung einer Administration.

**Einreichen wird abgelehnt.** Die Zeile hat womöglich bereits eine offene Anfrage, oder Sie dürfen dafür nicht einreichen.
