# Dela instrumentpaneler och frågor

Det du bygger syns inte för andra förrän du delar det. Delning ger personer åtkomst till **instrumentpanelen eller frågan**, aldrig till mer data än deras eget konto tillåter: alla ser fortfarande bara de rader och kolumner som deras dataprinciper medger, även på en instrumentpanel de inte själva skapat.

## Dela en instrumentpanel med personer och grupper

1. Öppna instrumentpanelen och välj **Dela**.
2. Skriv minst två tecken av ett namn under **Sök personer eller grupper** och välj en träff.
3. Välj **Åtkomstnivå**:
   - **Kan visa**: öppna instrumentpanelen och använda dess filter;
   - **Kan redigera**: dessutom ändra kort, flikar och filter;
   - **Kan hantera**: dessutom bestämma vem som har åtkomst.
4. Listan **Vem har åtkomst** visar alla med direkt åtkomst. Ta bort någon med deras borttagningsknapp.
5. Välj **Klar**.

![Delningsdialogen för en instrumentpanel](../images/sv/34-share-dashboard.png)

Bara den som hanterar en instrumentpanel kan ändra vem som har åtkomst. Om **Dela** säger att du inte kan, fråga ägaren.

Åtkomst kan också komma från en **samling**: alla som får se en samling ser det som ligger i den, och delningslistan säger det när ingen har direkt åtkomst. För ett team är det ofta enklast att lägga instrumentpaneler och de frågor de använder i en [samling](concepts.md#samling) och ge teamets grupp åtkomst till samlingen.

## Frågorna bakom en instrumentpanel

Ett kort på en instrumentpanel fungerar för en tittare bara om hen också får öppna kortets fråga. Om någon ser _Du har inte åtkomst till den här frågan_ delar du frågan (eller flyttar den till en delad samling) också.

## Skicka siffrorna i stället

För att få siffror till personer som inte öppnar Kpivia skickar du en [rapport eller ett larm](reports-and-alerts.md) via e-post, Slack eller Teams. Varje mottagare får bara det hen själv skulle kunna öppna.

## Visa en instrumentpanel i Microsoft 365

Din administratör kan tillåta att instrumentpaneler körs i **SharePoint**-sidor och **Microsoft Teams**-flikar. Där loggar personer in med sitt Microsoft-konto och ser exakt det deras eget Kpivia-konto tillåter. Fråga din administratör om det är aktiverat, och se [Microsoft 365-inbäddning](../../operations/microsoft-365.md) (på engelska) för hur det ställs in. De inbäddade sidorna är enkla vyer av en instrumentpanel eller fråga; att bygga och redigera sker fortfarande i Kpivia.

## Bra vanor

- Dela med grupper, inte en person i taget, så att åtkomsten följer teamet.
- Ge **Kan redigera** sparsamt; de flesta kollegor behöver bara **Kan visa**.
- Döp instrumentpaneler efter frågan de besvarar ("Veckoförsäljning per kanal") och ha ett kort textkort överst som säger vem som äger den.
