# Viktiga begrepp

Några ord återkommer genom hela Kpivia. Den här sidan förklarar dem i den ordning du möter dem.

## Datakälla

En **datakälla** är en databas eller en uppsättning filer som Kpivia kan läsa, till exempel företagets PostgreSQL-databas eller ett uppladdat kalkylblad. Kpivia läser bara och ändrar aldrig dina data. Datakällor läggs till av personer med rätt behörighet, oftast en administratör. Alla andra ser bara det de får se.

## Modell

En **modell** beskriver en tabell med affärsord. Den säger vilka kolumner du kan **gruppera efter** (till exempel land, orderdatum eller försäljningskanal) och vilka tal du kan **summera** (till exempel intäkter eller antal ordrar). Eftersom en modell definieras en gång betyder "intäkter" samma sak i varje diagram, varje instrumentpanel och varje larm.

Du väljer bland modellens fält i frågebyggaren. Om det inte finns några modeller än kan du be en kollega med redigeringsrollen att skapa en, eller använda SQL-redigeraren under tiden.

## Fråga

En **fråga** är en sparad sökning med sina diagraminställningar: "Intäkter per månad", "Ordrar per försäljningskanal". Den sparar hur svaret tas fram, inte själva svaret, så den är alltid aktuell när du öppnar den. Du ställer frågor i **frågebyggaren** (klicka och välj) eller **SQL-redigeraren** (för dig som skriver SQL).

## Samling

En **samling** är en mapp för frågor och instrumentpaneler. Samlingar styr också vem som får se innehållet. En fråga som sparas utan samling är privat för dig (och administratörer) tills du flyttar den till en samling.

## Instrumentpanel

En **instrumentpanel** ordnar flera frågor på en sida, med gemensamma filter, så att ett team kan se sina viktiga siffror tillsammans.

## Var finns vad

| Var                   | Vad du gör där                                          |
| --------------------- | ------------------------------------------------------- |
| **Hem**               | Se de tre stegen för att komma igång.                   |
| **Utforska**          | Ställ en fråga med frågebyggaren eller SQL-redigeraren. |
| **Instrumentpaneler** | Öppna och bygg instrumentpaneler.                       |
| **Samlingar**         | Hitta sparade frågor och instrumentpaneler.             |
| **Scheman**           | Rapporter och larm som skickas till dig.                |
| **Datakällor**        | Se och lägg till det Kpivia kan fråga.                  |
| **Modeller**          | Definiera fält och nyckeltal för frågebyggaren.         |
