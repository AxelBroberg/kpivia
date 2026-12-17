# Belangrijkste begrippen

Een paar woorden komen overal in Kpivia terug. Deze pagina legt ze uit in de volgorde waarin u ze tegenkomt.

## Gegevensbron

Een **gegevensbron** is een database of een set bestanden die Kpivia kan lezen, bijvoorbeeld de PostgreSQL-database van uw bedrijf of een geüploade spreadsheet. Kpivia leest alleen en wijzigt uw gegevens nooit. Gegevensbronnen worden toegevoegd door mensen met het juiste recht, meestal een beheerder. Alle anderen zien alleen wat ze mogen zien.

## Model

Een **model** beschrijft een tabel in bedrijfstaal. Het geeft aan op welke kolommen u kunt **groeperen** (bijvoorbeeld land, orderdatum of verkoopkanaal) en welke getallen u kunt **optellen** (bijvoorbeeld omzet of aantal orders). Omdat een model één keer wordt gedefinieerd, betekent "omzet" in elke grafiek, elk dashboard en elke melding hetzelfde.

U kiest uit de velden van het model in de querybouwer. Zijn er nog geen modellen, vraag dan een collega met de editorrol er een te maken, of gebruik intussen de SQL-editor.

## Vraag

Een **vraag** is één opgeslagen query met de bijbehorende grafiekinstellingen: "Omzet per maand", "Orders per verkoopkanaal". Ze slaat op hoe het antwoord wordt opgehaald, niet het antwoord zelf, dus ze is altijd actueel wanneer u haar opent. U stelt vragen in de **querybouwer** (aanklikken) of de **SQL-editor** (voor wie SQL schrijft).

## Verzameling

Een **verzameling** is een map voor vragen en dashboards. Verzamelingen bepalen ook wie de inhoud mag zien. Een vraag die zonder verzameling wordt opgeslagen, is privé voor u (en beheerders) totdat u haar naar een verzameling verplaatst.

## Dashboard

Een **dashboard** zet meerdere vragen op één pagina, met gedeelde filters, zodat een team de cijfers waar het om geeft samen kan bekijken.

## Waar vindt u wat

| Waar | Wat u daar doet |
| --- | --- |
| **Start** | De drie stappen om aan de slag te gaan bekijken. |
| **Documenten** | Vragen stellen met de querybouwer of de SQL-editor en de resultaten vormgeven als tabellen, grafieken en getallen. |
| **Dashboards** | Dashboards openen en bouwen. |
| **Verzamelingen** | Opgeslagen vragen en dashboards vinden. |
| **Planningen** | Rapporten en meldingen die naar u worden verstuurd. |
| **Gegevensbronnen** | Bekijken en toevoegen wat Kpivia kan bevragen. |
| **Modellen** | Velden en metrieken voor de querybouwer definiëren. |
