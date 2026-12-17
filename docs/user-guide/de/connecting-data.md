# Datenquellen verbinden und verwalten

Eine **Datenquelle** ist das, woraus Kpivia liest: eine Datenbank, ein Data Warehouse oder eine Menge hochgeladener Dateien. Diese Seite zeigt, wie Sie eine hinzufügen, prüfen, ob sie funktioniert, und sie aktuell halten. Wie Sie eine Tabelle oder CSV-Datei hochladen, steht unter [Dateien hochladen](uploading-files.md).

::: tip Was Sie brauchen
- Die Berechtigung, Datenquellen zu verwalten (die Rolle **Admin** oder die Person, die die Quelle angelegt hat). Bietet **Datenquellen** kein **Datenquelle hinzufügen** an, wenden Sie sich an Ihre Administration.
- Die Verbindungsdaten von der Person, die die Datenbank betreibt: Host, Port, Datenbankname, Benutzername und Passwort.
- Ein Login mit **ausschließlich lesenden** Rechten. Kpivia liest nur und setzt eigene Schutzmaßnahmen obendrauf, aber die Berechtigungen der Datenbank selbst sind die stärkste Garantie.
:::

## Eine Datenquelle hinzufügen

1. Wählen Sie im Menü **Datenquellen** und dann **Datenquelle hinzufügen**.
2. Wählen Sie den **Typ**. Kpivia unterstützt PostgreSQL und kompatible Datenbanken, MySQL und MariaDB, SQL Server, Oracle, ClickHouse, Snowflake, BigQuery, Databricks, Trino, Amazon Athena und Redshift, DuckDB, SQLite und hochgeladene Dateien. Die folgenden Felder ändern sich je nach Typ.
3. Geben Sie einen **Namen** an, den Ihre Kolleginnen und Kollegen erkennen, und optional eine **Beschreibung**.
4. Füllen Sie die Verbindungsfelder aus, etwa **Host**, **Port**, **Datenbank**, **Benutzername** und **Passwort**. Cloud-Warehouses fragen nach eigenen Einstellungen (Konto, Projekt, Region, Schlüssel) mit einem kurzen Hinweis unter jedem Feld.
5. Lassen Sie **TLS** auf *Zertifikat und Hostnamen prüfen*. Wählen Sie eine schwächere Einstellung nur, wenn Ihre Administration sagt, dass der Server kein Zertifikat anbieten kann.
6. Wählen Sie **Datenquelle hinzufügen**.

![Das Formular „Datenquelle hinzufügen“, ausgefüllt für den Demo-Shop](../images/en/04-add-data-source.png)

Das Passwort und andere Geheimnisse werden vor dem Speichern verschlüsselt und nie wieder angezeigt. Wenn Sie eine Quelle später bearbeiten, lassen Sie das Passwort leer, um das gespeicherte beizubehalten.

## Die Verbindung prüfen

Öffnen Sie die Quelle aus der Liste **Datenquellen**, gehen Sie zu **Einstellungen** und wählen Sie **Verbindung testen**. Kpivia antwortet mit *Verbunden in … ms* oder sagt, was schiefgegangen ist.

| Meldung | Übliche Ursache |
| --- | --- |
| *Verbindung fehlgeschlagen* mit einer Zeitüberschreitung | Der Kpivia-Server erreicht die Datenbank nicht: eine Firewall- oder Netzwerkregel. Fragen Sie Ihre Administration. |
| Authentifizierung fehlgeschlagen | Falscher Benutzername oder falsches Passwort, oder das Login darf sich von diesem Server aus nicht verbinden. |
| Zertifikats- oder TLS-Fehler | Dem Zertifikat der Datenbank wird nicht vertraut. Fragen Sie Ihre Administration, bevor Sie **TLS** abschwächen. |

## Kpivia die Tabellen lernen lassen: Schema-Synchronisierung

Nachdem Sie eine Quelle hinzugefügt haben, liest Kpivia deren Tabellen und Spalten. Das ist die **Schema-Synchronisierung**. Öffnen Sie die Quelle und sehen Sie sich den Status neben **Schema synchronisieren** an:

- *Synchronisiert* mit einer Anzahl von Tabellen: fertig. Öffnen Sie den Tab **Schema**, um Tabellen und Spalten zu durchsuchen.
- *Wird synchronisiert* oder *Synchronisierung eingereiht*: warten Sie einen Moment.
- *Synchronisierung fehlgeschlagen*: Die Meldung unter dem Status sagt, warum. Korrigieren Sie die Einstellungen und wählen Sie erneut **Schema synchronisieren**.

Wählen Sie **Schema synchronisieren**, sobald die Datenbank neue Tabellen oder Spalten bekommt. Die Liste der Datenquellen zeigt für jede Quelle Typ, Ort und letzte Synchronisierung.

![Die Liste der Datenquellen](../images/en/05-data-sources.png)

## Das Schema durchsuchen

Der Tab **Schema** listet jede Tabelle und Sicht mit ihren Spalten, Typen und einer ungefähren Zeilenzahl auf. Mit **Tabellen und Spalten filtern** finden Sie schnell etwas.

![Der Tab „Schema“ mit den Tabellen des Demo-Shops](../images/en/06-schema.png)

Zwei Spalten auf diesem Tab helfen allen, die die Daten nutzen:

- **Bedeutung** sagt, was eine Spalte enthält (zum Beispiel eine E-Mail-Adresse oder ein Land), damit Kpivia ein passendes Diagramm wählen kann.
- **Personenbezogene Daten** kennzeichnet Spalten, die personenbezogene Informationen enthalten. Gekennzeichnete Spalten können durch die Datenrichtlinien Ihrer Administration ausgeblendet oder maskiert werden.

Fragen Sie eine Quellenverwaltung oder die Administration, wenn eine Spalte falsch gekennzeichnet ist.

## Wer eine Datenquelle sehen kann

Datenquellen sind standardmäßig privat. Eine Quelle ist sichtbar für die Person, die sie angelegt hat, für Administratoren und für die Personen und Gruppen, denen Zugriff gewährt wurde. Zugriff auf eine Quelle bedeutet nicht, dass Sie SQL dagegen schreiben dürfen: Dafür brauchen Sie die Rolle **Editor** (siehe [SQL-Editor](sql-editor.md)). Der Query Builder arbeitet über Modelle und beachtet Ihre Datenrichtlinien, sodass Personen mit der Rolle **Analyst** Daten erkunden können, ohne rohe Tabellen zu sehen.

## Eine Quelle ändern oder löschen

- Ändern Sie Namen, Beschreibung oder Verbindung auf dem Tab **Einstellungen** und wählen Sie **Änderungen speichern**.
- **Löschen** entfernt die Quelle aus Kpivia. Die Datenbank selbst bleibt unberührt, aber Fragen und Dashboards, die die Quelle verwenden, funktionieren nicht mehr, und hochgeladene Dateien werden entfernt.
