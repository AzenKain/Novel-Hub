package griddoc

import (
	"fmt"
	"testing"
)

func TestFormulaOptimizationParity(t *testing.T) {
	wb := &Workbook{
		Format: "xlsx",
		Sheets: []Sheet{{
			Name: "Data",
			Rows: []Row{
				{Index: 0, Cells: []Cell{
					{Col: 0, Type: CellString, Raw: "Apple", Display: "Apple"},
					{Col: 1, Type: CellNumber, Num: 10},
					{Col: 2, Type: CellString, Raw: "*val", Display: "*val"},
					{Col: 3, Type: CellNumber, Num: 99},
				}},
				{Index: 1, Cells: []Cell{
					{Col: 0, Type: CellString, Raw: "apricot", Display: "apricot"},
					{Col: 1, Type: CellNumber, Num: 20},
					{Col: 2, Type: CellString, Raw: "b-item", Display: "b-item"},
					{Col: 3, Type: CellNumber, Num: 123},
				}},
				{Index: 2, Cells: []Cell{
					{Col: 0, Type: CellString, Raw: "Apple", Display: "Apple"},
					{Col: 1, Type: CellNumber, Num: 999},
					{Col: 2, Type: CellNumber, Num: 0},
					{Col: 3, Type: CellNumber, Num: 7},
				}},
				// Empty row gaps up to row 9 (index 9):
				{Index: 9, Cells: []Cell{
					{Col: 0, Type: CellEmpty, Formula: `VLOOKUP("apple", A1:B10, 2, FALSE)`},
					{Col: 1, Type: CellEmpty, Formula: `COUNTBLANK(A1:A9)`},
					{Col: 2, Type: CellEmpty, Formula: `COUNTIF(A1:A9, "ap*")`},
					{Col: 3, Type: CellEmpty, Formula: `COUNTIF(A1:A9, "")`},
					{Col: 4, Type: CellEmpty, Formula: `SUM(B1:B9)`},
					{Col: 5, Type: CellEmpty, Formula: `MATCH("b-*", C1:C9, 0)`},
					{Col: 6, Type: CellEmpty, Formula: `XLOOKUP("*val", C1:C9, D1:D9, -1, 0)`},
					{Col: 7, Type: CellEmpty, Formula: `XLOOKUP("b*", C1:C9, D1:D9, -1, 2)`},
					{Col: 8, Type: CellEmpty, Formula: `MATCH(-0, C1:C9, 0)`},
				}},
				// Acyclic blank cascade
				{Index: 10, Cells: []Cell{
					{Col: 0, Type: CellEmpty, Formula: `=A12`},
					{Col: 1, Type: CellEmpty, Formula: `=B12`},
				}},
				{Index: 11, Cells: []Cell{
					{Col: 0, Type: CellEmpty},
					{Col: 1, Type: CellEmpty, Formula: `=A11`},
				}},
			},
			MaxRow: 12,
			MaxCol: 9,
		}},
	}

	evaluateUncachedFormulas(wb)

	got := wb.Sheets[0].Rows[3].Cells
	if got[0].Num != 10 {
		t.Fatalf("VLOOKUP first-match = %v, want 10", got[0].Num)
	}
	if got[1].Num != 6 {
		t.Fatalf("COUNTBLANK(A1:A9) = %v, want 6", got[1].Num)
	}
	if got[2].Num != 3 {
		t.Fatalf("COUNTIF(ap*) = %v, want 3", got[2].Num)
	}
	if got[3].Num != 6 {
		t.Fatalf("COUNTIF(\"\") = %v, want 6", got[3].Num)
	}
	if got[4].Num != 1029 {
		t.Fatalf("SUM(B1:B9) = %v, want 1029", got[4].Num)
	}
	if got[5].Num != 2 {
		t.Fatalf("MATCH(b-*) = %v, want 2", got[5].Num)
	}
	if got[6].Num != 99 {
		t.Fatalf("XLOOKUP literal *val (matchMode=0) = %v, want 99", got[6].Num)
	}
	if got[7].Num != 123 {
		t.Fatalf("XLOOKUP wildcard b* (matchMode=2) = %v, want 123", got[7].Num)
	}
	if got[8].Num != 3 {
		t.Fatalf("MATCH(-0 vs 0) = %v, want 3", got[8].Num)
	}
}

func BenchmarkGriddocEvalAndFormat(b *testing.B) {
	const dataRows = 400
	rows := make([]Row, 0, dataRows+10)
	for i := 0; i < dataRows; i++ {
		rows = append(rows, Row{
			Index: i,
			Cells: []Cell{
				{Col: 0, Type: CellString, Raw: fmt.Sprintf("KEY-%04d", i), Display: fmt.Sprintf("KEY-%04d", i)},
				{Col: 1, Type: CellNumber, Num: float64(i * 10)},
			},
		})
	}
	queryRow := Row{Index: dataRows}
	for c := 0; c < 40; c++ {
		queryRow.Cells = append(queryRow.Cells, Cell{
			Col:     c,
			Type:    CellEmpty,
			Formula: fmt.Sprintf(`VLOOKUP("KEY-%04d", A1:B%d, 2, FALSE)`, (c*9)%dataRows, dataRows),
		})
	}
	queryRow.Cells = append(queryRow.Cells,
		Cell{Col: 40, Type: CellEmpty, Formula: fmt.Sprintf(`SUMIF(A1:A%d, "KEY-01*", B1:B%d)`, dataRows, dataRows)},
		Cell{Col: 41, Type: CellEmpty, Formula: fmt.Sprintf(`COUNTBLANK(A1:A%d)`, dataRows+200)},
	)
	rows = append(rows, queryRow)

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		wb := &Workbook{
			Format: "xlsx",
			Styles: []Style{{NumFmt: "yyyy-mm-dd"}, {NumFmt: "#,##0.00"}},
			Sheets: []Sheet{{Name: "S1", Rows: append([]Row(nil), rows...), MaxRow: dataRows + 1, MaxCol: 42}},
		}
		wb.Sheets[0].Rows[dataRows].Cells = append([]Cell(nil), queryRow.Cells...)
		evaluateUncachedFormulas(wb)
		for r := 0; r < dataRows; r++ {
			_, _ = FormatCellValue(&wb.Sheets[0].Rows[r].Cells[1], "yyyy-mm-dd", false)
		}
	}
}
