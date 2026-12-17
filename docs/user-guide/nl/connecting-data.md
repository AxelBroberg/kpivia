# Gegevensbronnen koppelen en beheren

Een **gegevensbron** is waaruit Kpivia leest: een database, een datawarehouse of een set geüploade bestanden. Deze pagina laat zien hoe u er een toevoegt, controleert of hij werkt en hem actueel houdt. Om een spreadsheet of CSV-bestand te uploaden, zie [Bestanden uploaden](uploading-files.md).

::: tip Wat u nodig hebt
- Het recht om gegevensbronnen te beheren (de rol **Admin**, of degene die de bron heeft gemaakt). Biedt **Gegevensbronnen** geen **Gegevensbron toevoegen**, vraag dan uw beheerder.
- De verbindingsgegevens van degene die de database beheert: host, poort, databasenaam, gebruikersnaam en wachtwoord.
- Een account met **alleen-lezenrechten**. Kpivia leest alleen en voegt eigen beveiligingen toe, maar de eigen rechten van de database zijn de sterkste garantie.
:::

## Een gegevensbron toevoegen

1. Selecteer **Gegevensbronnen** in het menu en vervolgens **Gegevensbron toevoegen**.
2. Kies het **Type**. Kpivia ondersteunt PostgreSQL en compatibele databases, MySQL en MariaDB, SQL Server, Oracle, ClickHouse, Snowflake, BigQuery, Databricks, Trino, Amazon Athena en Redshift, DuckDB, SQLite en geüploade bestanden. De velden hieronder veranderen met het type.
3. Geef de bron een **Naam** die uw collega's herkennen en eventueel een **Beschrijving**.
4. Vul de verbindingsvelden in, zoals **Host**, **Poort**, **Database**, **Gebruikersnaam** en **Wachtwoord**. Clouddatawarehouses vragen om hun eigen instellingen (account, project, regio, sleutel) met een korte hint onder elk veld.
5. Laat **TLS** op *Certificaat en hostnaam controleren* staan. Kies alleen een zwakkere instelling als uw beheerder zegt dat de server geen certificaat kan bieden.
6. Selecteer **Gegevensbron toevoegen**.

![Het formulier Gegevensbron toevoegen, ingevuld voor de demowebwinkel](../images/en/04-add-data-source.png)

Het wachtwoord en andere geheimen worden versleuteld voordat ze worden opgeslagen en nooit meer getoond. Als u een bron later bewerkt, laat u het wachtwoord leeg om het opgeslagen wachtwoord te behouden.

## De verbinding controleren

Open de bron in de lijst **Gegevensbronnen**, ga naar **Instellingen** en selecteer **Verbinding testen**. Kpivia antwoordt *Verbonden in … ms* of zegt wat er misging.

| Melding | Gebruikelijke oorzaak |
| --- | --- |
| *Verbinden is mislukt* met een time-out | De server van Kpivia kan de database niet bereiken: een firewall- of netwerkregel. Vraag het uw beheerder. |
| Authenticatie mislukt | Onjuiste gebruikersnaam of onjuist wachtwoord, of het account mag mogelijk niet vanaf deze server verbinden. |
| Certificaat- of TLS-fout | Het certificaat van de database wordt niet vertrouwd. Vraag het uw beheerder voordat u **TLS** verzwakt. |

## Kpivia de tabellen laten leren: schemasynchronisatie

Nadat u een bron hebt toegevoegd, leest Kpivia de tabellen en kolommen ervan. Dit is de **schemasynchronisatie**. Open de bron en kijk naar de status naast **Schema synchroniseren**:

- *Gesynchroniseerd*, met een aantal tabellen: klaar. Open het tabblad **Schema** om tabellen en kolommen te bekijken.
- *Synchroniseren* of *Synchronisatie in wachtrij*: wacht even.
- *Synchronisatie mislukt*: de melding onder de status zegt waarom. Corrigeer de instellingen en selecteer opnieuw **Schema synchroniseren**.

Selecteer **Schema synchroniseren** wanneer de database nieuwe tabellen of kolommen krijgt. De lijst met gegevensbronnen toont per bron het type, de locatie en de laatste synchronisatie.

![De lijst met gegevensbronnen](../images/en/05-data-sources.png)

## Het schema bekijken

Het tabblad **Schema** toont elke tabel en view met zijn kolommen, typen en een geschat aantal rijen. Gebruik **Tabellen en kolommen filteren** om snel iets te vinden.

![Het tabblad Schema met de tabellen van de demowebwinkel](../images/en/06-schema.png)

Twee kolommen op dit tabblad helpen iedereen die de gegevens gebruikt:

- **Betekenis** zegt wat een kolom bevat (bijvoorbeeld een e-mailadres of een land) zodat Kpivia een geschikte grafiek kan kiezen.
- **Persoonsgegevens** markeert kolommen met persoonlijke informatie. Gemarkeerde kolommen kunnen door het gegevensbeleid van uw beheerder worden verborgen of gemaskeerd.

Vraag het een bronbeheerder of beheerder als een kolom verkeerd is gemarkeerd.

## Wie een gegevensbron kan zien

Gegevensbronnen zijn standaard privé. Een bron is zichtbaar voor wie hem heeft gemaakt, voor beheerders en voor de personen en groepen die er toegang toe hebben gekregen. Toegang tot een bron betekent niet dat u er SQL tegen mag typen: daarvoor is de rol **Editor** nodig (zie [de SQL-editor](sql-editor.md)). De querybouwer werkt via modellen en respecteert uw gegevensbeleid, dus mensen met de rol **Analyst** kunnen verkennen zonder ruwe tabellen te zien.

## Een bron wijzigen of verwijderen

- Wijzig de naam, beschrijving of verbinding op het tabblad **Instellingen** en selecteer **Wijzigingen opslaan**.
- **Verwijderen** haalt de bron uit Kpivia. De database zelf blijft ongemoeid, maar vragen en dashboards die de bron gebruiken werken niet meer en geüploade bestanden worden verwijderd.
