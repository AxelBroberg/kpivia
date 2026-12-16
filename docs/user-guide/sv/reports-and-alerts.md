# Rapporter, larm och sammandrag

Kpivia kan ta siffrorna till dig. En **schemalagd rapport** skickar en sparad fråga enligt en tidtabell. Ett **larm** bevakar en sparad fråga och säger till när något händer. Ett **följt mått** skickar ett kort sammandrag av hur ett tal rört sig och varför. Alla tre finns under **Scheman** i menyn.

::: tip Det här behöver du

- En sparad fråga för rapporter och larm (se [Ställ frågor med frågebyggaren](asking-questions.md)).
- Mottagare kan vara Kpivia-användare. E-postadresser och chattkanaler erbjuds bara om din administratör har satt upp e-post, Slack eller Teams.
  :::

## Vem får vad

Varje mottagare får bara det hen själv skulle kunna öppna. Kpivia utvärderar frågan en gång per mottagare med den personens behörighet. En mottagare utan åtkomst hoppas över och ingenting skickas till hen. Personer utan Kpivia-konto, och chattkanaler, får ett meddelande med en länk i stället för data, om inte ägaren har slagit på **Skicka som ägaren**: då skickas de data ägaren kan se, så använd det bara när du är säker på att det är acceptabelt.

## Schemalägg en rapport

1. Välj **Scheman** och sedan **Ny rapport** på fliken **Rapporter**.
2. Ge den ett **Namn** och välj **Sparad fråga**. Använd **Sök fråga** för att begränsa en lång lista. Frågan kan inte ändras efteråt.
3. Välj **Schema**: varje dag, vardagar eller måndagar kl. 08:00, varje timme, eller ett **Eget cron-uttryck** (fem fält, till exempel `0 8 * * 1` för måndagar kl. 08:00; körningar måste ligga minst fem minuter isär). Välj din **Tidszon** så att "08:00" betyder din 08:00, sommartid inräknad.
4. Välj **Bilageformat**: ingen bilaga (endast länk), **CSV** eller **Excel (xlsx)**. Resultat över storleksgränsen skickas som länk.
5. Lägg till mottagare: välj en typ och en person (eller adress eller kanal) och välj **Lägg till mottagare**. Du kan lägga till upp till 50.
6. Skriv gärna ett **Meddelande** och välj **Spara**.

![En schemalagd rapport för måndagsmorgnar](../images/sv/40-new-report.png)

Rapporten visas i listan med status och **Nästa körning**. Varje rad har knappar för att köra den nu, pausa eller återuppta den, se senaste körningar, redigera och ta bort.

![Listan över schemalagda rapporter](../images/sv/41-reports.png)

**Senaste körningar** visar vad som hände för varje mottagare: _Skickad_, _Överhoppad_ (till exempel saknad åtkomst) eller _Misslyckades_, med en kort kod som förklarar varför. En körning är _Delvis levererad_ när några mottagare fick den och andra inte.

## Skapa ett larm

Ett larm kontrollerar en sparad fråga enligt schema och meddelar mottagarna när dess **villkor** uppfylls.

1. Öppna fliken **Larm** och välj **Nytt larm**.
2. Välj frågan och en **Typ av villkor**:
   - **Tröskelvärde**: värdet jämförs med ett fast tal, till exempel _Summa av orders.revenue är mindre än 150000_. Ange **Kolumn**, välj **Aggregering** (första raden, summa, minimum, maximum, medelvärde eller antal), **Operator** och **Värde**.
   - **Förändring**: värdet har ändrats med en viss procent sedan föregående kontroll, i valfri riktning, en ökning eller en minskning. Första kontrollen är utgångsläget.
   - **Saknade data**: frågan returnerar inga rader eller ett tomt värde, vilket ofta betyder att ett flöde har stannat.
   - **Avvikelse**: den senaste punkten i en tidsserie är ovanlig för veckodagen eller timmen. Frågan måste returnera en tidskolumn och en värdekolumn; välj en **Känslighet**.
3. Ställ in **Schema** och **Tidszon** för kontrollerna.
4. **Upprepa var (minuter)** bestämmer hur ofta du påminns medan larmet fortsätter; 0 meddelar en gång per förändring. Låt **Meddela när det är normalt igen** vara ikryssad för att få veta när det återhämtat sig.
5. Lägg till mottagare och välj **Spara**.

![Ett tröskellarm på intäkter](../images/sv/42-new-alert.png)

![Listan över larm och deras tillstånd](../images/sv/43-alerts.png)

Ett larm är _OK_, _Larmar_ eller _Inga data_. Använd **Utvärdera nu** för att kontrollera det direkt, **Snooza** för att pausa meddelanden i en timme, en dag eller en vecka medan du utreder, och **Historik** för att se tillståndsändringar och vilka meddelanden som skickades, återhölls eller misslyckades.

## Följ ett mått

På fliken **Följda mått** skickar **Följ ett mått** ett regelbundet sammandrag: värdet, förändringen sedan föregående period, en trend och de viktigaste orsakerna. Välj **Mått** och dess **Tidsdimension**, en **Frekvens** (dagligen, varje vecka eller varje månad) och timme. Lämna mottagare tomt för ett personligt sammandrag. Varje meddelande har länkar för att ändra frekvens eller avsluta prenumerationen.

## Kanaler och uppdateringsjobb

- **Kanaler** är Slack-, Microsoft Teams- eller webhook-mål som rapporter och larm kan använda. En administratör eller en användare med rätt behörighet lägger till dem med en https-adress, som lagras krypterad och aldrig visas igen.
- **Uppdateringsjobb** håller en frågas resultat färska i cachen för valda användare, eller skriver dem till en tabell. De är mest till för administratörer; se [extrakt](extracts.md) för hur kopior av data hålls färska.

## Om något går fel

| Det du ser                             | Gör så här                                                                                                      |
| -------------------------------------- | --------------------------------------------------------------------------------------------------------------- |
| Ingen e-post- eller kanaltyp att välja | Din administratör har inte satt upp e-post, Slack eller Teams. Fråga dem; användare kan ändå vara mottagare.    |
| En mottagare visar _Överhoppad_        | Hen saknar åtkomst till frågan (eller dess data). Dela den med hen först.                                       |
| En rapport kördes inte                 | Kontrollera **Nästa körning** och att den inte är pausad; en server som låg nere kör en missad rapport en gång. |
| Ett larm larmar aldrig                 | Kontrollera kolumnnamn och operator med **Utvärdera nu** och titta i **Historik**.                              |
| Du får larmet för ofta                 | Höj **Upprepa var (minuter)** eller snooza det.                                                                 |
