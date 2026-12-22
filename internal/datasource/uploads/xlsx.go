// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package uploads

import (
	"encoding/csv"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/xuri/excelize/v2"
)

// unzipRatio is how much larger than the upload limit a workbook's contents
// may be. Spreadsheet XML often compresses about tenfold.
const unzipRatio = 12

// xlsxToCSV writes the first sheet of a workbook as CSV. Cells are taken as
// displayed (formatted), and DuckDB infers types from the CSV. Unzipping
// is bounded so a small compressed workbook cannot expand without limit.
// Large sheets are unzipped to temporary files next to the output: the
// system's temporary directory is often a small tmpfs.
func xlsxToCSV(from, to string, maxBytes int64) error {
	f, err := excelize.OpenFile(from, excelize.Options{
		TmpDir:            filepath.Dir(to),
		UnzipSizeLimit:    unzipRatio * maxBytes,
		UnzipXMLSizeLimit: 16 << 20,
	})
	if err != nil {
		return fmt.Errorf("%w: not a readable Excel workbook (.xlsx)", ErrInvalid)
	}
	defer func() { _ = f.Close() }()
	sheets := f.GetSheetList()
	if len(sheets) == 0 {
		return fmt.Errorf("%w: the workbook has no sheets", ErrInvalid)
	}
	rows, err := f.Rows(sheets[0])
	if err != nil {
		return fmt.Errorf("%w: the first sheet could not be read", ErrInvalid)
	}
	defer func() { _ = rows.Close() }()
	out, err := os.OpenFile(to, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600) // #nosec G304 -- staging path built by Stage
	if err != nil {
		return err
	}
	w := csv.NewWriter(out)
	width := -1
	var written int64
	for rows.Next() {
		cols, err := rows.Columns()
		if err != nil {
			_ = out.Close()
			return fmt.Errorf("%w: the first sheet could not be read", ErrInvalid)
		}
		if width < 0 {
			if len(cols) == 0 {
				continue // leading empty rows
			}
			width = len(cols)
		}
		// Rows may be shorter (trailing empty cells) or longer than the
		// header; CSV needs a fixed width.
		for len(cols) < width {
			cols = append(cols, "")
		}
		cols = cols[:width]
		for _, c := range cols {
			written += int64(len(c)) + 1
		}
		if written > unzipRatio*maxBytes {
			_ = out.Close()
			return fmt.Errorf("%w: the sheet is too large", ErrTooLarge)
		}
		if err := w.Write(cols); err != nil {
			_ = out.Close()
			return err
		}
	}
	w.Flush()
	if err := errors.Join(w.Error(), rows.Error()); err != nil {
		_ = out.Close()
		return err
	}
	if width < 0 {
		_ = out.Close()
		return fmt.Errorf("%w: the first sheet is empty", ErrInvalid)
	}
	return out.Close()
}
