# Skriv SQL i SQL-redigeraren

SQL-redigeraren är till för dig som kan SQL. Du skriver en fråga mot en datakälla, kör den och ser resultatet som diagram eller tabell. Frågor kan bara läsa: allt som skulle ändra data avvisas.

::: tip Det här behöver du
Rollen **Editor** (behörigheten att köra SQL) och åtkomst till minst en datakälla. Saknas **Öppna SQL-redigeraren** ber du din administratör.
:::

## Kör en fråga

1. Välj **Utforska** och sedan **Öppna SQL-redigeraren**.
2. Välj **Datakälla**.
3. Skriv din fråga. Fliken **Schema** till vänster listar tabeller; fäll ut en för att se dess kolumner. Autokomplettering föreslår tabell- och kolumnnamn medan du skriver.
4. Välj **Kör**, eller tryck **Ctrl Enter** (**Cmd Enter** på Mac). Vill du bara köra en del markerar du den först och väljer **Kör markering**.
5. Välj **Avbryt** för att stoppa en fråga som tar för lång tid. **Formatera** snyggar till SQL-koden.

![SQL-redigeraren med en fråga och dess diagram](../images/sv/10-sql-editor.png)

Under redigeraren ser du antal rader och tid. _Cachad_ betyder att svaret kom från en nyligen körd identisk fråga. _Radgränsen nåddes_ betyder att resultatet kapades: lägg till en `LIMIT` eller ett snävare `WHERE`.

Redigeraren fungerar med enbart tangentbord: tryck **Escape** och sedan **Tab** för att lämna den.

## Variabler

Skriv ett namn inom dubbla klammerparenteser för att göra ett värde till ett inmatningsfält, till exempel `WHERE country = {{country}}`. En ruta **Variabler** visas under redigeraren med ett fält per variabel. Välj typ (**Text**, **Tal** eller **Datum**), ange ett värde och kör om frågan med ett annat värde när du vill.

![En fråga med variabeln country satt till Norway](../images/sv/13-sql-variables.png)

Värden sätts in säkert som en enda literal av vald typ, så ett värde kan aldrig ändra frågans struktur. Lämnar du en variabel tom ombeds du fylla i den.

## Historik

Fliken **Historik** listar de frågor du har kört, nyaste först, med om varje lyckades, misslyckades, avbröts eller fick tidsgräns. Välj en post för att läsa in dess SQL i redigeraren igen.

![Historiken över dina frågor](../images/sv/14-sql-history.png)

## Snuttar

Fliken **Snuttar** innehåller startpunkter som _Antal rader_, _Gruppera och räkna_ och _Senaste raderna_. Vill du behålla en egen fråga skriver du ett namn och väljer **Spara frågan som snutt**. Snuttar sparas i din webbläsare, så de delas inte med kollegor och blir kvar om du byter dator. Ta bort en med dess borttagningsknapp.

## Bra vanor

- Filtrera och begränsa alltid. Stora tabeller är långsamma och redigeraren stannar ändå vid radgränsen.
- För att dela ett svar bygger du det i [frågebyggaren](asking-questions.md) och sparar det som en fråga; SQL-redigeraren är till för att utforska.
- Föredra [frågebyggaren](asking-questions.md) när en modell finns: definitioner som "intäkter" blir desamma för alla.
- Skriv aldrig lösenord eller personuppgifter i en fråga eller snutt; historiken sparas.

## Om något går fel

| Det du ser                                | Gör så här                                                                                       |
| ----------------------------------------- | ------------------------------------------------------------------------------------------------ |
| _Du har inte behörighet att köra SQL_     | Be om rollen Editor.                                                                             |
| _Inga tabeller hittades_                  | Schemat har inte synkats. Be en källansvarig välja **Synka schemat**.                            |
| Ett fel som nämner en kolumn eller tabell | Kontrollera stavningen mot fliken **Schema**; namn kan vara skiftlägeskänsliga i din databas.    |
| _Frågan avbröts_ eller en tidsgräns       | Snäva in frågan, eller fråga din administratör om ett [extrakt](concepts.md) kan göra den snabb. |
