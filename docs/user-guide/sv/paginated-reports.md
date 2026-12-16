# Sidindelade rapporter

En **sidindelad rapport** är ett utskriftsklart dokument: rubrik, sidhuvuden och sidfötter, rader grupperade med delsummor, sidnummer och totaler. Använd den för fakturor, kontoutdrag, listor du ger till en kund eller allt som ska se likadant ut på papper som på skärmen. Du utformar den en gång och Kpivia fyller den med de data du får se. Den gör samma jobb som rapportdesignern i äldre rapportverktyg, med Kpivias egen layout.

::: tip Det här behöver du

- En datamodell i det semantiska lagret att hämta raderna från (se [Ställ frågor med frågebyggaren](asking-questions.md)).
- För att ladda ner eller skicka en rapport som fil behöver du behörighet att exportera data.
  :::

## Skapa en rapport

1. Välj **Rapporter** i menyn och sedan **Ny rapport**.
2. Under **Data** väljer du mått, grupperingar och filter med samma kontroller som i frågebyggaren, eller söker efter en sparad fråga och väljer **Använd frågan från …** för att utgå från den. **Avancerat** visar frågan som JSON.
3. Lägg till band och element (nedan) och välj **Spara**.
4. Välj **Förhandsgranska med riktiga data** för att se sidorna. Förhandsgranskningen visar de första 500 raderna. **Ladda ner PDF**, **Ladda ner Excel** och **Ladda ner CSV** kör hela rapporten (upp till 100 000 rader).

Designern fungerar med touch och penna på en surfplatta såväl som med mus och tangentbord. Dra ett element för att flytta det, dra i hörnet för att ändra storlek, eller använd piltangenterna (1 mm; håll ned Skift för 5 mm).

## Band

En rapport är en stapel av **band**, som skrivs ut i den här ordningen:

| Band         | Skrivs ut                                     |
| ------------ | --------------------------------------------- |
| Rapporthuvud | En gång, först                                |
| Sidhuvud     | Överst på varje sida                          |
| Grupphuvud   | Före varje grupp (kan upprepas på varje sida) |
| Detalj       | En gång per rad                               |
| Gruppfot     | Efter varje grupp, för delsummor              |
| Sidfot       | Nederst på varje sida                         |
| Rapportfot   | En gång, sist, för totalsummor                |

**Grupper** delar upp raderna efter ett fält, i ordning, till exempel kund och sedan månad. Varje grupp kan börja en ny sida före eller efter sig och upprepa sitt huvud på varje sida den sträcker sig över.

## Element

Lägg till element i det valda bandet: **Text**, **Fält** (ett värde från raden), **Formel**, **Summa** (summa, antal, medelvärde, minimum eller maximum för gruppen eller hela rapporten), **Linje**, **Ruta** och **Underrapport**. Text kan innehålla `{page}` och `{pages}` för sidnummer.

En **Formel** beräknas för varje rad, till exempel `[pris] * [antal]` eller `if([belopp] > 1000, 'Stort', '')`. Fält skrivs `[namn]`, parametrar `@namn`. **Synlig om** döljer ett band eller ett element när formeln är falsk. Se [Skriv formler](writing-formulas.md) för syntaxen.

## Parametrar

Lägg till **Parametrar** (text, tal, datum eller ja/nej, med valfritt standardvärde) under **Data**. Använd `@namn` som värde i datauppsättningens fråga, till exempel i ett filter, och i formler. Rapportsidan visar ett fält för varje parameter. De inmatade värdena används för förhandsgranskningen och för varje nedladdning. Värdena kontrolleras mot typen och skickas till frågan som värden, aldrig inklistrade i SQL.

## Underrapporter

En **Underrapport** visar en annan rapport under en rad, till exempel fakturarader under varje faktura. Välj rapporten, parametern i den rapporten som ska fyllas och fältet i den aktuella raden som ger värdet. Underrapporten körs med din behörighet: du måste kunna öppna den, och dess data följer samma regler som allt annat du ser. En underrapport kan inte innehålla underrapporter, och en rapport kan köra högst 1 000 av dem.

## Skicka en rapport enligt schema

Välj **Scheman** och sedan **Ny rapport**. Välj målet **Sidindelad rapport**, rapporten och ett **Bilageformat**: **PDF**, **Excel (xlsx)** eller **CSV** (bara raderna, utan sidlayouten). Mottagare och tidpunkt fungerar som för alla schemalagda rapporter: se [Rapporter, larm och sammandrag](reports-and-alerts.md). Varje mottagare får bara det hen får se, och en mottagare utan åtkomst hoppas över.

## Bra att veta

- Rapportdesignen innehåller inga data. Att dela en rapport delar aldrig data: var och en ser de rader som den egna behörigheten tillåter.
- Ett resultat över 100 000 rader nekas i stället för att skrivas ut till hälften; avgränsa datauppsättningen.
- PDF-text använder ett inbyggt typsnitt som täcker västeuropeiska språk, inklusive svenska.
