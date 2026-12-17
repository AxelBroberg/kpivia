# Vragen snel maken met extracten

Een **extract** is een kopie van een tabel of een semantisch model die Kpivia volgens een planning actueel houdt. Vragen die de kopie kunnen gebruiken, antwoorden snel en belasten uw bronsysteem niet. Dit hoofdstuk legt uit wanneer dat de moeite waard is, hoe u het instelt en hoe u ziet hoe actueel de cijfers zijn.

::: tip Wat u nodig hebt
- Om extracten en hun actualiteit te zien: de rol **Analyst**, **Editor** of **Admin** en toegang tot de gegevensbron.
- Om extracten te maken, te wijzigen, te vernieuwen of te verwijderen, en om de modus van een gegevensbron te wijzigen: de rol **Admin** (het recht `extracts.manage`) en beheerrechten op de gegevensbron.
- Een beheerder moet extractopslag op de server hebben ingesteld. Ziet u een melding dat extractopslag niet is geconfigureerd, vraag het dan uw beheerder (`KPIVIA_EXTRACTS_DIR` in de [beheergids](../../operations/extracts.md)).
:::

## Live of extract?

Standaard wordt elke vraag **live** uitgevoerd: Kpivia stuurt de query elke keer naar de gegevensbron. Dat is altijd actueel, maar een grote tabel of een traag extern systeem kan grafieken en dashboards traag laten aanvoelen.

| | Live | Extract |
| --- | --- | --- |
| De cijfers zijn | actueel | zo oud als de laatste vernieuwing |
| Snelheid | hangt af van de bron | snel, na een kleine vaste opstartkost |
| Belasting van de bron | elke query | één leesactie per vernieuwing |
| Geschikt voor | kleine tabellen, gegevens die nu exact moeten zijn | grote tabellen, externe of drukke bronnen, dashboards die veel mensen openen |

Extracten lonen op grote tabellen en op externe of zwaar gebruikte bronnen. Op een kleine tabel in een snelle database kan een live query even snel zijn, dus is er niets te winnen.

Twee beperkingen zijn goed om te weten:

- Alleen vragen die met de [querybouwer](asking-questions.md) op een semantisch model zijn gebouwd, kunnen een extract gebruiken. **SQL die u zelf schrijft, wordt altijd live uitgevoerd.**
- Een vraag die meerdere modellen combineert, of een model met ruwe SQL in zijn velden gebruikt, wordt ook live uitgevoerd.

## Een extract maken

1. Selecteer **Extracten** in het menu en vervolgens **Nieuw extract**.
2. Geef het een **Naam**.
3. Kies de **Bron**: een **Tabel** in een gegevensbron, of een **Semantisch model**. Een model kopiëren is de gemakkelijkste manier om de vragen te versnellen die mensen in de querybouwer bouwen.
4. Stel de **Planning (cron)** in, bijvoorbeeld `0 * * * *` voor elk uur, en de **Tijdzone**.
5. Stel **Maximale veroudering (minuten)** in: hoe oud de kopie mag worden voordat vragen haar in de modus **Automatisch** niet meer gebruiken.
6. Selecteer **Extract maken**.

![Het dialoogvenster voor een nieuw extract](../images/en/50-new-extract.png)

Onder **Vernieuwingsstrategie** kunt u **Volledige vernieuwing** laten staan (elke keer alles kopiëren). Voor tabellen die alleen groeien leest **Toevoegen** alleen de nieuwe rijen na een **Watermerkkolom** (een datum of een steeds oplopend getal), en **Upsert** werkt ook gewijzigde rijen bij via de sleutel. Ze zijn sneller voor zeer grote tabellen. Optionele velden beperken welke **Kolommen** en rijen (**Filter**) worden gekopieerd, en de grootte- en bewaarlimieten beschermen de schijfruimte van de server.

De pagina **Extracten** toont elke kopie met haar status, grootte, en laatste en volgende vernieuwing. Met de pictogrammen op een rij bewerkt, vernieuwt (**Nu vernieuwen**), pauzeert of verwijdert u het extract. Selecteer **Nu vernieuwen** nadat u er een hebt gemaakt om het direct te vullen.

![De lijst met extracten](../images/en/51-extracts.png)

Mislukt een vernieuwing, dan blijft de oude kopie in gebruik en toont de status **Mislukt** met het aantal mislukkingen op rij. Kpivia probeert het opnieuw met een toenemende vertraging.

## Een modus kiezen voor de gegevensbron

Een extract wordt alleen gebruikt als de gegevensbron dat te horen krijgt. Open **Gegevensbronnen**, selecteer de bron en zoek op het tabblad **Instellingen** **Queryversnelling** en **Extractmodus**:

- **Live**: altijd de gegevensbron bevragen (de standaard).
- **Extract**: alleen extracten gebruiken die recent genoeg zijn; anders mislukt de vraag in plaats van oude cijfers te tonen.
- **Automatisch**: een extract gebruiken wanneer het recent genoeg is en de vraag dekt, en anders terugvallen op de live bron. Dit is de beste keuze voor de meeste teams.

![Extractmodus op een gegevensbron](../images/en/52-extract-mode.png)

Een modus die op één model is ingesteld, heeft voorrang op de modus van de gegevensbron.

## Zien hoe actueel de cijfers zijn

Komt een resultaat uit een extract, dan zegt een label dat:

- **Extract, per …** naast het aantal rijen in de querybouwer, met het moment waarop de kopie is genomen.
- **Gegevens vernieuwen** vraagt direct om een nieuwe vernieuwing, als u extracten mag beheren.
- Dashboards tonen dezelfde actualiteit, zodat iedereen weet hoe actueel de pagina is.

![Een resultaat dat uit een extract komt](../images/en/53-extract-freshness.png)

Resultaten zonder label kwamen live uit de bron. De pagina Extracten toont **Gegevens van …** bij elke kopie. Herkomst en de catalogus markeren gegevens als **Verouderde gegevens** wanneer een vernieuwing mislukt of achterloopt.

## Problemen oplossen

**De cijfers lijken oud.** Controleer of het label **Extract, per …** zegt. Selecteer **Gegevens vernieuwen**, of wacht op de volgende geplande vernieuwing. Hebt u exacte cijfers nodig, zet de bron dan op **Live** of schrijf een SQL-vraag.

**Een vraag is nog steeds traag.** Mogelijk wordt ze live uitgevoerd. SQL-vragen, vragen over meerdere modellen en bronnen in de modus **Live** gebruiken geen extracten. Controleer de modus van de gegevensbron en of een extract het model of de tabel dekt.

**Het extract toont Mislukt.** Open de rij: daar staat hoeveel vernieuwingen op rij zijn mislukt. Veelvoorkomende oorzaken zijn een bron die niet beschikbaar is, een gewijzigde tabel, of een filter dat plotseling veel minder rijen oplevert dan eerst (Kpivia weigert een kopie die verdacht krimpt). Verhelp de oorzaak en selecteer **Nu vernieuwen**; de oude kopie blijft intussen in gebruik. Vraag uw beheerder het serverlogboek te controleren voor details.

**Een vernieuwing blijft hangen.** Gebruik het annuleerpictogram op de rij; een lopende vernieuwing stopt binnen enkele seconden.

**U ziet Extracten of Nieuw extract niet.** Uw rol mist het recht. Vraag het een beheerder.

## Andere manieren om vragen snel te houden

- Vraag om minder rijen: voeg filters toe en gebruik de rijlimiet in de [querybouwer](asking-questions.md).
- Groepeer per maand of week in plaats van per dag of per afzonderlijk record als u alleen een trend nodig hebt.
- Gebruik op dashboards minder kaarten per tabblad; elke kaart voert haar eigen vraag uit.
- Herhaalde vragen worden korte tijd in een cache bewaard, dus een tweede blik is meestal direct.
- [Upload](uploading-files.md) bij zware bestanden alleen de kolommen die u nodig hebt.
