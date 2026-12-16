# Samla in och godkänn data med appar

En **dataapp** är en uppsättning sidor som kombinerar diagram och tabeller med formulär och ett **godkännandeflöde**. Personer skickar in tal som budgetar eller prognoser, en godkännare tar emot eller avslår dem, och Kpivia sparar ett spår över vem som gjorde vad. Andra frågor och instrumentpaneler kan sedan använda de godkända talen.

::: tip Det här behöver du

- För att använda en app: åtkomst till den (den delades med dig eller du skapade den). Vad du ser beror på din roll: den som byggt appen bestämmer vilka sidor, kort och åtgärder varje roll får. En knapp som saknas beror oftast på att din roll inte omfattar den.
- För att bygga eller ändra en app: redigeringsrätt till den. Appar definieras än så länge som text (JSON); be en administratör eller analytiker sätta upp en, eller se [driftguiden](../../operations/data-apps.md) (på engelska).
  :::

## Mata in data

Data hamnar oftast i en **inmatningstabell**, en tabell som Kpivia hanterar och som är skild från dina källsystem. Vem som får ändra den bestäms av en administratör. Appar och [instrumentpaneler](dashboards.md) kan visa ett **inmatningsformulär** (fyll i en rad) eller en **redigerbar tabell** (ändra rader direkt). Ändringar sparas med ditt namn och tidpunkt, och andra frågor och diagram kan läsa tabellen som vilken data som helst.

## Öppna en app

Välj **Appar** i menyn och öppna en. En app har en eller flera **Sidor**; ser du **Inget att visa** visas ingen av dess sidor för din roll. Sidorna innehåller kort som på en instrumentpanel: diagram, tabeller, formulär och en lista över ärenden.

## Begär godkännande

Om appen har ett godkännandeflöde:

1. Under **Begär godkännande** väljer du en **Rad** och skickar in den. En rad kan bara ha ett öppet ärende i taget.
2. Ärendet är **Väntar** tills en godkännare beslutar. Sedan visas **Godkänt** eller **Avslaget**.
3. En godkännare godkänner eller avslår det, och kan behöva lägga till en kommentar. Knapparnas namn väljs av den som byggt appen. Du kan aldrig besluta ett ärende du själv skickat in.
4. Alla som appen tillåter kan lägga till en **Kommentar** eller tilldela ärendet till en kollega.

Välj **Visa spåret** på ett ärende för att se varje steg: vem som skickade in, godkände, avslog, kommenterade eller tilldelade, och när. Spåret kan inte ändras eller tas bort, vilket gör det användbart som underlag.

::: warning Kommentarer sparas
Kommentarer följer med spåret. Skriv inte personuppgifter eller hemligheter i dem.
:::

## Meddelanden till andra system

En app kan anropa en webbadress (en webhook) när något händer, till exempel för att posta i en chattkanal. Det ställs in av den som bygger appen; meddelandet innehåller bara identifierare, aldrig radvärden eller kommentarer.

## Felsökning

**Jag ser inte appen, en sida eller en knapp.** Din roll kanske inte omfattar den, eller så delades appen inte med dig. Fråga ägaren.

**Jag kan inte ändra tabellen.** Att redigera en inmatningstabell kräver ett särskilt tillstånd från en administratör.

**Det går inte att skicka in.** Raden kan redan ha ett öppet ärende, eller så får du inte skicka in för den.
