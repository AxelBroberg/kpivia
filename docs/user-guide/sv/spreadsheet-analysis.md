# Analysera data som i ett kalkylblad

**Analysrutnätet** låter dig arbeta med frågeresultat som i ett kalkylblad: sortera, filtrera, lägga till formelkolumner, summera per grupp, dela in värden i band och pivotera. Varje handling blir ett **steg** i en synlig lista, så att du ser hur siffrorna togs fram och kan ändra ett steg, stänga av det eller ångra det. Dina originaldata ändras aldrig.

::: tip Det här behöver du

- Rollen **Analyst** eller högre och minst en [modell](concepts.md#modell), eller använd de inbyggda exempelordrarna för att öva.
- Rutnätets adress: din Kpivia-adress följt av `/analysis`. Det kan också finnas en länk i menyn eller kommandopaletten (**Ctrl K**) i din installation.
  :::

## Välj dina startdata

1. Öppna analysrutnätet. Under **Dimensioner** kryssar du i fälten du vill dela upp efter, till exempel **Country** och **Sales channel**. Under **Mått** kryssar du i talen, till exempel **Revenue** och **Orders**.
2. Välj **Öppna i rutnätet**.

![Val av dimensioner och mått att utgå från](../images/sv/18-analysis-start.png)

Rutnätet fylls med en rad per kombination. Kolumnnamnen visar modell och fält, till exempel `orders.country`. Raden under rutnätet berättar hur många rader det finns, och ett långt resultat visas en sida i taget (**Föregående sida**, **Nästa sida**). För att prova utan någon datakälla väljer du **Prova exempelorder**. **Byt data** tar dig tillbaka till valet ovan.

![Rutnätet med land, kanal, intäkter och ordrar](../images/sv/19-analysis-grid.png)

Klicka på en cell eller dra över flera för att markera dem; raden under rutnätet visar antal markerade rader och deras summa, och kopiering ger dig de markerade raderna att klistra in i ett kalkylblad.

## Arbeta med steg

Knapparna ovanför rutnätet lägger till steg. Var och en öppnar en liten dialog; välj **Lägg till steg** för att tillämpa den. Listan **Steg** till höger registrerar allt: använd pilarna för att ändra ordning, kryssrutan för att hoppa över ett steg, pennan för att redigera det och papperskorgen för att ta bort det. **Ångra** och **Gör om** går bakåt och framåt.

### Filtrera

**Filtrera** behåller bara rader som matchar: välj en kolumn, ett villkor (_är_, _är inte_, _är över_, _är minst_, _är under_, _är högst_, _innehåller_, _är tom_, _är inte tom_) och ett värde. Efter en gruppering behåller ett filter bara de grupper som klarar villkoret.

### Gruppera och summera

**Gruppera och summera** summerar dina data per grupp, som en snabbversion av en pivot.

1. Kryssa i kolumnen eller kolumnerna att **Gruppera efter**, till exempel **orders.country**.
2. Under **Beräkna** väljer du vad som ska summeras: Summa, Medelvärde, Antal, Antal unika, Minimum, Maximum eller Median, och av vilken kolumn. **Lägg till en till** lägger till fler.
3. Kryssa i **Lägg till en rad med totalsumma** om du vill ha en total längst ned.
4. Under **Behåll bara grupper där** anger du ett tröskelvärde, till exempel _är över_ 36 000, för att bara visa de grupper som spelar roll.

![Gruppering av intäkter per land](../images/sv/22-group-sum.png)

### Till grupper (band och nivåer)

**Till grupper** gör ett tal till namngivna band, som små, medelstora och stora ordrar:

- **Vid egna tröskelvärden**: skriv gränser som `100, 500` för att få _under 100_, _100 till 500_ och _500 och över_;
- **Lika breda intervall**: band med samma bredd;
- **Lika stora grupper (kvantiler)**: till exempel kvartiler med lika många rader i varje;
- **Egna nivåer (IF-stil)**: skriv varje villkor själv (`[Revenue] >= 1000`) och ge det en etikett; första träffande nivån vinner.

Du kan lägga till bandet bara som en ny kolumn, eller summera varje band direkt. **Skapa grupper av värden** (i en kolumns meny) slår ihop textvärden, till exempel flera länder till "Norden".

### Topp N

**Topp N** behåller raderna med högst eller lägst värde, totalt eller inom varje grupp (de tre bästa kunderna per land), och kan samla resten som **Övrigt**.

### Pivot

**Pivot** ställer ett fält nedåt och ett annat åt sidan, med en sammanfattning i mitten.

1. Välj **Pivot**.
2. Dra fält till **Rader** och **Kolumner**, eller använd **Lägg till i Rader** och **Lägg till i Kolumner** om du föredrar menyer.
3. Välj sammanfattning under **Värden** (Summa, Medelvärde, …) och om värdena ska visas som de är eller som procent av rad, kolumn eller total. **Lägg till värde** visar fler än ett.
4. Låt **Lägg till summor** vara ikryssad för summor per rad och kolumn.

![Pivotdialogen med länder nedåt och kanaler åt sidan](../images/sv/20-pivot-dialog.png)

![Pivotresultatet](../images/sv/21-pivot-result.png)

Om en pivot skulle få för många kolumner visar Kpivia de första och säger hur många som utelämnas; välj ett fält med färre värden.

## Lägg till en formelkolumn

Skriv ett namn under **Ny kolumn** och en formel i rutan **Formel**, och tryck sedan **Enter** eller välj **Lägg till kolumn**. Fältet säger direkt om något är fel och var. Till exempel varje lands andel av totala intäkter efter en gruppering och summering:

```
[Summa orders.revenue] / SUM([Summa orders.revenue])
```

![En formel för varje lands andel av totalen](../images/sv/23-formula.png)

**Funktioner** öppnar listan med alla funktioner och exempel; hela listan finns i [funktionsreferensen](function-reference.md) och reglerna i [Skriva formler](writing-formulas.md). En kolumns meny (pilen bredvid namnet) erbjuder också sortering, **Filtrera…**, **Gruppera och summera…**, **Snabbberäkning** och **Dölj kolumn**.

### Snabbberäkningar

**Snabbberäkning** i en kolumns meny lägger till vanliga beräkningar utan formel: löpande summa, procent av totalen, skillnad mot föregående, förändring mot föregående, rangordning, glidande medelvärde, hittills i år och förändring mot förra året. För beräkningar som beror på ordning (löpande summa, föregående rad) väljer du vad **Ordna rader efter**, till exempel datum, och eventuellt **Börja om i varje** grupp.

## Se hur det räknas

Varje steg visas med vanliga ord i listan **Steg**, och **Visa SQL** under rutnätet visar den SQL som kompilerades och var den kördes. Känsliga data är fortsatt skyddade: du ser bara det dina dataprinciper tillåter.

![Resultatet med sin lista över steg](../images/sv/24-analysis-steps.png)

**Kopiera steg som JSON** kopierar stegen, till exempel för att dela med en kollega eller en administratör.

## Spara och öppna en analys igen

1. Välj **Spara**, ge analysen ett **Namn** och spara. Den sparar stegen, aldrig resultaten, och varje sparning lägger till en version.
2. Senare väljer du **Öppna** för att hitta dina sparade analyser och de som delats med dig. Välj **Spara som ny analys** för att göra en kopia.

![Att spara en analys](../images/sv/25-save-analysis.png)

Den som öppnar en sparad analys ser bara de data hen får se, så att dela en analys avslöjar aldrig mer än den ska.

## Om något går fel

| Det du ser                                          | Gör så här                                                                                                                                                                                    |
| --------------------------------------------------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| _Det finns ingen kolumn som heter …_ i formelfältet | Kontrollera namnet mot kolumnrubrikerna; använd `[hakparenteser]` för namn med mellanslag, punkter eller tecken. Efter gruppera och summera har summorna nya namn som `Summa orders.revenue`. |
| _Steget misslyckades_ i listan                      | Öppna steget med pennan, rätta det eller stäng av det med kryssrutan.                                                                                                                         |
| _Inga modeller ännu_                                | Det finns ingen modell att utgå från. Använd exempelorder, eller be en redigerare skapa en.                                                                                                   |
| Vissa celler visar fel eller är tomma               | Division med noll och okända värden ger tomma celler, inte fel. Använd `ISBLANK(x)` för att testa om något är tomt.                                                                           |
| Pivotkolumner kapas                                 | Välj en kolumn med färre unika värden.                                                                                                                                                        |
