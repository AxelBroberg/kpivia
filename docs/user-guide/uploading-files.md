# Upload files

You can analyse a spreadsheet or a data export without a database. Upload a file and Kpivia turns it into a table you can explore like any other.

::: tip What you need

- A data source of the type **Uploaded files**. If you do not have one, create it once: see below.
- A CSV, TSV, Excel or Parquet file. For Excel, the first sheet is used.
  :::

## Create a source for uploaded files

1. Select **Data sources**, then **Add data source**.
2. Choose the type **Uploaded files** and give it a **Name**, for example "Uploaded files" or "Marketing sheets".
3. Select **Add data source**.

![Adding a data source of the type Uploaded files](images/en/15-upload-source.png)

Your administrator must have enabled storage for uploaded files on the server. If uploading fails with a server error straight away, ask them to check that a data directory is configured.

## Upload a file

1. Open the source. The **Files** tab is shown.
2. Under **File**, choose the file from your computer.
3. Check the **Table** name. Kpivia suggests one from the file name. Use lowercase letters, digits and underscores, starting with a letter.
4. Choose what happens **If the table exists**:
   - **Stop**: nothing changes if a table with this name already exists (the safe default);
   - **Replace it**: the new file takes the place of the table;
   - **Add the rows**: the rows are appended, for example the next month's export.
5. Optionally set **Keep for days**. After that many days the table is removed automatically. Empty or 0 keeps it.
6. Select **Preview** to see the first rows and the column types Kpivia detected.

![The preview of customers.csv with detected column types](images/en/16-upload-preview.png)

7. If it looks right, select **Upload**.

The new table appears in the list with its number of rows and when it was updated.

![The list of uploaded tables](images/en/17-uploaded-tables.png)

## Use the table

Open [the SQL editor](sql-editor.md), choose the uploaded source and query the table by its name. To use it in the query builder, someone with the editor role first describes it in a [model](concepts.md#model).

## Tips for good files

- Put column names in the first row and nothing above it. Avoid merged cells and totals rows at the bottom.
- Keep one kind of value per column: all dates in the same format, numbers without units or thousands separators.
- To remove a table, select its delete button in the list. This also removes the stored data.
