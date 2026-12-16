// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import type { FnDoc } from './formula'

/**
 * Swedish function descriptions, by function name. Functions without an entry
 * keep the English text from the catalogue (the server's or the built-in one).
 */
const SV: Record<string, string> = {
  SUM: 'Summerar värdena. Lägg till BY för ett värde per grupp.',
  AVERAGE: 'Medelvärde av värdena. Lägg till BY för ett värde per grupp.',
  COUNTD: 'Räknar de olika värdena. Lägg till BY för ett värde per grupp.',
  MIN: 'Minsta värdet. Lägg till BY för ett värde per grupp.',
  MAX: 'Största värdet. Lägg till BY för ett värde per grupp.',
  MEDIAN: 'Mittenvärdet. Lägg till BY för ett värde per grupp.',
  COUNT: 'Räknar värden som inte är tomma. COUNT() räknar rader.',
  SUMIFS: 'Summerar raderna som uppfyller alla villkor. Villkor är test som region = "EU".',
  AVERAGEIFS:
    'Medelvärde av raderna som uppfyller alla villkor. Villkor är test som region = "EU".',
  MAXIFS: 'Största värdet bland raderna som uppfyller alla villkor.',
  MINIFS: 'Minsta värdet bland raderna som uppfyller alla villkor.',
  COUNTIFS: 'Räknar raderna som uppfyller alla villkor.',
  SHARE: 'Varje rad som andel av gruppens summa (av totalsumman utan BY).',
  RANK: 'Placering inom gruppen, 1 är störst. Använd RANK(...) <= 3 för de tre största per grupp.',
  QUANTILE_BUCKET: 'Delar raderna i lika stora lådor, märkta Q1 till Qn (4 ger kvartiler).',
  RUNNING_SUM: 'Löpande summa i ORDER BY-ordning (radordning utan), omstartad i varje grupp.',
  MOVING_AVG: 'Medelvärde av nuvarande och föregående rader.',
  LAG: 'Värdet från en tidigare rad (1 rad bakåt som standard). Tomt före gruppens första rad.',
  ABS: 'Absolutbelopp.',
  ROUND: 'Avrundar till ett antal decimaler.',
  FLOOR: 'Avrundar nedåt.',
  CEILING: 'Avrundar uppåt.',
  SQRT: 'Kvadratrot.',
  LN: 'Naturlig logaritm.',
  POWER: 'Upphöjt till.',
  MOD: 'Resten efter division.',
  LEAST: 'Minsta av flera värden på en rad.',
  GREATEST: 'Största av flera värden på en rad.',
  BUCKET:
    'Grupperar ett tal i intervall. BUCKET(revenue, 100, 500) ger "under 100", "100 to 500" och "500 and over".',
  IF: 'Väljer ett värde beroende på ett test.',
  IFS: 'Första träffande testet vinner. Använd TRUE som sista test för "annars".',
  SWITCH: 'Översätter exakta värden till resultat.',
  AND: 'Sant när alla är sanna.',
  OR: 'Sant när någon är sann.',
  NOT: 'Vänder sant och falskt.',
  IFERROR: 'Använder reservvärdet när värdet är tomt, till exempel efter division med noll.',
  COALESCE: 'Första värdet som inte är tomt.',
  ISBLANK: 'Sant när värdet är tomt.',
  BETWEEN: 'Sant när lågt ≤ tal ≤ högt.',
  UPPER: 'Versaler.',
  LOWER: 'Gemener.',
  TRIM: 'Tar bort mellanslag i båda ändar.',
  LEN: 'Antal tecken.',
  LEFT: 'De första tecknen.',
  RIGHT: 'De sista tecknen.',
  CONCAT: 'Slår ihop värden till text. Operatorn & gör detsamma.',
  CONTAINS: 'Sant när texten innehåller delen (skiftlägesokänsligt).',
  SUBSTITUTE: 'Byter ut text.',
  TEXT: 'Gör om till text.',
  VALUE: 'Gör om text till ett tal.',
  YEAR: 'Året för ett datum.',
  MONTH: 'Månad 1 till 12.',
  DAY: 'Dag i månaden.',
  QUARTER: 'Kvartal 1 till 4.',
  MONTHSTART: 'Första dagen i månaden, praktiskt för att gruppera per månad.',
  DATEDIFF: 'Antal dagar mellan två datum.',
  TODAY: 'Dagens datum.',
}

/** Swedish descriptions where we have them, the original text otherwise. */
export function localizeDocs(docs: readonly FnDoc[], language: string): readonly FnDoc[] {
  if (!language.toLowerCase().startsWith('sv')) return docs
  return docs.map((d) => {
    const description = SV[d.name.toUpperCase()]
    return description ? { ...d, description } : d
  })
}
