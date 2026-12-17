-- arithmetic
WITH kpv_base AS (SELECT region, product, revenue, qty, day FROM sales), kpv_1 AS (SELECT "region", "product", "revenue", "qty", "day", (("revenue" * 1.25) - (CAST("qty" AS BINARY_DOUBLE) / NULLIF(CAST(3 AS BINARY_DOUBLE), 0))) AS "X" FROM kpv_base) SELECT "region", "product", "revenue", "qty", "day", "X" FROM kpv_1 ORDER BY "region" ASC NULLS LAST, "product" ASC NULLS LAST, "revenue" ASC NULLS LAST, "qty" ASC NULLS LAST, "day" ASC NULLS LAST, "X" ASC NULLS LAST FETCH NEXT 1000 ROWS ONLY
-- args: []

-- safe divide
WITH kpv_base AS (SELECT region, product, revenue, qty, day FROM sales), kpv_1 AS (SELECT "region", "product", "revenue", "qty", "day", (CAST("revenue" AS BINARY_DOUBLE) / NULLIF(CAST("qty" AS BINARY_DOUBLE), 0)) AS "X" FROM kpv_base) SELECT "region", "product", "revenue", "qty", "day", "X" FROM kpv_1 ORDER BY "region" ASC NULLS LAST, "product" ASC NULLS LAST, "revenue" ASC NULLS LAST, "qty" ASC NULLS LAST, "day" ASC NULLS LAST, "X" ASC NULLS LAST FETCH NEXT 1000 ROWS ONLY
-- args: []

-- text
WITH kpv_base AS (SELECT region, product, revenue, qty, day FROM sales), kpv_1 AS (SELECT "region", "product", "revenue", "qty", "day", CONCAT(COALESCE(CONCAT(COALESCE(UPPER("region"), CAST(:1 AS VARCHAR2(4000))), COALESCE(CAST(:2 AS VARCHAR2(4000)), CAST(:3 AS VARCHAR2(4000)))), CAST(:4 AS VARCHAR2(4000))), COALESCE(SUBSTR("product", 1, 2), CAST(:5 AS VARCHAR2(4000)))) AS "X" FROM kpv_base) SELECT "region", "product", "revenue", "qty", "day", "X" FROM kpv_1 ORDER BY "region" ASC NULLS LAST, "product" ASC NULLS LAST, "revenue" ASC NULLS LAST, "qty" ASC NULLS LAST, "day" ASC NULLS LAST, "X" ASC NULLS LAST FETCH NEXT 1000 ROWS ONLY
-- args: [ -   ]

-- logic
WITH kpv_base AS (SELECT region, product, revenue, qty, day FROM sales), kpv_1 AS (SELECT "region", "product", "revenue", "qty", "day", CASE WHEN ("revenue" > 500) THEN CAST(:1 AS VARCHAR2(4000)) WHEN (CASE WHEN ("revenue" > 100) THEN CAST(1 AS BOOLEAN) WHEN NOT ("revenue" > 100) THEN CAST(0 AS BOOLEAN) ELSE NULL END = CAST(1 AS BOOLEAN)) THEN CAST(:2 AS VARCHAR2(4000)) WHEN (CASE WHEN (1 = 1) THEN CAST(1 AS BOOLEAN) WHEN NOT (1 = 1) THEN CAST(0 AS BOOLEAN) ELSE NULL END = CAST(1 AS BOOLEAN)) THEN CAST(:3 AS VARCHAR2(4000)) ELSE NULL END AS "X" FROM kpv_base) SELECT "region", "product", "revenue", "qty", "day", "X" FROM kpv_1 ORDER BY "region" ASC NULLS LAST, "product" ASC NULLS LAST, "revenue" ASC NULLS LAST, "qty" ASC NULLS LAST, "day" ASC NULLS LAST, "X" ASC NULLS LAST FETCH NEXT 1000 ROWS ONLY
-- args: [high mid low]

-- switch
WITH kpv_base AS (SELECT region, product, revenue, qty, day FROM sales), kpv_1 AS (SELECT "region", "product", "revenue", "qty", "day", CASE WHEN ("region" = CAST(:1 AS VARCHAR2(4000))) THEN 1 WHEN ("region" = CAST(:2 AS VARCHAR2(4000))) THEN 2 ELSE 0 END AS "X" FROM kpv_base) SELECT "region", "product", "revenue", "qty", "day", "X" FROM kpv_1 ORDER BY "region" ASC NULLS LAST, "product" ASC NULLS LAST, "revenue" ASC NULLS LAST, "qty" ASC NULLS LAST, "day" ASC NULLS LAST, "X" ASC NULLS LAST FETCH NEXT 1000 ROWS ONLY
-- args: [North South]

-- iferror
WITH kpv_base AS (SELECT region, product, revenue, qty, day FROM sales), kpv_1 AS (SELECT "region", "product", "revenue", "qty", "day", COALESCE((CAST("revenue" AS BINARY_DOUBLE) / NULLIF(CAST("qty" AS BINARY_DOUBLE), 0)), 0) AS "X" FROM kpv_base) SELECT "region", "product", "revenue", "qty", "day", "X" FROM kpv_1 ORDER BY "region" ASC NULLS LAST, "product" ASC NULLS LAST, "revenue" ASC NULLS LAST, "qty" ASC NULLS LAST, "day" ASC NULLS LAST, "X" ASC NULLS LAST FETCH NEXT 1000 ROWS ONLY
-- args: []

-- dates
WITH kpv_base AS (SELECT region, product, revenue, qty, day FROM sales), kpv_1 AS (SELECT "region", "product", "revenue", "qty", "day", ("day" + 7) AS "X" FROM kpv_base) SELECT "region", "product", "revenue", "qty", "day", "X" FROM kpv_1 ORDER BY "region" ASC NULLS LAST, "product" ASC NULLS LAST, "revenue" ASC NULLS LAST, "qty" ASC NULLS LAST, "day" ASC NULLS LAST, "X" ASC NULLS LAST FETCH NEXT 1000 ROWS ONLY
-- args: []

-- date trunc
WITH kpv_base AS (SELECT region, product, revenue, qty, day FROM sales), kpv_1 AS (SELECT "region", "product", "revenue", "qty", "day", TRUNC("day", 'MM') AS "X" FROM kpv_base) SELECT "region", "product", "revenue", "qty", "day", "X" FROM kpv_1 ORDER BY "region" ASC NULLS LAST, "product" ASC NULLS LAST, "revenue" ASC NULLS LAST, "qty" ASC NULLS LAST, "day" ASC NULLS LAST, "X" ASC NULLS LAST FETCH NEXT 1000 ROWS ONLY
-- args: []

-- end of month
WITH kpv_base AS (SELECT region, product, revenue, qty, day FROM sales), kpv_1 AS (SELECT "region", "product", "revenue", "qty", "day", ((ADD_MONTHS(TRUNC(TRUNC("day", 'MM'), 'MM'), 1) + (LEAST(EXTRACT(DAY FROM TRUNC("day", 'MM')), EXTRACT(DAY FROM LAST_DAY(ADD_MONTHS(TRUNC(TRUNC("day", 'MM'), 'MM'), 1)))) - 1) + (TRUNC("day", 'MM') - TRUNC(TRUNC("day", 'MM')))) + -1) AS "X" FROM kpv_base) SELECT "region", "product", "revenue", "qty", "day", "X" FROM kpv_1 ORDER BY "region" ASC NULLS LAST, "product" ASC NULLS LAST, "revenue" ASC NULLS LAST, "qty" ASC NULLS LAST, "day" ASC NULLS LAST, "X" ASC NULLS LAST FETCH NEXT 1000 ROWS ONLY
-- args: []

-- group by
WITH kpv_base AS (SELECT region, product, revenue, qty, day FROM sales), kpv_1 AS (SELECT "region", "product", "revenue", "qty", "day", (CAST("revenue" AS BINARY_DOUBLE) / NULLIF(CAST(SUM("revenue") OVER (PARTITION BY "region") AS BINARY_DOUBLE), 0)) AS "X" FROM kpv_base) SELECT "region", "product", "revenue", "qty", "day", "X" FROM kpv_1 ORDER BY "region" ASC NULLS LAST, "product" ASC NULLS LAST, "revenue" ASC NULLS LAST, "qty" ASC NULLS LAST, "day" ASC NULLS LAST, "X" ASC NULLS LAST FETCH NEXT 1000 ROWS ONLY
-- args: []

-- sumifs
WITH kpv_base AS (SELECT region, product, revenue, qty, day FROM sales), kpv_1 AS (SELECT "region", SUM(CASE WHEN ("qty" > 1) AND ("product" <> CAST(:1 AS VARCHAR2(4000))) THEN "revenue" END) AS "T" FROM kpv_base GROUP BY "region") SELECT "region", "T" FROM kpv_1 ORDER BY "region" ASC NULLS LAST, "T" ASC NULLS LAST FETCH NEXT 1000 ROWS ONLY
-- args: [B]

-- statistics
WITH kpv_base AS (SELECT region, product, revenue, qty, day FROM sales), kpv_1 AS (SELECT "region", SQRT(CASE WHEN ((SUM(CAST("revenue" AS BINARY_DOUBLE) * CAST("revenue" AS BINARY_DOUBLE)) - SUM(CAST("revenue" AS BINARY_DOUBLE)) * SUM(CAST("revenue" AS BINARY_DOUBLE)) / NULLIF(COUNT("revenue"), 0)) / NULLIF((COUNT("revenue") - 1), 0)) < 0 THEN 0 ELSE ((SUM(CAST("revenue" AS BINARY_DOUBLE) * CAST("revenue" AS BINARY_DOUBLE)) - SUM(CAST("revenue" AS BINARY_DOUBLE)) * SUM(CAST("revenue" AS BINARY_DOUBLE)) / NULLIF(COUNT("revenue"), 0)) / NULLIF((COUNT("revenue") - 1), 0)) END) AS "S", ((SUM((CASE WHEN "qty" IS NULL OR "revenue" IS NULL THEN NULL ELSE CAST("qty" AS BINARY_DOUBLE) END) * (CASE WHEN "qty" IS NULL OR "revenue" IS NULL THEN NULL ELSE CAST("revenue" AS BINARY_DOUBLE) END)) - SUM((CASE WHEN "qty" IS NULL OR "revenue" IS NULL THEN NULL ELSE CAST("qty" AS BINARY_DOUBLE) END)) * SUM((CASE WHEN "qty" IS NULL OR "revenue" IS NULL THEN NULL ELSE CAST("revenue" AS BINARY_DOUBLE) END)) / NULLIF(COUNT(CASE WHEN "qty" IS NULL OR "revenue" IS NULL THEN NULL ELSE 1 END), 0)) / NULLIF(SQRT(CASE WHEN (SUM((CASE WHEN "qty" IS NULL OR "revenue" IS NULL THEN NULL ELSE CAST("qty" AS BINARY_DOUBLE) END) * (CASE WHEN "qty" IS NULL OR "revenue" IS NULL THEN NULL ELSE CAST("qty" AS BINARY_DOUBLE) END)) - SUM((CASE WHEN "qty" IS NULL OR "revenue" IS NULL THEN NULL ELSE CAST("qty" AS BINARY_DOUBLE) END)) * SUM((CASE WHEN "qty" IS NULL OR "revenue" IS NULL THEN NULL ELSE CAST("qty" AS BINARY_DOUBLE) END)) / NULLIF(COUNT(CASE WHEN "qty" IS NULL OR "revenue" IS NULL THEN NULL ELSE 1 END), 0)) * (SUM((CASE WHEN "qty" IS NULL OR "revenue" IS NULL THEN NULL ELSE CAST("revenue" AS BINARY_DOUBLE) END) * (CASE WHEN "qty" IS NULL OR "revenue" IS NULL THEN NULL ELSE CAST("revenue" AS BINARY_DOUBLE) END)) - SUM((CASE WHEN "qty" IS NULL OR "revenue" IS NULL THEN NULL ELSE CAST("revenue" AS BINARY_DOUBLE) END)) * SUM((CASE WHEN "qty" IS NULL OR "revenue" IS NULL THEN NULL ELSE CAST("revenue" AS BINARY_DOUBLE) END)) / NULLIF(COUNT(CASE WHEN "qty" IS NULL OR "revenue" IS NULL THEN NULL ELSE 1 END), 0)) < 0 THEN 0 ELSE (SUM((CASE WHEN "qty" IS NULL OR "revenue" IS NULL THEN NULL ELSE CAST("qty" AS BINARY_DOUBLE) END) * (CASE WHEN "qty" IS NULL OR "revenue" IS NULL THEN NULL ELSE CAST("qty" AS BINARY_DOUBLE) END)) - SUM((CASE WHEN "qty" IS NULL OR "revenue" IS NULL THEN NULL ELSE CAST("qty" AS BINARY_DOUBLE) END)) * SUM((CASE WHEN "qty" IS NULL OR "revenue" IS NULL THEN NULL ELSE CAST("qty" AS BINARY_DOUBLE) END)) / NULLIF(COUNT(CASE WHEN "qty" IS NULL OR "revenue" IS NULL THEN NULL ELSE 1 END), 0)) * (SUM((CASE WHEN "qty" IS NULL OR "revenue" IS NULL THEN NULL ELSE CAST("revenue" AS BINARY_DOUBLE) END) * (CASE WHEN "qty" IS NULL OR "revenue" IS NULL THEN NULL ELSE CAST("revenue" AS BINARY_DOUBLE) END)) - SUM((CASE WHEN "qty" IS NULL OR "revenue" IS NULL THEN NULL ELSE CAST("revenue" AS BINARY_DOUBLE) END)) * SUM((CASE WHEN "qty" IS NULL OR "revenue" IS NULL THEN NULL ELSE CAST("revenue" AS BINARY_DOUBLE) END)) / NULLIF(COUNT(CASE WHEN "qty" IS NULL OR "revenue" IS NULL THEN NULL ELSE 1 END), 0)) END), 0)) AS "C" FROM kpv_base GROUP BY "region") SELECT "region", "S", "C" FROM kpv_1 ORDER BY "region" ASC NULLS LAST, "S" ASC NULLS LAST, "C" ASC NULLS LAST FETCH NEXT 1000 ROWS ONLY
-- args: []

-- running sum
WITH kpv_base AS (SELECT region, product, revenue, qty, day FROM sales), kpv_1 AS (SELECT "region", "product", "revenue", "qty", "day", SUM("revenue") OVER (PARTITION BY "region" ORDER BY "day" ASC NULLS LAST ROWS BETWEEN UNBOUNDED PRECEDING AND CURRENT ROW) AS "X" FROM kpv_base) SELECT "region", "product", "revenue", "qty", "day", "X" FROM kpv_1 ORDER BY "region" ASC NULLS LAST, "product" ASC NULLS LAST, "revenue" ASC NULLS LAST, "qty" ASC NULLS LAST, "day" ASC NULLS LAST, "X" ASC NULLS LAST FETCH NEXT 1000 ROWS ONLY
-- args: []

-- lag
WITH kpv_base AS (SELECT region, product, revenue, qty, day FROM sales), kpv_1 AS (SELECT "region", "product", "revenue", "qty", "day", LAG("revenue", 1) OVER (PARTITION BY "region" ORDER BY "day" ASC NULLS LAST) AS "X" FROM kpv_base) SELECT "region", "product", "revenue", "qty", "day", "X" FROM kpv_1 ORDER BY "region" ASC NULLS LAST, "product" ASC NULLS LAST, "revenue" ASC NULLS LAST, "qty" ASC NULLS LAST, "day" ASC NULLS LAST, "X" ASC NULLS LAST FETCH NEXT 1000 ROWS ONLY
-- args: []

-- moving average
WITH kpv_base AS (SELECT region, product, revenue, qty, day FROM sales), kpv_1 AS (SELECT "region", "product", "revenue", "qty", "day", AVG("revenue") OVER (ORDER BY "day" ASC NULLS LAST ROWS BETWEEN 2 PRECEDING AND CURRENT ROW) AS "X" FROM kpv_base) SELECT "region", "product", "revenue", "qty", "day", "X" FROM kpv_1 ORDER BY "region" ASC NULLS LAST, "product" ASC NULLS LAST, "revenue" ASC NULLS LAST, "qty" ASC NULLS LAST, "day" ASC NULLS LAST, "X" ASC NULLS LAST FETCH NEXT 1000 ROWS ONLY
-- args: []

-- rank
WITH kpv_base AS (SELECT region, product, revenue, qty, day FROM sales), kpv_1 AS (SELECT "region", "product", "revenue", "qty", "day", RANK() OVER (PARTITION BY "region" ORDER BY "revenue" DESC NULLS LAST) AS "X" FROM kpv_base) SELECT "region", "product", "revenue", "qty", "day", "X" FROM kpv_1 ORDER BY "region" ASC NULLS LAST, "product" ASC NULLS LAST, "revenue" ASC NULLS LAST, "qty" ASC NULLS LAST, "day" ASC NULLS LAST, "X" ASC NULLS LAST FETCH NEXT 1000 ROWS ONLY
-- args: []

-- percent of total
WITH kpv_base AS (SELECT region, product, revenue, qty, day FROM sales), kpv_1 AS (SELECT "region", "product", "revenue", "qty", "day", (CAST("revenue" AS BINARY_DOUBLE) / NULLIF(CAST(SUM("revenue") OVER (PARTITION BY "region") AS BINARY_DOUBLE), 0)) AS "X" FROM kpv_base) SELECT "region", "product", "revenue", "qty", "day", "X" FROM kpv_1 ORDER BY "region" ASC NULLS LAST, "product" ASC NULLS LAST, "revenue" ASC NULLS LAST, "qty" ASC NULLS LAST, "day" ASC NULLS LAST, "X" ASC NULLS LAST FETCH NEXT 1000 ROWS ONLY
-- args: []

-- ntile
WITH kpv_base AS (SELECT region, product, revenue, qty, day FROM sales), kpv_1 AS (SELECT "region", "product", "revenue", "qty", "day", NTILE(4) OVER (ORDER BY "revenue" ASC NULLS LAST) AS "X" FROM kpv_base) SELECT "region", "product", "revenue", "qty", "day", "X" FROM kpv_1 ORDER BY "region" ASC NULLS LAST, "product" ASC NULLS LAST, "revenue" ASC NULLS LAST, "qty" ASC NULLS LAST, "day" ASC NULLS LAST, "X" ASC NULLS LAST FETCH NEXT 1000 ROWS ONLY
-- args: []

-- rich
WITH kpv_base AS (SELECT region, product, revenue, qty, day FROM sales), kpv_1 AS (SELECT "region", "product", "revenue", "qty", "day", CASE WHEN "revenue" IS NULL THEN NULL WHEN "revenue" < 100 THEN CAST(:1 AS VARCHAR2(4000)) WHEN "revenue" < 500 THEN CAST(:2 AS VARCHAR2(4000)) ELSE CAST(:3 AS VARCHAR2(4000)) END AS "Band", CASE WHEN "revenue" IS NULL THEN NULL WHEN "revenue" < 100 THEN 1 WHEN "revenue" < 500 THEN 2 ELSE 3 END AS "__o0" FROM kpv_base), kpv_2 AS (SELECT "region", "product", "revenue", "qty", "day", "Band", "__o0", CASE WHEN (("region" = CAST(:4 AS VARCHAR2(4000))) AND ("revenue" > 5)) THEN CAST(:5 AS VARCHAR2(4000)) ELSE CAST(:6 AS VARCHAR2(4000)) END AS "Tier", CASE WHEN (("region" = CAST(:7 AS VARCHAR2(4000))) AND ("revenue" > 5)) THEN 1 ELSE 2 END AS "__o1" FROM kpv_1), kpv_3 AS (SELECT "region", "product", "revenue", "qty", "day", "Band", "__o0", "Tier", "__o1", CONCAT(COALESCE(CAST(COALESCE((CAST("revenue" AS BINARY_DOUBLE) / NULLIF(CAST(SUM("revenue") OVER (PARTITION BY "region") AS BINARY_DOUBLE), 0)), 0) AS VARCHAR2(4000)), CAST(:8 AS VARCHAR2(4000))), COALESCE(CAST(:9 AS VARCHAR2(4000)), CAST(:10 AS VARCHAR2(4000)))) AS "Share" FROM kpv_2), kpv_4 AS (SELECT "region", "product", "revenue", "qty", "day", "Band", "__o0", "Tier", "__o1", "Share", SUM("revenue") OVER (PARTITION BY "region") AS "__w1" FROM kpv_3), kpv_5 AS (SELECT "region", "product", "revenue", "qty", "day", "Band", "__o0", "Tier", "__o1", "Share" FROM kpv_4 WHERE ("__w1" > 5)), kpv_6 AS (SELECT "region", "product", "revenue", "qty", "day", "Band", "__o0", "Tier", "__o1", "Share", ROW_NUMBER() OVER (PARTITION BY "region" ORDER BY "revenue" DESC NULLS LAST) AS "__w1" FROM kpv_5), kpv_7 AS (SELECT "region", "product", "revenue", "qty", "day", "Band", "__o0", "Tier", "__o1", "Share" FROM kpv_6 WHERE ("__w1" <= 3)), kpv_8 AS (SELECT "region", "Band", "__o0", SUM(CASE WHEN ("qty" > 1) AND ("product" <> CAST(:11 AS VARCHAR2(4000))) THEN "revenue" END) AS "Total", COUNT(*) AS "N" FROM kpv_7 GROUP BY "region", "Band", "__o0") SELECT "region", "Band", "Total", "N" FROM kpv_8 ORDER BY "region" ASC NULLS LAST, "__o0" ASC NULLS LAST, "Band" ASC NULLS LAST, "Total" ASC NULLS LAST, "N" ASC NULLS LAST FETCH NEXT 1000 ROWS ONLY
-- args: [Under 100 100 to 500 500 and over North N rest North  x  B]

