# Paginierte Berichte

Ein **paginierter Bericht** ist ein druckfertiges Dokument: ein Titel, Seitenköpfe und -füße, gruppierte Zeilen mit Zwischensummen, Seitenzahlen und Gesamtsummen. Verwenden Sie ihn für Rechnungen, Kontoauszüge, Listen, die Sie einem Kunden übergeben, oder alles, was auf Papier genauso aussehen muss wie auf dem Bildschirm. Sie entwerfen ihn einmal, und Kpivia füllt ihn mit den Daten, die Sie sehen dürfen. Er erfüllt dieselbe Aufgabe wie der Berichtsdesigner in älteren Berichtswerkzeugen, mit dem eigenen Layout von Kpivia.

::: tip Was Sie brauchen

- Ein Datenmodell in der semantischen Schicht, aus dem die Zeilen stammen (siehe [Fragen mit dem Query Builder stellen](asking-questions.md)).
- Um einen Bericht als Datei herunterzuladen oder zu senden, brauchen Sie die Berechtigung, Daten zu exportieren.
  :::

## Einen Bericht anlegen

1. Wählen Sie im Menü **Berichte** und dann **Neuer Bericht**.
2. Wählen Sie unter **Daten** die Kennzahlen, Gruppierungen und Filter mit denselben Steuerelementen wie im Query Builder, oder suchen Sie eine gespeicherte Frage und wählen Sie **Abfrage von … verwenden**, um mit ihr zu beginnen. **Erweitert** zeigt die Abfrage als JSON.
3. Fügen Sie Bänder und Elemente hinzu (siehe unten) und wählen Sie dann **Speichern**.
4. Wählen Sie **Mit echten Daten in der Vorschau anzeigen**, um die Seiten zu sehen. Die Vorschau zeigt die ersten 500 Zeilen. **PDF herunterladen**, **Excel herunterladen** und **CSV herunterladen** führen den gesamten Bericht aus (bis zu 100.000 Zeilen).

Der Designer funktioniert auf einem Tablet mit Touch und Stift ebenso wie mit Maus und Tastatur. Ziehen Sie ein Element, um es zu verschieben, ziehen Sie seine Ecke, um die Größe zu ändern, oder nutzen Sie die Pfeiltasten (1 mm; mit gedrückter Umschalttaste 5 mm).

## Bänder

Ein Bericht ist ein Stapel von **Bändern**, die in dieser Reihenfolge gedruckt werden:

| Band          | Gedruckt                                              |
| ------------- | ----------------------------------------------------- |
| Berichtskopf  | Einmal, zuerst                                        |
| Seitenkopf    | Oben auf jeder Seite                                  |
| Gruppenkopf   | Vor jeder Gruppe (kann auf jeder Seite wiederholt werden) |
| Detail        | Einmal pro Zeile                                      |
| Gruppenfuß    | Nach jeder Gruppe, für Zwischensummen                 |
| Seitenfuß     | Unten auf jeder Seite                                 |
| Berichtsfuß   | Einmal, zuletzt, für Gesamtsummen                     |

**Gruppen** teilen die Zeilen der Reihe nach nach einem Feld auf, zum Beispiel Kunde und dann Monat. Jede Gruppe kann davor oder danach eine neue Seite beginnen und ihren Kopf auf jeder Seite wiederholen, über die sie sich erstreckt.

## Elemente

Fügen Sie dem ausgewählten Band Elemente hinzu: **Text**, **Feld** (ein Wert aus der Zeile), **Formel**, **Summe** (Summe, Anzahl, Durchschnitt, Minimum oder Maximum für die Gruppe oder den gesamten Bericht), **Linie**, **Rahmen** und **Unterbericht**. Text kann `{page}` und `{pages}` für Seitenzahlen enthalten.

Eine **Formel** wird für jede Zeile berechnet, zum Beispiel `[price] * [quantity]` oder `if([amount] > 1000, 'Large', '')`. Felder werden als `[name]` geschrieben, Parameter als `@name`. **Sichtbar, wenn** blendet ein Band oder ein Element aus, wenn seine Formel falsch ist.

## Parameter

Fügen Sie unter **Daten** **Parameter** hinzu (Text, Zahl, Datum oder Ja/Nein, mit optionalem Standardwert). Verwenden Sie `@name` als Wert in der Abfrage der Datenmenge, zum Beispiel in einem Filter, und in Formeln. Die Berichtsseite zeigt für jeden Parameter ein Feld. Die eingegebenen Werte werden für die Vorschau und für jeden Download verwendet. Werte werden gegen den Typ geprüft und der Abfrage als Werte übergeben, nie in SQL eingefügt.

## Unterberichte

Ein **Unterbericht** zeigt einen anderen Bericht unter einer Zeile, zum Beispiel die Rechnungspositionen unter jeder Rechnung. Wählen Sie den Bericht, den zu füllenden Parameter dieses Berichts und das Feld der aktuellen Zeile, das den Wert liefert. Der Unterbericht läuft mit Ihrem Zugriff: Sie müssen ihn öffnen können, und seine Daten folgen denselben Regeln wie alles andere, was Sie sehen. Ein Unterbericht kann keine Unterberichte enthalten, und ein Bericht kann höchstens 1.000 davon ausführen.

## Einen Bericht nach Zeitplan senden

Wählen Sie **Zeitpläne** und dann **Neuer Bericht**. Wählen Sie als Ziel **Paginierter Bericht**, suchen Sie den Bericht aus und wählen Sie ein **Anhangsformat**: **PDF**, **Excel (xlsx)** oder **CSV** (nur die Zeilen, ohne Seitenlayout). Empfänger und Zeitplanung funktionieren wie bei jedem geplanten Bericht: siehe [Berichte, Warnungen und Zusammenfassungen](reports-and-alerts.md). Jeder Empfänger erhält nur, was er sehen darf, und ein Empfänger ohne Zugriff wird übersprungen.

## Gut zu wissen

- Der Berichtsentwurf enthält keine Daten. Das Teilen eines Berichts teilt nie Daten: Jede Person sieht die Zeilen, die ihre eigenen Berechtigungen erlauben.
- Ein Ergebnis mit mehr als 100.000 Zeilen wird abgelehnt, statt einen Teil davon zu drucken; grenzen Sie die Datenmenge ein.
- PDF-Text verwendet eine eingebaute Schriftart, die westeuropäische Sprachen abdeckt, einschließlich Schwedisch.
