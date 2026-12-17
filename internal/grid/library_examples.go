// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package grid

// Documentation that is added once every function is registered (this file
// sorts after the others, so its init runs last): examples for the functions
// that were registered without one, and the documented fallbacks.
var extraExamples = map[string][]Example{
	"DATEADD":          {ex1(`DATEADD(day, 30, invoice_date)`, "Due date 30 days after the invoice")},
	"DAY":              {ex1("DAY(order_date)", "Day of the month, 1 to 31")},
	"END_OF_QUARTER":   {ex1("END_OF_QUARTER(order_date)", "Last day of the quarter")},
	"END_OF_WEEK":      {ex1("END_OF_WEEK(order_date)", "Last day of the week")},
	"END_OF_YEAR":      {ex1("END_OF_YEAR(order_date)", "31 December of the year")},
	"EOMONTH":          {ex1("EOMONTH(order_date)", "Last day of the month")},
	"HOUR":             {ex1("HOUR(created_at)", "Hour of the day, 0 to 23")},
	"ISWEEKEND":        {ex1("ISWEEKEND(order_date)", "Orders placed on a Saturday or Sunday")},
	"MONTH":            {ex1("MONTH(order_date)", "Month number, 1 to 12")},
	"QUARTER":          {ex1("QUARTER(order_date)", "Quarter number, 1 to 4")},
	"START_OF_MONTH":   {ex1("START_OF_MONTH(order_date)", "First day of the month")},
	"START_OF_QUARTER": {ex1("START_OF_QUARTER(order_date)", "First day of the quarter")},
	"START_OF_WEEK":    {ex1("START_OF_WEEK(order_date)", "Monday of the week")},
	"START_OF_YEAR":    {ex1("START_OF_YEAR(order_date)", "1 January of the year")},
	"WEEK":             {ex1("WEEK(order_date)", "ISO week number")},
	"WEEKDAY":          {ex1("WEEKDAY(order_date)", "Monday = 1 to Sunday = 7")},
	"YEAR":             {ex1("YEAR(order_date)", "Calendar year")},
	"AND":              {ex1("AND(revenue > 100, qty > 1)", "Both conditions hold")},
	"OR":               {ex1(`OR(region = "North", region = "South")`, "Either condition holds")},
	"NOT":              {ex1(`NOT(region = "North")`, "Everything but the north")},
	"XOR":              {ex1("XOR(revenue > 100, qty > 1)", "Exactly one condition holds")},
	"COALESCE":         {ex1("COALESCE(mobile, phone, email)", "The first contact detail that exists")},
	"ISBLANK":          {ex1("ISBLANK(revenue)", "Rows without a value")},
	"ISNOTBLANK":       {ex1("ISNOTBLANK(revenue)", "Rows with a value")},
	"ABS":              {ex1("ABS(balance)", "Size of a balance, ignoring its sign")},
	"ACOS":             {ex1("ACOS(0.5)", "Angle in radians whose cosine is 0.5")},
	"ASIN":             {ex1("ASIN(0.5)", "Angle in radians whose sine is 0.5")},
	"ATAN":             {ex1("ATAN(1)", "Angle in radians whose tangent is 1")},
	"CEILING":          {ex1("CEILING(qty / 12)", "Whole boxes needed")},
	"COS":              {ex1("COS(angle)", "Cosine of an angle in radians")},
	"DEGREES":          {ex1("DEGREES(angle)", "Radians to degrees")},
	"EXP":              {ex1("EXP(rate)", "e raised to a power")},
	"FLOOR":            {ex1("FLOOR(revenue)", "Round down to a whole number")},
	"INT":              {ex1("INT(revenue)", "Whole part of a number, rounded down")},
	"ISEVEN":           {ex1("ISEVEN(qty)", "Even quantities")},
	"ISODD":            {ex1("ISODD(qty)", "Odd quantities")},
	"LN":               {ex1("LN(revenue)", "Natural logarithm")},
	"LOG":              {ex1("LOG(revenue, 2)", "Logarithm to base 2")},
	"LOG10":            {ex1("LOG10(revenue)", "Order of magnitude")},
	"PI":               {ex1("PI() * radius * radius", "Area of a circle")},
	"POWER":            {ex1("POWER(1 + rate, years)", "Compound growth factor")},
	"RADIANS":          {ex1("RADIANS(degrees)", "Degrees to radians")},
	"SAFE_DIVIDE":      {ex1("SAFE_DIVIDE(revenue, qty)", "Price per unit, empty when qty is 0")},
	"SIGN":             {ex1("SIGN(revenue - budget)", "-1 under, 0 on, 1 over budget")},
	"SIN":              {ex1("SIN(angle)", "Sine of an angle in radians")},
	"SQRT":             {ex1("SQRT(area)", "Square root")},
	"SQUARE":           {ex1("SQUARE(side)", "Area of a square")},
	"TAN":              {ex1("TAN(angle)", "Tangent of an angle in radians")},
	"TRUNC":            {ex1("TRUNC(revenue / 7)", "Drop the decimals without rounding")},
	"ENDSWITH":         {ex1(`ENDSWITH(email, "@example.com")`, "Addresses at one domain")},
	"EXACT":            {ex1(`EXACT(code, "aB1")`, "Case-sensitive comparison")},
	"LEN":              {ex1("LEN(sku)", "Number of characters")},
	"LOWER":            {ex1("LOWER(email)", "Normalise before comparing")},
	"LTRIM":            {ex1("LTRIM(name)", "Remove leading spaces")},
	"MID":              {ex1("MID(sku, 2, 3)", "Three characters from the second")},
	"RIGHT":            {ex1("RIGHT(sku, 2)", "Size code at the end of a SKU")},
	"RTRIM":            {ex1("RTRIM(name)", "Remove trailing spaces")},
	"STARTSWITH":       {ex1(`STARTSWITH(sku, "AB")`, "Products of one family")},
	"SUBSTITUTE":       {ex1(`SUBSTITUTE(phone, "-", "")`, "Strip dashes from a phone number")},
	"TEXT":             {ex1(`TEXT(qty) & " pcs"`, "A number as text")},
	"TRIM":             {ex1("TRIM(name)", "Remove spaces at both ends")},
	"UPPER":            {ex1("UPPER(country)", "Capitals")},
	"VALUE":            {ex1(`VALUE("12.5") + 1`, "Text to a number")},
}

// Some engines lack a function; the compiler then says so with
// semantic.ErrUnsupported and this is what the user can do instead.
const (
	oracleDateParts = "Oracle sources have no date-part support; use an extract (DuckDB) or a date dimension in the semantic model."
	noMedian        = "MySQL, SQLite, Trino, BigQuery and SQL Server lack a grouped median; analyse an extract (DuckDB) or use a percentile in the semantic model."
)

var fallbacks = map[string]string{
	"MEDIAN": noMedian, "XLOOKUP": "ClickHouse sources cannot join lookups inline; use a join in the semantic model or an extract.",
	"DAY": oracleDateParts, "DATEDIFF": oracleDateParts, "COHORT_INDEX": oracleDateParts, "WEEK": oracleDateParts + " SQLite has no ISO week numbers either.", "HOUR": oracleDateParts, "ISWEEKEND": oracleDateParts, "MONTH": oracleDateParts, "QUARTER": oracleDateParts,
	"WEEKDAY": oracleDateParts, "YEAR": oracleDateParts,
	"YTD": oracleDateParts, "QTD": oracleDateParts, "MTD": oracleDateParts,
	"MOM": oracleDateParts, "MOM_PCT": oracleDateParts, "QOQ": oracleDateParts, "QOQ_PCT": oracleDateParts,
	"YOY": oracleDateParts, "YOY_PCT": oracleDateParts, "WOW": oracleDateParts, "WOW_PCT": oracleDateParts,
}

func init() {
	for name, ex := range extraExamples {
		f, ok := byName[name]
		if !ok {
			panic("grid: examples for unknown function " + name)
		}
		if len(f.Examples) == 0 {
			f.Examples = ex
		}
	}
	for name, fb := range fallbacks {
		f, ok := byName[name]
		if !ok {
			panic("grid: fallback for unknown function " + name)
		}
		f.Fallback = fb
	}
}
