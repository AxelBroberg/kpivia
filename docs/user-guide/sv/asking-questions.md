# Ställ frågor med frågebyggaren

Med frågebyggaren ställer du frågor till dina data genom att välja, inte skriva. Du väljer **mått** (vad som ska räknas eller summeras), **grupperingar** (hur det ska delas upp) och **filter** (vilka rader som ska vara med), och Kpivia ritar diagrammet. Det krävs en [modell](concepts.md#modell) som beskriver data; är listan **Mått** tom ber du en kollega med redigeringsrollen skapa en, eller använder [SQL-redigeraren](sql-editor.md).

::: tip Det här behöver du
Rollen **Analyst** eller högre, och minst en modell.
:::

## Bygg en fråga

1. Välj **Utforska** och sedan **Öppna frågebyggaren**.
2. Under **Mått** kryssar du i ett eller flera, till exempel **Revenue** (intäkter).
3. Under **Gruppera efter** väljer du ett fält i **Lägg till gruppering…**, till exempel **Order date** (orderdatum).
4. Diagrammet uppdateras vid varje ändring. Ingen "Kör"-knapp behövs.

![Frågebyggaren visar intäkter per månad](../images/sv/08-query-builder.png)

Raden ovanför diagrammet säger hur många rader som kom tillbaka och hur lång tid det tog. Välj **Visa som tabell** för att se siffrorna i stället för diagrammet.

### Datum: välj tidsenhet

När du grupperar efter ett datum väljer en lista bredvid tidsenheten: sekund, minut, timme, dag, vecka, månad, kvartal eller år. **Exakt värde** håller varje tidsstämpel för sig. Månad är standard eftersom det fungerar bra i diagram.

### Fler än en gruppering

Lägg till en andra gruppering, till exempel **Sales channel** efter **Order date**, för att dela upp varje månad i linjer eller staplar per kanal. Ta bort en gruppering med dess **×**.

## Filtrera

1. Välj **Lägg till filter**.
2. Välj **Fält att filtrera på**, ett villkor och ett värde.
3. Välj **Lägg till filter** igen för fler. Alla filter gäller samtidigt.

Villkoren är _är_, _är inte_, _är något av_, _är inget av_, _är större än_, _är minst_, _är mindre än_, _är högst_, _är mellan_, _innehåller_, _innehåller inte_, _börjar med_, _är tomt_ och _är inte tomt_. För "är något av" skiljer du värdena åt med kommatecken.

## Sortera och begränsa

Under **Sortering och gräns** väljer du **Sortera efter** ett mått eller en gruppering och riktning, **Hög till låg** eller **Låg till hög**. **Högsta antal rader** begränsar hur många rader som returneras; standard är 1000.

![Frågebyggaren med landsfilter och sortering efter intäkter](../images/sv/12-builder-filter.png)

## Välj diagram

Kpivia väljer ett diagram som passar resultatets form (**Automatiskt diagram**). Vill du välja själv öppnar du listan **Diagramtyp**: tabell, pivottabell, stapel, linje, yta, kombinerat, cirkel, punkt, nyckeltal, mätare, tratt, värmekarta, karta, Sankey, vattenfall eller trädkarta. Bara typer som passar ditt resultat är användbara; prova en annan om diagrammet ser tomt ut.

## Borra i ett värde

När resultatet är grupperat visas kontrollen **Borra i detta …** under diagrammet. Välj ett värde i den första grupperingen, välj ett fält under **och dela upp efter** och välj **Borra**. Frågebyggaren filtrerar då på värdet och grupperar efter det nya fältet. Det är ett snabbt sätt att svara på "varför gick mars upp?" utan att bygga om frågan.

## Spara frågan

Välj **Spara fråga**, ge den ett namn och spara. Frågan behåller sina mått, grupperingar, filter och diagraminställningar, inte siffrorna, så den är alltid aktuell. Den är privat för dig tills du flyttar den till en [samling](concepts.md#samling). Se [Kom igång](getting-started.md#spara-fragan).

![Dialogrutan för att spara en fråga](../images/sv/09-save-question.png)

## Om något går fel

| Det du ser                          | Gör så här                                                                             |
| ----------------------------------- | -------------------------------------------------------------------------------------- |
| _Inga modeller att utforska ännu_   | En modell saknas. Fråga en redigerare, eller använd SQL-redigeraren.                   |
| _Välj något för att se ett diagram_ | Välj minst ett mått eller en gruppering.                                               |
| Diagrammet är tomt                  | Ett filter kan utesluta allt. Ta bort filter ett i taget.                              |
| _Radgränsen nåddes_                 | Resultatet kapades vid **Högsta antal rader**. Lägg till ett filter eller höj gränsen. |
| Ett fält du väntar dig saknas       | Det kan vara dolt av en dataprincip eller saknas i modellen. Fråga din administratör.  |
