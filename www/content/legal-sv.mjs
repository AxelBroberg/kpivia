// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

// Juridiska sidor, svenska (#193). Utkast för juridisk granskning. Format som i legal-en.mjs.
export default {
  draft: 'Utkast, väntar på juridisk granskning. Texten är inte slutlig och är inte juridisk rådgivning.',
  fallbackNote: 'Den här juridiska texten finns på svenska och engelska. Den engelska versionen visas.',
  privacy: {
    title: 'Integritetspolicy',
    sections: [
      ['Personuppgiftsansvarig', [
        'Personuppgiftsansvarig för personuppgifter som behandlas via webbplatsen och i vår kontakt med dig är {{company.legalName}}, organisationsnummer {{company.orgNumber}}, {{company.address}} ("vi"). Kontakt: {{company.email}}. Integritetsfrågor och begäranden: {{company.privacyEmail}}.',
        'Senast uppdaterad: {{legal.effectiveDate}}.',
      ]],
      ['Egenhostad programvara är annorlunda', 'Kpivia är programvara som du driver själv. När du driftar den är du personuppgiftsansvarig för uppgifterna i din installation och vi får inte tillgång till dem. Policyn gäller bara vår webbplats och vår egen kommunikation med dig. Om vi senare behandlar uppgifter för din räkning (till exempel hostad Cloud eller support med åtkomst till din installation) gäller vårt personuppgiftsbiträdesavtal för den behandlingen.'],
      ['Vad vi behandlar och varför', [
        { table: { head: ['Ändamål', 'Uppgifter', 'Rättslig grund (GDPR)', 'Lagring'], rows: [
          ['Besöksstatistik (aggregerad, utan cookies)', 'Sidadress, hänvisande sida, webbläsartyp, plats på landsnivå, behandlas av Cloudflare Web Analytics', 'Berättigat intresse, art. 6.1 f: förstå hur webbplatsen används', 'Lagras av Cloudflare som aggregerad statistik enligt dess inställningar; vi får inga uppgifter på individnivå'],
          ['Webbhotell och säkerhet', 'IP-adress och förfrågningsdata i serverloggar hos vår leverantör (GitHub Pages)', 'Berättigat intresse, art. 6.1 f: driva och skydda webbplatsen', 'Enligt leverantörens egna villkor'],
          ['Besvara dina meddelanden', 'Namn, e-postadress och meddelandets innehåll', 'Berättigat intresse, art. 6.1 f, eller åtgärder inför avtal, art. 6.1 b', 'Så länge samtalet kräver, högst 24 månader efter sista meddelandet'],
          ['Kundrelation (när planer säljs)', 'Kontaktperson, företag, licens- och fakturauppgifter, supportkorrespondens', 'Avtal, art. 6.1 b; bokföringslagen, art. 6.1 c; berättigat intresse för support', 'Avtalstiden plus lagstadgad bevarandetid för räkenskapsinformation (för närvarande sju år i Sverige)'],
        ] } },
        'Vi använder inga reklamspårare, bygger inga besöksprofiler och säljer inte personuppgifter. Kontaktformuläret på webbplatsen är en förhandsvisning och skickar ingenting; kontakta oss via e-post.',
      ]],
      ['Vem får uppgifterna', [
        'Vi använder följande leverantörer (personuppgiftsbiträden) och inga andra för webbplatsen:',
        '- Cloudflare, Inc.: Web Analytics och e-postvidarebefordran för {{company.email}}.',
        '- GitHub, Inc. (Microsoft): hosting av webbplatsen på GitHub Pages.',
        '- E-postleverantören som tar emot post till oss: [E-POSTLEVERANTÖR SKA BEKRÄFTAS].',
        'Den fullständiga listan för kommersiella tjänster finns i vår lista över underbiträden, som ingår i personuppgiftsbiträdesavtalet.',
      ]],
      ['Överföring utanför EU/EES', 'Cloudflare och GitHub är amerikanska bolag och kan behandla uppgifter i USA. Överföringarna grundas på EU-US Data Privacy Framework när leverantören är certifierad, annars på EU-kommissionens standardavtalsklausuler.'],
      ['Dina rättigheter', [
        'Du kan begära tillgång till dina uppgifter, rättelse, radering, begränsning av behandling och dataportabilitet, och du kan invända mot behandling som grundas på berättigat intresse. Skriv till {{company.privacyEmail}}. Vi svarar inom en månad.',
        'Du kan klaga till Integritetsskyddsmyndigheten (IMY, imy.se). Att lämna personuppgifter till oss är frivilligt, men vi kan inte svara dig utan dina kontaktuppgifter.',
      ]],
      ['Ändringar', 'Vi publicerar ändringar på den här sidan och uppdaterar datumet ovan. Väsentliga ändringar som påverkar kunder meddelas även via e-post.'],
    ],
  },
  cookies: {
    title: 'Cookiepolicy',
    sections: [
      ['Sammanfattning', 'Webbplatsen sätter inga cookies och lagrar ingen information i din webbläsare (inga cookies, local storage eller liknande). Därför visar vi ingen cookiebanner.'],
      ['Besöksstatistik', 'Vi använder Cloudflare Web Analytics. Enligt Cloudflare använder den varken cookies eller local storage och spårar inte individer mellan webbplatser. Den läser in ett litet skript från static.cloudflareinsights.com som rapporterar sidadress, hänvisande sida, webbläsaruppgifter och plats på landsnivå till Cloudflare. Vi stödjer oss på berättigat intresse; se integritetspolicyn. Om detta kräver samtycke enligt lagen om elektronisk kommunikation ingår i den pågående juridiska granskningen. Om granskningen kommer fram till att det krävs stänger vi av statistiken tills du samtycker.'],
      ['Typsnitt och inbäddningar', 'Webbplatsen läser inte in typsnitt, kartor, videor eller sociala widgetar från tredje part.'],
      ['Om detta ändras', 'Statistik eller annan icke nödvändig lagring på din enhet läggs bara till efter ditt samtycke, och den här sidan listar då varje sådan med ändamål och livslängd.'],
      ['Produkten Kpivia', 'Produkten som du driver själv använder bara de cookies som behövs för att hålla dig inloggad. De beskrivs i produktdokumentationen och du styr dem som driftansvarig.'],
    ],
  },
  terms: {
    title: 'Webbplatsvillkor',
    sections: [
      ['Vilka vi är', 'Webbplatsen drivs av {{company.legalName}}, organisationsnummer {{company.orgNumber}}, {{company.address}}. Kontakt: {{company.email}}. Villkoren gäller från {{legal.effectiveDate}}.'],
      ['Endast information', 'Innehållet beskriver en produkt under utveckling och är inte ett erbjudande. Funktioner, planer och priser kan ändras. Det som är markerat som planerat är inte byggt och inget leveransdatum utlovas. Jämförelser med andra produkter är begränsade till fakta som vi kunnat peka på en offentlig källa för, vid angivet datum; kontrollera källorna innan du bestämmer dig.'],
      ['Programlicens', 'Community-utgåvan är licensierad under AGPL-3.0-only; se kodförrådet. Business- och Enterprise-utgåvorna licensieras under Kommersiell licens, som publiceras på webbplatsen. Om de två står i strid för en viss kopia av programvaran gäller den licens du godkänt för den kopian.'],
      ['Tillåten användning', [
        'Du får besöka webbplatsen och länka till den. Du får inte:',
        '- angripa, överbelasta eller skanna webbplatsen eller dess infrastruktur;',
        '- hämta data automatiskt i en takt som stör andra besökare;',
        '- använda den för att skicka olagligt eller vilseledande innehåll.',
        'För att rapportera en sårbarhet, följ säkerhetspolicyn i kodförrådet eller skriv till {{company.securityEmail}}.',
      ]],
      ['Innehåll och immateriella rättigheter', 'Text, design och skärmbilder på webbplatsen tillhör {{company.legalName}} om inte annat anges och får inte kopieras utom som citat med länk. Källkoden omfattas av sin licens, inte av den här klausulen. Produkt- och företagsnamn omfattas av varumärkespolicyn.'],
      ['Länkar till tredje part', 'Länkar till andra webbplatser finns för din bekvämlighet. Vi ansvarar inte för deras innehåll eller personuppgiftshantering.'],
      ['Ansvar', 'Webbplatsen tillhandahålls i befintligt skick. Programvaran tillhandahålls under sin licens; Community-utgåvan enligt avsnitt 15 och 16 i AGPL-3.0 (ingen garanti, inget ansvar). Inget i villkoren begränsar ansvar som inte kan begränsas enligt lag, inklusive uppsåt eller grov vårdslöshet, eller tvingande konsumenträttigheter.'],
      ['Tillämplig lag och tvister', 'Villkoren styrs av {{legal.governingLaw}}. Tvister avgörs av {{legal.court}}, med förbehåll för tvingande regler som ger konsumenter rätt att väcka talan i hemlandet. Konsumenter kan även vända sig till EU:s plattform för tvistlösning online och Allmänna reklamationsnämnden (ARN).'],
    ],
  },
  license: {
    title: 'Kommersiell licens och EULA',
    sections: [
      ['Omfattning och status', [
        'Denna kommersiella licens och slutanvändarlicens ("Avtalet") gäller mellan {{company.legalName}}, organisationsnummer {{company.orgNumber}} ("Licensgivaren") och den organisation som beställer en Business- eller Enterprise-utgåva ("Kunden"). Version daterad {{legal.effectiveDate}}.',
        'Det omfattar filerna och funktionerna i den katalog i Kpivias kodförråd som är markerad som kommersiell, samt de licensnyckelstyrda funktioner de låser upp ("Kommersiell programvara"). Community-utgåvan förblir under AGPL-3.0-only och omfattas inte av Avtalet.',
        'Texten är ett utkast. Avtalet blir bindande först för en beställning som hänvisar till det, och ett orderformulär kan ersätta valfri klausul.',
      ]],
      ['Licensrätt', [
        'Under förutsättning av betalning och dessa villkor ger Licensgivaren Kunden en icke-exklusiv, icke överlåtbar licens utan rätt till underlicensiering, under abonnemangstiden, att installera och köra den Kommersiella programvaran på infrastruktur som Kunden kontrollerar, för Kundens och dess koncernbolags interna affärsändamål, upp till antalet licensierade platser och instanser i beställningen.',
        'Licensnycklar är signerade filer som låser upp funktioner offline. Programvaran kontaktar inte Licensgivaren för att validera en nyckel. Kunden får inte kringgå, kopiera eller dela nycklar utöver licensierad omfattning.',
      ]],
      ['Begränsningar', [
        'Utom i den mån lag eller AGPL tillåter för Community-utgåvan får Kunden inte:',
        '- underlicensiera, sälja, hyra ut eller erbjuda den Kommersiella programvaran till tredje part som hostad eller driven tjänst;',
        '- ta bort eller ändra licenskontroller, meddelanden eller nycklar, eller använda funktioner utöver licensierad omfattning;',
        '- använda den Kommersiella programvaran för att bygga en konkurrerande produkt;',
        '- överskrida licensierat antal platser; ytterligare platser ska beställas och faktureras från användningsdagen.',
      ]],
      ['Platser och läsare', 'En plats är ett namngivet användarkonto som kan logga in. Läsarplatser kan räknas till den lägre nivå som anges i beställningen. Antalet platser kontrolleras lokalt av programvaran och rapporteras till Licensgivaren endast om Kunden väljer att skicka dem, till exempel vid förnyelse.'],
      ['Avgifter och betalning', 'Avgifter, valuta och faktureringsperiod anges i beställningen. Om inte annat anges faktureras avgifterna årsvis i förskott, med betalning inom 30 dagar, exklusive moms och andra skatter. Vid försenad betalning utgår ränta enligt räntelagen. Licensgivaren kan ändra priserna för en förnyelseperiod med 60 dagars skriftligt varsel.'],
      ['Avtalstid och uppsägning', [
        'Abonnemanget löper under den tid som anges i beställningen och förnyas med samma period om inte någon part säger upp det 60 dagar före periodens slut. Vardera parten kan säga upp avtalet vid den andras väsentliga avtalsbrott som inte åtgärdats inom 30 dagar efter skriftligt meddelande.',
        'Vid utgång eller uppsägning upphör licensen och Kunden ska sluta använda de Kommersiella funktionerna. Data i Kundens installation stannar hos Kunden; funktionerna i Community-utgåvan fortsätter fungera.',
      ]],
      ['Support och uppdateringar', 'Under avtalstiden får Kunden uppdateringar och support enligt support- och SLA-policyn.'],
      ['Öppen källkod', 'Den Kommersiella programvaran innehåller komponenter från tredje part under egna licenser, förtecknade i THIRD_PARTY_NOTICES i kodförrådet. De licenserna gäller för dessa komponenter och begränsas inte av Avtalet.'],
      ['Äganderätt', 'Licensgivaren och dess licensgivare behåller alla rättigheter till programvaran, dokumentationen och varumärkena. Kunden behåller alla rättigheter till sina data. Licensgivaren får använda återkoppling utan förpliktelse.'],
      ['Garanti', 'Licensgivaren garanterar att den Kommersiella programvaran i allt väsentligt överensstämmer med sin dokumentation under avtalstiden. Kundens rättsmedel är avhjälpande, utbyte eller, om det inte lyckas inom rimlig tid, återbetalning av förbetalda avgifter för den outnyttjade tiden. I övrigt tillhandahålls programvaran i befintligt skick, utan garanti för lämplighet för visst ändamål eller oavbruten, felfri drift, i den utsträckning lagen tillåter.'],
      ['Skadeslöshet vid intrång', 'Licensgivaren försvarar Kunden mot tredje mans krav att den oförändrade Kommersiella programvaran gör intrång i ett europeiskt patent eller en upphovsrätt, och betalar kostnader och skadestånd som slutligt döms ut, om Kunden omgående underrättar Licensgivaren, överlåter försvaret och ger rimlig hjälp. Det gäller inte kombinationer, ändringar eller användning utanför Avtalet. [JURIST SKA BEKRÄFTA KLAUSULENS OMFATTNING]'],
      ['Ansvarsbegränsning', 'Vardera partens sammanlagda ansvar enligt Avtalet per avtalsår är begränsat till {{legal.liabilityCap}}. Ingen part ansvarar för utebliven vinst, intäkt eller data, eller indirekt skada eller följdskada, i den utsträckning lagen tillåter. Inget begränsar ansvar för uppsåt eller grov vårdslöshet, personskada eller ansvar som inte kan begränsas enligt lag. Kunden ansvarar för säkerhetskopior och för laglig användning av sina egna data.'],
      ['Sekretess', 'Vardera parten håller den andras icke offentliga information hemlig, använder den endast för Avtalet och returnerar eller raderar den på begäran, utom där lag kräver utlämnande. Skyldigheten gäller under avtalstiden och tre år därefter.'],
      ['Personuppgifter', 'Kunden är personuppgiftsansvarig för data i sin egenhostade installation och Licensgivaren tar inte emot dem. Där Licensgivaren behandlar personuppgifter för Kundens räkning (till exempel support med åtkomst till en installation, eller hostad Cloud) gäller personuppgiftsbiträdesavtalet.'],
      ['Export och regelefterlevnad', 'Programvaran innehåller kryptografi. Kunden ansvarar för att följa export-, sanktions- och importregler som gäller dess användning.'],
      ['Överlåtelse, ändringar, lag', 'Ingen part får överlåta Avtalet utan den andras samtycke, utom till efterträdare till hela rörelsen. Ändringar ska vara skriftliga och undertecknade, eller godkännas i beställningsflödet. {{legal.governingLaw}} gäller och tvister avgörs av {{legal.court}}. [JURIST SKA BEKRÄFTA FORUM, SKILJEFÖRFARANDE ELLER DOMSTOL]'],
    ],
  },
  support: {
    title: 'Support- och SLA-policy',
    sections: [
      ['Vem får support', [
        '- Community-utgåvan: communitysupport via det publika ärendehanteringssystemet och diskussionerna, efter bästa förmåga och utan svarstid.',
        '- Business och Enterprise: e-postsupport för de licensierade installationerna enligt detta dokument, så länge abonnemanget är aktivt.',
        'Det här är ett utkast. Orderformuläret anger supportnivån; målen nedan är förslag och inte åtaganden än.',
      ]],
      ['Så når du oss', 'Skriv till {{company.email}} från en adress som Kunden registrerat, med Kpivia-version, en beskrivning av problemet och vid behov loggar där hemligheter och personuppgifter tagits bort. Supporttid: {{legal.supportHours}}. Säkerhetssårbarheter går i stället till {{company.securityEmail}}; se säkerhetspolicyn.'],
      ['Allvarlighetsgrader', [
        '- Nivå 1, kritisk: produktionsinstallationen går inte att använda eller data är i fara, utan lösning vid sidan av.',
        '- Nivå 2, allvarlig: en viktig funktion är försämrad eller en omväg är betungande.',
        '- Nivå 3, övrig: frågor, mindre fel och funktionsönskemål.',
      ]],
      ['Svarsmål', [
        'Målen avser första mänskliga svar inom supporttid, inte en lösning. De är mål och inte garantier tills en beställning anger dem som serviceåtagande.',
        { table: { head: ['Nivå', 'Business', 'Enterprise'], rows: [
          ['1, kritisk', '{{legal.sla.s1b}}', '{{legal.sla.s1e}}'],
          ['2, allvarlig', '{{legal.sla.s2b}}', '{{legal.sla.s2e}}'],
          ['3, övrig', '{{legal.sla.s3b}}', '{{legal.sla.s3e}}'],
        ] } },
      ]],
      ['Servicekrediter', 'Eftersom programvaran körs på Kundens egen infrastruktur finns inget drifttidsåtagande för den och inga servicekrediter. Om en hostad Cloud-tjänst erbjuds senare publiceras dess tillgänglighetsmål och krediter här innan den säljs.'],
      ['Uppdateringar och versioner som stöds', 'Utgåvor publiceras i kodförrådet. Säkerhetsrättningar går till senaste utgåvan och, för Enterprise, till föregående delversion i 12 månader [PERIOD SKA BEKRÄFTAS]. Support ges endast för versioner som stöds; vi kan be dig uppgradera innan vi felsöker.'],
      ['Ingår inte', [
        '- problem orsakade av Kundens infrastruktur, databas, nätverk eller tredjepartssystem;',
        '- ändrad kod eller konfigurationer som inte stöds;',
        '- utbildning, konsulttjänster och specialutveckling, som kan beställas separat.',
      ]],
      ['Åtkomst till din installation', 'Vi går inte in i din installation om du inte bjuder in oss, för ett bestämt ändamål och en bestämd tid. All åtkomst till personuppgifter omfattas av personuppgiftsbiträdesavtalet.'],
    ],
  },
  dpa: {
    title: 'Personuppgiftsbiträdesavtal',
    sections: [
      ['När det gäller', [
        'Detta personuppgiftsbiträdesavtal ("DPA") kompletterar den Kommersiella licensen när {{company.legalName}} ("Biträdet") behandlar personuppgifter för den personuppgiftsansvariges ("Den ansvarige", Kunden) räkning enligt GDPR art. 28. Version daterad {{legal.effectiveDate}}.',
        'Kpivia är egenhostad: Biträdet tar inte emot data i din installation. DPA:n gäller därför bara tjänster där det sker, som support med åtkomst du ger, eller en hostad Cloud-tjänst om en sådan erbjuds.',
      ]],
      ['Föremål, varaktighet, art och ändamål', 'Biträdet behandlar personuppgifter endast för att tillhandahålla den beställda supporten eller hostade tjänsten, så länge tjänsten pågår, och enligt instruktionerna nedan.'],
      ['Kategorier av uppgifter och registrerade', 'Registrerade: Den ansvariges användare samt personer vars uppgifter finns i Den ansvariges anslutna datakällor. Uppgifter: konto- och kontaktuppgifter, användnings- och granskningsdata samt personuppgifter i datakällor, instrumentpaneler och exporter som Biträdet kan nå när tjänsten tillhandahålls. Den ansvarige ansvarar för att inte skicka känsliga personuppgifter om inte beställningen anger det.'],
      ['Biträdets skyldigheter', [
        'Biträdet ska:',
        '- behandla personuppgifter endast enligt Den ansvariges dokumenterade instruktioner, som är denna DPA och beställningen, om inte lag kräver annat (och då informera Den ansvarige om det är tillåtet);',
        '- säkerställa att personer med åtkomst är bundna av sekretess;',
        '- vidta de tekniska och organisatoriska åtgärder som anges nedan;',
        '- bistå Den ansvarige med registrerades begäranden, säkerhet, anmälan av incidenter, konsekvensbedömningar och föregående samråd, med hänsyn till behandlingens art;',
        '- underrätta Den ansvarige utan onödigt dröjsmål, och om möjligt inom 48 timmar, efter att ha fått kännedom om en personuppgiftsincident;',
        '- vid tjänstens slut radera eller lämna tillbaka personuppgifter enligt Den ansvariges val, om inte lag kräver lagring;',
        '- lämna den information som behövs för att visa efterlevnad, samt tillåta och bidra till granskningar (se nedan).',
      ]],
      ['Säkerhetsåtgärder', 'Åtkomst begränsad till namngiven personal och loggad; kryptering vid överföring och för lagrade inloggningsuppgifter; åtskillnad av kunddata; hantering av sårbarheter och skanning av beroenden; säkerhetskopior vid hosting; rutin för incidenthantering. En utförligare beskrivning av kontroller finns i compliance-paketet i kodförrådet. [BILAGA MED TEKNISKA OCH ORGANISATORISKA ÅTGÄRDER SKA FÄRDIGSTÄLLAS INNAN ETT HOSTAT ERBJUDANDE]'],
      ['Underbiträden', [
        'Den ansvarige ger ett generellt tillstånd att använda underbiträdena nedan. Biträdet ålägger dem samma dataskyddsskyldigheter och ansvarar för dem. Biträdet meddelar nya eller utbytta underbiträden minst 30 dagar i förväg via e-post till Den ansvariges kontakt; Den ansvarige kan inom den tiden invända av rimliga dataskyddsskäl, och om parterna inte kommer överens kan Den ansvarige säga upp den berörda tjänsten och få återbetalning för den outnyttjade tiden.',
        { table: { head: ['Underbiträde', 'Ändamål', 'Plats', 'Gäller för'], rows: [
          ['Cloudflare, Inc.', 'E-postvidarebefordran för support och försäljningskorrespondens; webbplatsstatistik', 'EU och USA', 'Support via e-post'],
          ['GitHub, Inc. (Microsoft)', 'Hosting av webbplatsen; ärendehantering om Den ansvarige rapporterar ett ärende där', 'USA', 'Webbplats, publika ärenden'],
          ['[HOSTINGLEVERANTÖR FÖR CLOUD, OM DEN ERBJUDS]', 'Infrastruktur för en hostad Cloud-tjänst', '[REGION]', 'Endast hostad Cloud, erbjuds inte än'],
          ['[E-POSTLEVERANTÖR]', 'Postlåda för supportmejl', '[REGION]', 'Support via e-post'],
        ] } },
        'Listan är ett utkast och bekräftas mot de leverantörer som faktiskt används innan första kundbeställningen.',
      ]],
      ['Internationella överföringar', 'Personuppgifter behandlas inom EU/EES när det är möjligt. Överföringar till land utan beslut om adekvat skyddsnivå grundas på EU-US Data Privacy Framework när mottagaren är certifierad, eller på kommissionens standardavtalsklausuler (modul 2 eller 3), som genom hänvisning ingår i denna DPA.'],
      ['Granskningar', 'Biträdet lämnar på begäran den information som behövs för att visa efterlevnad och tillåter granskning av Den ansvarige eller en revisor som denne utser, högst en gång per år (eller efter en incident), med 30 dagars varsel, under kontorstid, under sekretess och på Den ansvariges bekostnad.'],
      ['Ansvar', 'Ansvar enligt denna DPA följer begränsningen i den Kommersiella licensen. Inget begränsar de registrerades rättigheter.'],
      ['Företräde, lag', 'Om DPA:n står i strid med den Kommersiella licensen om behandling av personuppgifter gäller DPA:n. {{legal.governingLaw}} gäller och tvister hanteras enligt den Kommersiella licensen.'],
    ],
  },
  refund: {
    title: 'Återbetalningspolicy',
    sections: [
      ['Community-utgåvan', 'Community-utgåvan är gratis; det finns inget att återbetala.'],
      ['Företagskunder', 'Om du köper ett Business- eller Enterprise-abonnemang för första gången och det inte passar, säg till inom {{legal.refundDays}} dagar från beställningsdatum så återbetalar vi avgifterna du betalat för den första perioden och avslutar abonnemanget. [FÖRESLAGEN TID, SKA BEKRÄFTAS] Du kan först prova programvaran utan kommersiell licens med Community-utgåvan och demon.'],
      ['Förnyelser och uppsägning under löpande period', 'Förnyelser återbetalas inte när den nya perioden har börjat, så säg upp före den uppsägningstid som anges i den Kommersiella licensen. Om du säger upp under löpande period gäller abonnemanget till slutet av den betalda perioden och avgifter för den oanvända delen återbetalas inte, utom när vi gjort ett väsentligt avtalsbrott eller garantins rättsmedel i den Kommersiella licensen gäller.'],
      ['Konsumenter', 'Den Kommersiella licensen är avsedd för företagskunder. Om du ändå är konsument inom EU har du enligt lag rätt att frånträda ett distansköp inom {{legal.consumerWithdrawalDays}} dagar utan att ange skäl. För digitalt innehåll som levereras direkt förloras rätten när du bett oss börja och bekräftat att du förlorar den. Tvingande konsumenträttigheter begränsas inte av något här.'],
      ['Så begär du återbetalning', 'Skriv till {{company.email}} med ordernumret. Godkända återbetalningar görs till ursprunglig betalningsmetod inom 14 dagar. Fakturerade belopp krediteras eller betalas tillbaka till det fakturerade kontot.'],
      ['Skatter och avgifter', 'Återbetalningen inkluderar moms som betalats på de återbetalda avgifterna. Tredje parts betalningsavgifter återbetalas endast där lagen kräver det.'],
    ],
  },
  imprint: {
    title: 'Företagsuppgifter',
    sections: [
      ['Leverantör', 'Firma: {{company.legalName}}. Organisationsnummer: {{company.orgNumber}}. Momsregistreringsnummer: {{company.vatNumber}}. Postadress: {{company.address}}.'],
      ['Kontakt', 'E-post: {{company.email}}. Säkerhetsrapporter: {{company.securityEmail}}. Integritetsärenden: {{company.privacyEmail}}.'],
      ['Juridiska dokument', 'Vår integritetspolicy, cookiepolicy, webbplatsvillkor, Kommersiell licens, support- och SLA-policy, personuppgiftsbiträdesavtal, återbetalningspolicy, tillgänglighetsredogörelse och varumärkespolicy länkas i sidfoten på varje sida.'],
      ['Status', 'Uppgifterna krävs för en kommersiell webbplats enligt lagen om elektronisk handel. Fält som visas markerade inom hakparenteser är inte ifyllda ännu.'],
    ],
  },
  accessibility: {
    title: 'Tillgänglighetsredogörelse',
    sections: [
      ['Vårt mål', 'Vi siktar på WCAG 2.2 nivå AA för webbplatsen och produkten. Webbplatsen använder semantisk HTML, tangentbordsnavigering, synlig fokus, tillräcklig kontrast och respekterar ditt ljusa eller mörka läge samt inställningen för minskad rörelse. Produkten har automatiska tillgänglighetstester (axe) för sina vyer.'],
      ['Rättslig status', 'Den europeiska tillgänglighetsakten gäller vissa konsumenttjänster från juni 2025, och mikroföretag som tillhandahåller tjänster är undantagna. Vi publicerar redogörelsen frivilligt; om någon del gäller oss ingår i den pågående juridiska granskningen.'],
      ['Kända begränsningar', 'Ingen formell granskning har gjorts. Vissa skärmbilder kan sakna fullständiga textalternativ, och datatunga diagram är svårare att använda med skärmläsare än tabeller. De maskinöversatta tyska, franska och nederländska sidorna har inte granskats av modersmålstalare.'],
      ['Rapportera ett problem', 'Skriv till {{company.email}} och beskriv sidan och problemet. Vi siktar på att svara inom fem arbetsdagar. Om vi inte kan hjälpa kan du kontakta Post- och telestyrelsen (PTS), som har tillsyn över tillgänglighet i Sverige.'],
      ['Datum', 'Upprättad {{legal.effectiveDate}}, baserad på vår egen genomgång.'],
    ],
  },
  trademark: {
    title: 'Varumärkespolicy',
    sections: [
      ['Status', 'Kpivia är ett arbetsnamn. Det är inte registrerat som varumärke och en sökning i varumärkesregister är inte genomförd. Namn och logotyp kan ändras. Varumärkesrättigheter, registrerade eller ej, tillhör {{company.legalName}}.'],
      ['Vad du får göra', [
        '- säga att du använder, driftar eller integrerar Kpivia, och länka till webbplatsen;',
        '- skriva om, recensera eller jämföra Kpivia och använda namnet korrekt;',
        '- kalla ett kompatibelt tillägg eller en integration "för Kpivia" eller "fungerar med Kpivia".',
      ]],
      ['Vad du inte får göra', [
        '- antyda att din produkt, tjänst eller ditt företag är gjort, godkänt eller sponsrat av projektet eller av oss;',
        '- använda namnet eller logotypen i din egen produkt, ditt företag, din domän eller ditt namn i sociala medier, eller så att det kan förväxlas med vårt;',
        '- använda logotypen utan tillstånd.',
      ]],
      ['Ändrade versioner', 'AGPL ger dig rätt att ändra koden. Om du distribuerar en ändrad version eller erbjuder den som tjänst, kalla den något annat och ta bort vår logotyp, så att användare inte vilseleds om ursprunget. Oförändrad vidaredistribution får behålla namnet.'],
      ['Kommersiella utgåvor', 'Business och Enterprise licensieras under Kommersiell licens. Återförsäljning, hosting åt andra eller white-label kräver ett separat skriftligt avtal.'],
      ['Rapportera missbruk', 'Skriv till {{company.email}} med en länk eller skärmbild. Vi reder hellre ut ett missförstånd än inleder en tvist.'],
    ],
  },
};
