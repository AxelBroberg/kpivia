# Gegevens verzamelen en goedkeuren met apps

Een **data-app** is een set pagina's die grafieken en tabellen combineert met formulieren en een **goedkeuringsproces**. Mensen dienen getallen in, zoals budgetten of prognoses, een goedkeurder accepteert of wijst ze af en Kpivia houdt een spoor bij van wie wat heeft gedaan. Andere vragen en dashboards kunnen daarna de goedgekeurde getallen gebruiken.

::: tip Wat u nodig hebt
- Om een app te gebruiken: toegang ertoe (hij is met u gedeeld of u hebt hem gemaakt). Wat u ziet, hangt af van uw rol: wie de app heeft gebouwd, bepaalt welke pagina's, kaarten en acties elke rol krijgt. Een ontbrekende knop betekent meestal dat uw rol die niet bevat.
- Om een app te bouwen of te wijzigen: bewerkingstoegang. Apps worden momenteel als tekst (JSON) gedefinieerd; vraag een beheerder of analist er een in te stellen, of zie de [beheergids](../../operations/data-apps.md).
:::

## Gegevens invoeren

Gegevens komen meestal in een **invoertabel**, een tabel die Kpivia beheert en die los staat van uw bronsystemen. Wie hem mag wijzigen, bepaalt een beheerder. Apps en [dashboards](dashboards.md) kunnen een **invoerformulier** tonen (één rij invullen) of een **bewerkbare tabel** (rijen ter plekke wijzigen). Wijzigingen worden opgeslagen met uw naam en tijd, en andere vragen en grafieken kunnen de tabel lezen zoals alle andere gegevens.

## Een app openen

Selecteer **Apps** in het menu en open er een. Een app heeft een of meer **Pagina’s**; ziet u **Niets om te tonen**, dan wordt geen van de pagina's aan uw rol getoond. Pagina's bevatten kaarten zoals een dashboard: grafieken, tabellen, formulieren en een lijst met verzoeken.

## Om goedkeuring vragen

Als de app een goedkeuringsproces heeft:

1. Kies onder **Om goedkeuring vragen** een **Rij** en dien die in. Een rij kan maar één openstaand verzoek tegelijk hebben.
2. Het verzoek is **In behandeling** totdat een goedkeurder beslist. Daarna toont het **Goedgekeurd** of **Afgewezen**.
3. Een goedkeurder keurt het goed of wijst het af en moet mogelijk een opmerking toevoegen. De namen van de knoppen worden gekozen door wie de app heeft gebouwd. U kunt nooit zelf beslissen over een verzoek dat u zelf hebt ingediend.
4. Iedereen die de app dat toestaat, kan een **Opmerking** toevoegen of het verzoek aan een collega **Toewijzen**.

Selecteer **Het spoor tonen** bij een verzoek om elke stap te zien: wie het **Ingediend**, **Goedgekeurd**, **Afgewezen**, van een **Opmerking geplaatst** of **Toegewezen** heeft, en wanneer. Het spoor kan niet worden bewerkt of verwijderd, waardoor het bruikbaar is als bewijs.

::: warning Opmerkingen blijven bewaard
Opmerkingen blijven bij het spoor. Zet er geen persoonlijke of geheime informatie in.
:::

## Meldingen naar andere systemen

Een app kan een webadres (een webhook) aanroepen wanneer er een actie plaatsvindt, bijvoorbeeld om in een chatkanaal te posten. Dat wordt ingesteld door wie de app bouwt; het bericht bevat alleen identificatoren, nooit rijwaarden of opmerkingen.

## Problemen oplossen

**Ik zie de app, een pagina of een knop niet.** Uw rol bevat die mogelijk niet, of de app is niet met u gedeeld. Vraag het de eigenaar.

**Ik kan de tabel niet wijzigen.** Voor het bewerken van een invoertabel is een aparte toekenning door een beheerder nodig.

**Indienen wordt geweigerd.** De rij heeft mogelijk al een openstaand verzoek, of u mag er niet voor indienen.
