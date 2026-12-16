# Gör frågor snabba med extrakt

Ett **extrakt** är en kopia av en tabell eller semantisk modell som Kpivia håller uppdaterad enligt ett schema. Frågor som kan använda kopian svarar snabbt och belastar inte källsystemet. Det här kapitlet förklarar när det lönar sig, hur du ställer in det och hur du ser hur färsk datan är.

::: tip Det här behöver du

- För att se extrakt och deras färskhet: rollen **Analyst**, **Editor** eller **Admin** och åtkomst till datakällan.
- För att skapa, ändra, uppdatera eller ta bort extrakt och ändra en datakällas läge: rollen **Admin** (behörigheten `extracts.manage`) och hanteringsrätt på datakällan.
- En administratör måste ha satt upp extraktlagring på servern. Ser du ett meddelande om att extraktlagring inte är konfigurerad, kontakta din administratör (`KPIVIA_EXTRACTS_DIR` i [driftguiden](../../operations/extracts.md)).
  :::

## Live eller extrakt?

Som standard körs varje fråga **live**: Kpivia skickar frågan till datakällan varje gång. Då är siffrorna alltid aktuella, men en stor tabell eller ett långsamt fjärrsystem kan göra diagram och instrumentpaneler sega.

|                      | Live                                            | Extrakt                                                                                |
| -------------------- | ----------------------------------------------- | -------------------------------------------------------------------------------------- |
| Siffrorna är         | aktuella                                        | så gamla som senaste uppdateringen                                                     |
| Hastighet            | beror på källan                                 | snabb, efter en liten fast startkostnad                                                |
| Belastning på källan | varje fråga                                     | en läsning per uppdatering                                                             |
| Passar för           | små tabeller, data som måste vara exakt just nu | stora tabeller, fjärr- eller hårt belastade källor, instrumentpaneler som många öppnar |

Extrakt lönar sig på stora tabeller och fjärr- eller hårt belastade källor. På en liten tabell i en snabb databas kan en live-fråga vara lika snabb, så då vinner du inget.

Två begränsningar är bra att känna till:

- Bara frågor byggda med [frågebyggaren](asking-questions.md) på en semantisk modell kan använda ett extrakt. **SQL som du skriver själv körs alltid live.**
- En fråga som blandar flera modeller, eller använder en modell med rå SQL i sina fält, körs också live.

## Skapa ett extrakt

1. Välj **Extrakt** i menyn och sedan **Nytt extrakt**.
2. Ange ett **Namn**.
3. Välj **Källa**: en **Tabell** i en datakälla eller en **Semantisk modell**. Att kopiera en modell är enklast för att snabba upp frågor som folk bygger i frågebyggaren.
4. Ange **Schema (cron)**, till exempel `0 * * * *` för varje timme, och **Tidszon**.
5. Ange **Maximal inaktualitet (minuter)**: hur gammal kopian får bli innan frågor slutar använda den i läget **Automatiskt**.
6. Välj **Skapa extrakt**.

![Dialogrutan för ett nytt extrakt](../images/sv/50-new-extract.png)

Under **Uppdateringsstrategi** kan du låta **Full uppdatering** vara kvar (kopiera allt varje gång). För tabeller som bara växer läser **Lägg till** bara de nya raderna efter en **Vattenmärkeskolumn** (ett datum eller ett ständigt växande tal), och **Upsert** uppdaterar dessutom ändrade rader via nyckel. De är snabbare för mycket stora tabeller. Valfria fält begränsar vilka **Kolumner** och rader (**Filter**) som kopieras, och gränser för storlek och lagringstid skyddar serverns disk.

Sidan **Extrakt** listar alla kopior med status, storlek samt senaste och nästa uppdatering. Ikonerna på en rad redigerar, **uppdaterar nu**, pausar eller tar bort extraktet. Välj **Uppdatera nu** efter att du skapat ett för att fylla det direkt.

![Listan över extrakt](../images/sv/51-extracts.png)

Misslyckas en uppdatering fortsätter den gamla kopian att användas och statusen visar **Misslyckades** med antal misslyckanden i rad. Kpivia försöker igen med växande fördröjning.

## Välj läge för datakällan

Ett extrakt används bara när datakällan ska använda det. Öppna **Datakällor**, välj källan och hitta **Frågeacceleration** och **Extraktläge** på fliken **Inställningar**:

- **Live**: fråga alltid datakällan (standard).
- **Extrakt**: använd bara extrakt som är tillräckligt färska; annars misslyckas frågan i stället för att visa gamla siffror.
- **Automatiskt**: använd ett extrakt när det är tillräckligt färskt och täcker frågan, annars fråga live. Bäst för de flesta team.

![Extraktläge på en datakälla](../images/sv/52-extract-mode.png)

Ett läge som sätts på en enskild modell går före datakällans läge.

## Se hur färska siffrorna är

När ett resultat kommer från ett extrakt visar en etikett det:

- **Extrakt, per …** vid radantalet i frågebyggaren visar när kopian togs.
- **Uppdatera data** begär en ny uppdatering direkt, om du får hantera extrakt.
- Instrumentpaneler visar samma färskhet, så alla vet hur aktuell sidan är.

![Ett resultat från ett extrakt](../images/sv/53-extract-freshness.png)

Resultat utan etikett kom live från källan. Sidan Extrakt visar **Data per …** för varje kopia. Lineage och katalogen markerar data som **Inaktuell** när en uppdatering misslyckas eller är försenad.

## Felsökning

**Siffrorna ser gamla ut.** Kontrollera om etiketten säger **Extrakt, per …**. Välj **Uppdatera data** eller vänta på nästa schemalagda uppdatering. Behöver du exakta siffror, sätt källan till **Live** eller skriv en SQL-fråga.

**En fråga är fortfarande långsam.** Den kan köras live. SQL-frågor, frågor över flera modeller och källor i läget **Live** använder inte extrakt. Kontrollera datakällans läge och att ett extrakt täcker modellen eller tabellen.

**Extraktet visar Misslyckades.** Öppna raden: den visar hur många uppdateringar som misslyckats i rad. Vanliga orsaker är en källa som ligger nere, en ändrad tabell eller ett filter som plötsligt ger långt färre rader än förut (Kpivia vägrar en kopia som krymper misstänkt mycket). Åtgärda orsaken och välj **Uppdatera nu**; den gamla kopian används under tiden. Be din administratör titta i serverloggen efter detaljer.

**En uppdatering hänger sig.** Använd avbryt-ikonen på raden; en pågående uppdatering stannar inom några sekunder.

**Du ser inte Extrakt eller Nytt extrakt.** Din roll saknar behörigheten. Fråga en administratör.

## Andra sätt att hålla frågor snabba

- Be om färre rader: lägg till filter och använd radgränsen i [frågebyggaren](asking-questions.md).
- Gruppera per månad eller vecka i stället för per dag eller enskild post när du bara behöver en trend.
- Använd färre kort per flik på instrumentpaneler; varje kort kör sin egen fråga.
- Upprepade frågor cachas en kort stund, så en andra titt går oftast direkt.
- Vid stora filer, [ladda upp](uploading-files.md) bara de kolumner du behöver.
