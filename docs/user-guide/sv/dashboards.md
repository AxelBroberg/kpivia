# Bygg och använd instrumentpaneler

En **instrumentpanel** samlar flera sparade frågor och anteckningar på en sida, med gemensamma filter, så att ett team kan titta på samma siffror. Instrumentpaneler visar aktuella data varje gång de öppnas: de sparar frågorna, inte resultaten.

::: tip Det här behöver du

- Minst en [sparad fråga](asking-questions.md#spara-fragan). Instrumentpaneler byggs av frågor.
- För att bygga eller ändra en instrumentpanel: behörighet att redigera den (du skapade den, eller den delades med dig som **Kan redigera**). För att bara titta räcker **Kan visa**.
  :::

## Skapa en instrumentpanel

1. Välj **Instrumentpaneler** i menyn och sedan **Ny instrumentpanel**.
2. Ge den ett **Namn** och välj **Ny instrumentpanel** i dialogen.

![Dialogen för en ny instrumentpanel](../images/sv/30-new-dashboard.png)

Du hamnar i redigeringsläge på en första flik som heter **Översikt**. Befintliga instrumentpaneler listas på sidan **Instrumentpaneler**.

![Listan över instrumentpaneler](../images/sv/30-dashboards.png)

## Lägg till kort

Välj **Lägg till kort** och välj:

- **Frågekort** för att visa en sparad fråga. Välj den i listan under **Välj en fråga**. Bara frågor du får öppna listas.
- **Textkort** för rubriker och förklaringar. Välj pennan, eller **Redigera text**, för att skriva i Markdown: rubriker, listor, fet och kursiv stil, kod och länkar. HTML visas som vanlig text.

Varje kort har ett handtag uppe till vänster. **Dra** i det för att flytta kortet; dra i det nedre högra hörnet för att ändra storlek. Ikonerna på ett kort duplicerar eller tar bort det, och ett frågekort har **Visa som tabell** för att se siffrorna bakom diagrammet.

Använd **Lägg till flik** för en andra sida (till exempel "Försäljning" och "Drift") och byt namn på eller ta bort en flik med fältet och knappen ovanför korten.

![En instrumentpanel i redigeringsläge med två diagram och ett textkort](../images/sv/31-dashboard-edit.png)

## Lägg till filter

Ett **filter för instrumentpanelen** avgränsar alla kort på en gång. Välj **Redigera filter** och sedan **Lägg till filter**.

1. Ge filtret ett **Namn**, till exempel "Land".
2. Välj **Typ** (text, tal, datum eller ja/nej) och hur det **Matchar**: _är_, _är inte_, _är något av_, _är inget av_, _innehåller_ eller _börjar med_ för text, och _är större än_, _är minst_, _är mellan_ och så vidare för tal och datum.
3. Under **Gäller för** väljer du **Lägg till modell** och väljer modell och fält att filtrera på. Kort från en modell utan kopplat fält filtreras inte.
4. Välj **Spara filter** och sedan **Klar**.

![Ett landsfilter som gäller för ordermodellen](../images/sv/32-dashboard-filter.png)

När du är nöjd väljer du **Spara**. Välj **Förkasta ändringar** för att kasta det du gjort sedan senaste sparning. Om någon annan har sparat instrumentpanelen under tiden säger Kpivia att du ska ladda om.

## Använd en instrumentpanel

Öppna den från **Instrumentpaneler**. Filtren visas ovanför korten: ställ in ett så uppdateras alla kort; **Rensa filter** återställer dem. Tittarnas filterval sparas inte i instrumentpanelen.

![Den färdiga instrumentpanelen](../images/sv/33-dashboard-view.png)

- **Helskärm** visar instrumentpanelen utan menyn, till exempel för ett möte.
- **TV-läge** visar den i helskärm och bläddrar själv mellan flikarna, för en väggskärm.
- **Redigera** (om du har behörighet) växlar till redigeringsläge.
- Ett kort som visar _Kortet kunde inte läsas in_ har ett problem med sin fråga; ett som säger _Du har inte åtkomst till den här frågan_ använder en fråga du inte får öppna. Fråga dess ägare eller din administratör.

### Vad händer om-parametrar

Om dina modeller deklarerar parametrar (till exempel en antagen tillväxttakt) kan den som redigerar lägga till **Vad händer om-parametrar**. Tittare flyttar ett reglage eller skriver ett värde och korten räknas om; värdena sparas inte. Använd **Återställ parametrar** för att gå tillbaka till standardvärdena.

## Inmatningsformulär och tabeller

Den som redigerar kan också lägga till ett **inmatningsformulär** eller en **redigerbar tabell** så att personer matar in tal, till exempel mål eller budgetar, som andra kort använder. Vem som får ändra data bestäms av en administratör; se administratörsdokumentationen om [inmatningstabeller](../../operations/input-tables.md) (på engelska).

## Håll koll på ändringar

Varje sparning skapar en ny version, så tidigare lägen finns kvar. Att ta bort en instrumentpanel (**Ta bort instrumentpanel**) tar också bort dess historik och går inte att ångra.

## Om något går fel

| Det du ser                                                  | Gör så här                                                                                 |
| ----------------------------------------------------------- | ------------------------------------------------------------------------------------------ |
| _Instrumentpanelen finns inte eller så har du inte åtkomst_ | Länken är fel, eller ingen har delat den med dig. Be ägaren [dela den](sharing.md).        |
| Ett kort är tomt efter filtrering                           | Ingenting matchar filtret, eller kortets modell är inte kopplad under **Redigera filter**. |
| _Någon annan har sparat den här instrumentpanelen_          | Ladda om sidan för att se deras version och gör om din ändring.                            |
| Siffrorna skiljer sig från en kollegas                      | Du kan se andra data: dina [dataprinciper](../../semantic/policies.md) gäller för dig.     |
