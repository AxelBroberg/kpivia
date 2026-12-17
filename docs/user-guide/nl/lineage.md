# Zien waar gegevens vandaan komen met herkomst

**Herkomst** laat zien hoe dingen in Kpivia samenhangen: welke gegevensbronnen welke modellen voeden, welke vragen die modellen gebruiken, en welke dashboards, meldingen en rapporten die vragen tonen. Gebruik het om twee alledaagse vragen te beantwoorden: "Waar komt dit getal vandaan?" en "Wat gaat er stuk als ik dit wijzig?"

::: tip Wat u nodig hebt
- Toegang tot de objecten die u wilt bekijken. Herkomst toont alleen wat u mag openen, dus iets wat u niet kunt zien, verschijnt nooit. Dat betekent dat de lijst van dingen die door een wijziging worden geraakt langer kan zijn dan wat u ziet.
:::

## De herkomstpagina openen

Selecteer **Herkomst** in het menu. De pagina tekent een grafiek van gegevensbronnen tot dashboards, en u kunt die verfijnen:

- Gebruik **Objecten zoeken** om een gegevensbron, tabel, model, vraag, dashboard of extract op naam te vinden.
- Gebruik het soortfilter (**Alle**, of één soort zoals **Vraag**) om u op één type object te richten.
- Kies een object om erop in te zoomen. Selecteer **Alle objecten** om terug te gaan naar het hele plaatje.

Doorgetrokken lijnen zijn exact. Gestippelde lijnen komen voort uit het lezen van opgeslagen SQL en zijn naar beste vermogen bepaald, getoond met een percentage **Naar beste vermogen**: ze kunnen onvolledig of onjuist zijn, omdat met de hand geschreven SQL moeilijk volledig te analyseren is.

## Waar komt dit vandaan?

Selecteer een object, bijvoorbeeld de vraag van een dashboardkaart. Er verschijnen twee lijsten:

- **Hangt af van**: alles stroomopwaarts, zoals het model, de tabel en de gegevensbron erachter.
- **Gebruikt door**: alles stroomafwaarts dat het gebruikt, zoals dashboards, meldingen en rapporten.

Onder **Gevolgen van een wijziging** ziet u alles wat u kunt openen en dat zou worden geraakt als het object wijzigt, met het aantal stappen ertussen.

## Vertrouwenssignalen

Objecten kunnen labels dragen die zeggen of u erop kunt vertrouwen:

- **Gecertificeerd**: een eigenaar staat in voor dit model.
- **Verouderd**: het wordt uitgefaseerd. Inhoud die erop is gebouwd toont **Gebouwd op verouderd**, zodat eigenaren weten dat ze moeten overstappen.
- **Verouderde gegevens**: de gegevens kunnen oud zijn, bijvoorbeeld omdat een vernieuwing blijft mislukken (**Verouderd: vernieuwen mislukt**), de gegevens ouder zijn dan toegestaan (**Verouderd: gegevens te oud**), ze nooit zijn geladen, of vragen worden beantwoord vanuit een verouderd extract. Inhoud die erop is gebouwd toont **Gebouwd op verouderde gegevens**. Zie [extracten](extracts.md) om vernieuwingen te herstellen.

Elk object toont ook zijn **Eigenaar**, wanneer zijn gegevens **laatst zijn geladen** en wanneer het **laatst is gewijzigd**.

## Voordat u een model wijzigt

Mag u modellen bewerken, dan toont opslaan van een wijziging die andere inhoud kan breken eerst **Deze wijziging raakt andere inhoud**. Het toont **Wat er verandert** (bijvoorbeeld een veld dat is **verwijderd**, waarvan de **betekenis gewijzigd** is, of waarvan de **bron gewijzigd** is) en de inhoud die u kunt zien en die ervan afhangt, met de eigenaren.

- Selecteer **Terug** om de wijziging te heroverwegen.
- Selecteer **Toch opslaan** als het de bedoeling is. De eigenaren van de geraakte vragen, dashboards, meldingen en rapporten krijgen dan een e-mail, elk alleen over hun eigen inhoud (als e-mail op uw server is ingesteld).

Beheerders kunnen brekende wijzigingen aan gecertificeerde modellen ook helemaal verbieden. Zegt de pagina dat een model gecertificeerd is en brekende wijzigingen niet zijn toegestaan, verwijder dan de certificering of vermijd de brekende wijziging.

## Problemen oplossen

**De pagina zegt Nog niets om te tonen.** Koppel een gegevensbron en sla modellen, vragen of dashboards op; herkomst verschijnt zodra ze samen worden gebruikt.

**Object niet gevonden.** Het bestaat niet meer of u hebt er geen toegang toe.

**Een afhankelijkheid ontbreekt.** Gestippelde lijnen (naar beste vermogen) kunnen dingen missen in met de hand geschreven SQL. Vraag het de eigenaar van de vraag, of bouw haar met de [querybouwer](asking-questions.md), die exacte koppelingen geeft.
