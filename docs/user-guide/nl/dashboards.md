# Dashboards bouwen en gebruiken

Een **dashboard** brengt meerdere opgeslagen vragen en notities samen op één pagina, met gedeelde filters, zodat een team naar dezelfde cijfers kan kijken. Dashboards tonen telkens actuele gegevens wanneer ze worden geopend: ze bewaren de vragen, niet de resultaten.

::: tip Wat u nodig hebt
- Minstens één [opgeslagen vraag](asking-questions.md#de-vraag-opslaan). Dashboards worden uit vragen opgebouwd.
- Om een dashboard te bouwen of te wijzigen: het recht om het te bewerken (u hebt het gemaakt, of het is met u gedeeld als **Mag bewerken**). Om er alleen naar te kijken volstaat **Mag bekijken**.
:::

## Een dashboard maken

1. Selecteer **Dashboards** in het menu en vervolgens **Nieuw dashboard**.
2. Geef het een **Naam** en selecteer **Nieuw dashboard** in het dialoogvenster.

![Het dialoogvenster voor een nieuw dashboard](../images/en/30-new-dashboard.png)

U komt in de bewerkingsmodus uit op een eerste tabblad met de naam **Overzicht**. Bestaande dashboards staan in de lijst op de pagina **Dashboards**.

![De lijst met dashboards](../images/en/30-dashboards.png)

## Kaarten toevoegen

Selecteer **Kaart toevoegen** en kies:

- **Vraagkaart** om een opgeslagen vraag te tonen. Kies de vraag in de lijst onder **Kies een vraag**. Alleen vragen die u mag openen staan in de lijst.
- **Tekstkaart** voor kopjes en toelichting. Selecteer het potlood, of **Tekst bewerken**, om in Markdown te schrijven: kopjes, lijsten, vet, cursief, code en links. HTML wordt als gewone tekst getoond.

Elke kaart heeft linksboven een handvat. **Sleep** het om de kaart te verplaatsen; sleep de hoek rechtsonder om het formaat te wijzigen. Met de pictogrammen op een kaart dupliceert of verwijdert u haar, en een vraagkaart heeft **Als tabel tonen** om de getallen achter de grafiek te zien.

Gebruik **Tabblad toevoegen** voor een tweede pagina (bijvoorbeeld "Verkoop" en "Operatie") en hernoem of verwijder een tabblad met het veld en de knop boven de kaarten.

![Een dashboard in bewerkingsmodus met twee grafieken en een tekstkaart](../images/en/31-dashboard-edit.png)

## Filters toevoegen

Een **dashboardfilter** beperkt alle kaarten tegelijk. Selecteer **Filters bewerken** en vervolgens **Filter toevoegen**.

1. Geef het filter een **Naam**, bijvoorbeeld "Land".
2. Kies het **Type** (tekst, getal, datum of ja/nee) en hoe het filter **Komt overeen**: *is*, *is niet*, *is een van*, *is geen van*, *bevat* of *begint met* voor tekst, en *is groter dan*, *is minstens*, *ligt tussen* enzovoort voor getallen en datums.
3. Selecteer onder **Geldt voor** **Model toevoegen** en kies het model en het veld waarop gefilterd wordt. Kaarten die afkomstig zijn van een model zonder gekoppeld veld blijven ongefilterd.
4. Selecteer **Filter opslaan** en vervolgens **Klaar**.

![Een landfilter toevoegen dat geldt voor het ordermodel](../images/en/32-dashboard-filter.png)

Bent u tevreden, selecteer dan **Opslaan**. Selecteer **Wijzigingen negeren** om weg te gooien wat u sinds de laatste keer opslaan hebt gedaan. Als iemand anders het dashboard intussen heeft opgeslagen, meldt Kpivia dat u opnieuw moet laden.

## Een dashboard gebruiken

Open het via **Dashboards**. Boven de kaarten verschijnen filters: stel er een in en alle kaarten worden bijgewerkt; **Filters wissen** herstelt ze. De filterkeuzes van kijkers worden niet in het dashboard opgeslagen.

![Het voltooide dashboard](../images/en/33-dashboard-view.png)

- **Volledig scherm** toont het dashboard zonder menu, voor een vergadering.
- **Tv-modus** toont het schermvullend en bladert vanzelf door de tabbladen, voor een wandscherm.
- **Bewerken** (als u het recht hebt) schakelt over naar de bewerkingsmodus.
- Een kaart met *Deze kaart kon niet worden geladen* heeft een probleem met haar vraag; een kaart met *U hebt geen toegang tot deze vraag* gebruikt een vraag die u niet mag openen. Vraag het de eigenaar of uw beheerder.

### Wat-als-parameters

Declareren uw modellen parameters (bijvoorbeeld een aangenomen groeipercentage), dan kan een dashboardeditor **Wat-als-parameters** toevoegen. Kijkers verschuiven een schuifregelaar of typen een waarde en de kaarten worden herberekend; de waarden worden niet opgeslagen. Met **Parameters herstellen** keert u terug naar de standaardwaarden.

## Invoerformulieren en -tabellen

Editors kunnen ook een **invoerformulier** of een **bewerkbare tabel** toevoegen, zodat mensen getallen invoeren, zoals doelen of budgetten, die andere kaarten gebruiken. Wie de gegevens mag wijzigen, bepaalt een beheerder; zie de beheerdocumentatie over [invoertabellen](../../operations/input-tables.md).

## Wijzigingen bijhouden

Elke keer opslaan maakt een nieuwe versie, zodat eerdere toestanden bewaard blijven. Een dashboard verwijderen (**Dashboard verwijderen**) verwijdert ook de geschiedenis en kan niet ongedaan worden gemaakt.

## Als er iets misgaat

| Wat u ziet | Wat u doet |
| --- | --- |
| *Dit dashboard bestaat niet of u kunt het niet openen* | De link is onjuist, of niemand heeft het met u gedeeld. Vraag de eigenaar het te [delen](sharing.md). |
| Een kaart is leeg na het filteren | Niets voldoet aan het filter, of het model van de kaart is niet gekoppeld in **Filters bewerken**. |
| *Iemand anders heeft dit dashboard opgeslagen* | Laad de pagina opnieuw om hun versie te zien en voer uw wijziging opnieuw uit. |
| Cijfers wijken af van die van een collega | U ziet mogelijk andere gegevens: uw [gegevensbeleid](../../semantic/policies.md) geldt voor u. |
