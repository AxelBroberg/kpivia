# Se var data kommer ifrån med ursprung och påverkan

**Ursprung och påverkan** (lineage) visar hur saker i Kpivia hänger ihop: vilka datakällor som matar vilka modeller, vilka frågor som använder modellerna och vilka instrumentpaneler, larm och rapporter som visar frågorna. Använd den för två vardagsfrågor: "Var kommer det här talet ifrån?" och "Vad går sönder om jag ändrar det här?"

::: tip Det här behöver du

- Åtkomst till de objekt du vill titta på. Sidan visar bara det du får öppna, så sådant du inte kan se syns aldrig. Därför kan listan över det som påverkas av en ändring vara längre än den du ser.
  :::

## Öppna sidan

Välj **Ursprung** i menyn. Sidan ritar en graf från datakällor till instrumentpaneler, och du kan avgränsa den:

- Använd **Sök objekt** för att hitta en datakälla, tabell, modell, fråga, instrumentpanel eller extrakt på namn.
- Använd typfiltret (**Alla**, eller en typ som **Fråga**) för att fokusera på en sorts objekt.
- Välj ett objekt för att fokusera på det. Välj **Alla objekt** för att gå tillbaka till helheten.

Heldragna linjer är exakta. Streckade linjer kommer från att läsa sparad SQL och är bästa möjliga gissning, med en **Bästa gissning**-procentsats: de kan vara ofullständiga eller fel, eftersom handskriven SQL är svår att analysera helt.

## Var kommer det här ifrån?

Välj ett objekt, till exempel frågan bakom ett kort på en instrumentpanel. Två listor visas:

- **Beror på**: allt uppströms, som modellen, tabellen och datakällan bakom.
- **Används av**: allt nedströms som använder det, som instrumentpaneler, larm och rapporter.

Under **Påverkan av en ändring** ser du allt du kan öppna som skulle påverkas om objektet ändrades, med antal steg dit.

## Förtroendesignaler

Objekt kan ha märken som säger om du kan lita på dem:

- **Certifierad**: en ägare har gått i god för modellen.
- **Utfasad**: den fasas ut. Innehåll som bygger på den visar **Bygger på utfasat** så att ägare vet att de ska flytta.
- **Inaktuell**: datan kan vara gammal, till exempel för att en uppdatering fortsätter att misslyckas (**Inaktuell: uppdateringen misslyckas**), datan är äldre än tillåtet (**Inaktuell: datan är för gammal**), den aldrig lästs in eller frågor besvaras från ett föråldrat extrakt. Innehåll som bygger på den visar **Bygger på inaktuell data**. Se [extrakt](extracts.md) för att rätta till uppdateringar.

Varje objekt visar också sin **Ägare**, när datan **senast lästes in** och när det **senast ändrades**.

## Innan du ändrar en modell

Om du får redigera modeller visas **Ändringen påverkar annat innehåll** först när du sparar en ändring som kan bryta annat innehåll. Där listas **Vad som ändras** (till exempel ett fält som **tagits bort**, vars **betydelse ändrats** eller vars **källa ändrats**) och det innehåll du kan se som beror på det, med ägare.

- Välj **Gå tillbaka** för att tänka om.
- Välj **Spara ändå** om det är avsett. Ägarna till de berörda frågorna, instrumentpanelerna, larmen och rapporterna får då ett e-postmeddelande, var och en bara om sitt eget innehåll (när e-post är konfigurerad på servern).

Administratörer kan också helt stoppa brytande ändringar av certifierade modeller. Säger sidan att en modell är certifierad och att brytande ändringar inte tillåts, ta bort certifieringen eller undvik den brytande ändringen.

## Felsökning

**Sidan säger Inget att visa än.** Anslut en datakälla och spara modeller, frågor eller instrumentpaneler; sidan fylls när de används tillsammans.

**Objektet hittades inte.** Det finns inte längre eller du har inte åtkomst till det.

**Ett beroende saknas.** Streckade linjer (bästa gissning) kan missa saker i handskriven SQL. Fråga frågans ägare, eller bygg den med [frågebyggaren](asking-questions.md) som ger exakta länkar.
