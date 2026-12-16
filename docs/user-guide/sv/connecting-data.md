# Anslut och hantera datakällor

En **datakälla** är det Kpivia läser från: en databas, ett datalager eller en uppsättning uppladdade filer. Den här sidan visar hur du lägger till en, kontrollerar att den fungerar och håller den aktuell. Hur du laddar upp ett kalkylblad eller en CSV-fil beskrivs under [Ladda upp filer](uploading-files.md).

::: tip Det här behöver du

- Behörighet att hantera datakällor (rollen **Admin**, eller den som skapade källan). Om **Datakällor** inte erbjuder **Lägg till datakälla** ber du din administratör.
- Anslutningsuppgifterna från den som driver databasen: värd, port, databasnamn, användarnamn och lösenord.
- Ett konto med **enbart läsrättigheter**. Kpivia läser bara och lägger egna skydd ovanpå, men databasens egna behörigheter är den starkaste garantin.
  :::

## Lägg till en datakälla

1. Välj **Datakällor** i menyn och sedan **Lägg till datakälla**.
2. Välj **Typ**. Kpivia stöder PostgreSQL och kompatibla databaser, MySQL och MariaDB, SQL Server, Oracle, ClickHouse, Snowflake, BigQuery, Databricks, Trino, Amazon Athena och Redshift, DuckDB, SQLite samt uppladdade filer. Fälten nedanför ändras med typen.
3. Ge källan ett **Namn** som kollegorna känner igen, och gärna en **Beskrivning**.
4. Fyll i anslutningsfälten, till exempel **Värd**, **Port**, **Databas**, **Användarnamn** och **Lösenord**. Molnlager frågar efter egna inställningar (konto, projekt, region, nyckel) med en kort ledtext under varje fält.
5. Låt **TLS** stå på _Verifiera certifikat och värdnamn_. Välj en svagare inställning bara om din administratör säger att servern inte kan visa upp ett certifikat.
6. Välj **Lägg till datakälla**.

![Formuläret Lägg till en datakälla ifyllt för demobutiken](../images/sv/04-add-data-source.png)

Lösenord och andra hemligheter krypteras innan de sparas och visas aldrig igen. När du ändrar en källa senare låter du lösenordsfältet vara tomt för att behålla det sparade.

## Kontrollera anslutningen

Öppna källan i listan **Datakällor**, gå till **Inställningar** och välj **Testa anslutningen**. Kpivia svarar _Ansluten på … ms_ eller berättar vad som gick fel.

| Meddelande                         | Vanlig orsak                                                                                  |
| ---------------------------------- | --------------------------------------------------------------------------------------------- |
| _Kunde inte ansluta_ med tidsgräns | Kpivias server når inte databasen: en brandvägg eller nätverksregel. Fråga din administratör. |
| Autentiseringen misslyckades       | Fel användarnamn eller lösenord, eller så får kontot inte ansluta från den här servern.       |
| Certifikat- eller TLS-fel          | Databasens certifikat är inte betrott. Fråga din administratör innan du försvagar **TLS**.    |

## Låt Kpivia lära sig tabellerna: schemasynk

När du har lagt till en källa läser Kpivia dess tabeller och kolumner. Det kallas **schemasynk**. Öppna källan och titta på statusen bredvid **Synka schemat**:

- _Synkad_, med ett antal tabeller: klart. Öppna fliken **Schema** för att bläddra bland tabeller och kolumner.
- _Synkar_ eller _Synk i kö_: vänta en stund.
- _Synken misslyckades_: meddelandet under statusen säger varför. Rätta inställningarna och välj **Synka schemat** igen.

Välj **Synka schemat** varje gång databasen får nya tabeller eller kolumner. Listan över datakällor visar varje källas typ, plats och senaste synk.

![Listan över datakällor](../images/sv/05-data-sources.png)

## Bläddra i schemat

Fliken **Schema** listar varje tabell och vy med kolumner, typer och ett ungefärligt antal rader. Använd **Filtrera tabeller och kolumner** för att hitta snabbt.

![Schemafliken med demobutikens tabeller](../images/sv/06-schema.png)

Två kolumner på fliken hjälper alla som använder data:

- **Betydelse** säger vad en kolumn innehåller (till exempel en e-postadress eller ett land) så att Kpivia kan välja ett passande diagram.
- **Personuppgifter** markerar kolumner med personlig information. Markerade kolumner kan döljas eller maskeras av din administratörs dataprinciper.

Fråga en källansvarig eller administratör om en kolumn är fel markerad.

## Vem kan se en datakälla

Datakällor är privata som standard. En källa syns för den som skapade den, för administratörer och för de personer och grupper som fått åtkomst. Åtkomst till en källa betyder inte att du får skriva SQL mot den: det kräver rollen **Editor** (se [SQL-redigeraren](sql-editor.md)). Frågebyggaren arbetar via modeller och följer dina dataprinciper, så personer med rollen **Analyst** kan utforska utan att se råa tabeller.

## Ändra eller ta bort en källa

- Ändra namn, beskrivning eller anslutning under **Inställningar** och välj **Spara ändringar**.
- **Ta bort** tar bort källan från Kpivia. Själva databasen rörs inte, men frågor och instrumentpaneler som använder källan slutar fungera, och uppladdade filer tas bort.
