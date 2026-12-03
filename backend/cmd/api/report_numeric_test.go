package apiapp

import (
	"bytes"
	"github.com/xuri/excelize/v2"
	"testing"
)

func TestFinancialExportCellsAreNumeric(t *testing.T) {
	sheet := reportSheet{title: "Uji angka", columns: []string{"Inventaris", "Nilai"}, rows: [][]string{{"000021", "13500.56"}, {"000022", ""}}, numericColumns: map[int]bool{1: true}}
	var buffer bytes.Buffer
	if err := sheet.excel(&buffer); err != nil {
		t.Fatal(err)
	}
	book, err := excelize.OpenReader(&buffer)
	if err != nil {
		t.Fatal(err)
	}
	defer book.Close()
	name := book.GetSheetName(0)
	kind, err := book.GetCellType(name, "B5")
	if err != nil || (kind != excelize.CellTypeNumber && kind != excelize.CellTypeUnset) {
		t.Fatal("financial value is not a numeric cell", kind, err)
	}
	if err = book.SetCellFormula(name, "C5", "SUM(B5:B6)"); err != nil {
		t.Fatal(err)
	}
	calculated, err := book.CalcCellValue(name, "C5")
	if err != nil || calculated != "13500.56" {
		t.Fatal("exported amount cannot be used in a SUM formula", calculated, err)
	}
	value, err := book.GetCellValue(name, "A5")
	if err != nil || value != "000021" {
		t.Fatal("historical inventory leading zeros lost", value, err)
	}
	value, err = book.GetCellValue(name, "B5")
	if err != nil || value != "13500.56" {
		t.Fatal("numeric amount changed", value, err)
	}
}
