package api

import (
	"archive/zip"
	"bytes"
	_ "embed"
	"encoding/xml"
	"fmt"
	"io"
	"strings"

	school "github.com/usememos/memos/store/volunteer"
)

// The two presentation parts come from the supplied template. The workbook is
// assembled without its external lookups, example row, or document metadata.
//
//go:embed volunteer_template/styles.xml
var hoursWorkbookStyles string

//go:embed volunteer_template/theme.xml
var hoursWorkbookTheme string

//revive:disable-next-line:unsecure-url-scheme OOXML namespace URIs are fixed identifiers, not network endpoints.
const workbookSheetNS = "http://schemas.openxmlformats.org/spreadsheetml/2006/main"

//revive:disable-next-line:unsecure-url-scheme OOXML namespace URIs are fixed identifiers, not network endpoints.
const workbookDocumentNS = "http://schemas.openxmlformats.org/officeDocument/2006/relationships"

//revive:disable-next-line:unsecure-url-scheme OOXML namespace URIs are fixed identifiers, not network endpoints.
const workbookPackageNS = "http://schemas.openxmlformats.org/package/2006/relationships"

func hoursWorkbook(batch school.HoursExport, records []school.HoursExportRow) ([]byte, error) {
	return singleSheetWorkbook("Sheet1", hoursWorkbookStyles, hoursWorkbookTheme, hoursWorksheet(batch, records))
}

func singleSheetWorkbook(name, styles, theme, sheet string) ([]byte, error) {
	var data bytes.Buffer
	book := zip.NewWriter(&data)
	parts := []struct{ name, content string }{
		{"[Content_Types].xml", `<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types">
<Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/>
<Override PartName="/xl/workbook.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.sheet.main+xml"/>
<Override PartName="/xl/worksheets/sheet1.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.worksheet+xml"/>
<Override PartName="/xl/styles.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.styles+xml"/>
<Override PartName="/xl/theme/theme1.xml" ContentType="application/vnd.openxmlformats-officedocument.theme+xml"/>
</Types>`},
		{"_rels/.rels", `<Relationships xmlns="` + workbookPackageNS + `"><Relationship Id="rId1" Type="` + workbookDocumentNS + `/officeDocument" Target="xl/workbook.xml"/></Relationships>`},
		{"xl/workbook.xml", `<workbook xmlns="` + workbookSheetNS + `" xmlns:r="` + workbookDocumentNS + `"><sheets><sheet name="` + name + `" sheetId="1" r:id="rId1"/></sheets></workbook>`},
		{"xl/_rels/workbook.xml.rels", `<Relationships xmlns="` + workbookPackageNS + `">
<Relationship Id="rId1" Type="` + workbookDocumentNS + `/worksheet" Target="worksheets/sheet1.xml"/>
<Relationship Id="rId2" Type="` + workbookDocumentNS + `/styles" Target="styles.xml"/>
<Relationship Id="rId3" Type="` + workbookDocumentNS + `/theme" Target="theme/theme1.xml"/>
</Relationships>`},
		{"xl/styles.xml", styles},
		{"xl/theme/theme1.xml", theme},
		{"xl/worksheets/sheet1.xml", sheet},
	}
	for _, part := range parts {
		entry, err := book.Create(part.name)
		if err != nil {
			return nil, err
		}
		if _, err := io.WriteString(entry, part.content); err != nil {
			return nil, err
		}
	}
	if err := book.Close(); err != nil {
		return nil, err
	}
	return data.Bytes(), nil
}

func hoursWorksheet(batch school.HoursExport, records []school.HoursExportRow) string {
	var sheet strings.Builder
	fmt.Fprintf(&sheet, `<worksheet xmlns="%s"><dimension ref="A1:J%d"/><sheetFormatPr defaultRowHeight="14.25"/><cols>`, workbookSheetNS, len(records)+2)
	for i, width := range []int{7, 19, 15, 28, 21, 17, 17, 23, 15, 15} {
		fmt.Fprintf(&sheet, `<col min="%d" max="%d" width="%d" customWidth="1"/>`, i+1, i+1, width)
	}
	sheet.WriteString(`</cols><sheetData>`)
	// The title and header rows retain the template's original styles and heights.
	sheet.WriteString(`<row r="1" ht="31.5" customHeight="1"><c r="A1" s="1" t="inlineStr"><is>
<r><rPr><b/><sz val="22"/><rFont val="微软雅黑"/><family val="2"/><charset val="134"/></rPr><t>深圳志愿者（义工）服务时间统计表</t></r>
<r><rPr><b/><sz val="10"/><rFont val="微软雅黑"/><family val="2"/><charset val="134"/></rPr><t>（用于组织管理员导入系统）</t></r>
</is></c>`)
	for column := 1; column < 10; column++ {
		writeHoursCell(&sheet, 1, column, 1, "")
	}
	sheet.WriteString(`</row><row r="2" ht="60" customHeight="1">`)
	headers := [...]string{"序号", "义工号", "姓名", "项目名称", "服务开展日期(yyyy/MM/dd)", "签到时间(HH:mm)", "签退时间(HH:mm)", "服务时长（单位：小时）", "录入人", "证明人"}
	styles := [...]int{2, 3, 2, 2, 3, 4, 4, 3, 2, 2}
	for column, header := range headers {
		writeHoursCell(&sheet, 2, column, styles[column], header)
	}
	sheet.WriteString(`</row>`)
	for i, record := range records {
		row := i + 3
		fmt.Fprintf(&sheet, `<row r="%d" ht="15" customHeight="1"><c r="A%d" s="5"><v>%d</v></c>`, row, row, i+1)
		writeHoursCell(&sheet, row, 1, 6, record.Number)
		writeHoursCell(&sheet, row, 2, 6, record.Name)
		writeHoursCell(&sheet, row, 3, 6, record.Project)
		writeHoursCell(&sheet, row, 4, 7, record.ServiceDate)
		writeHoursCell(&sheet, row, 5, 8, record.CheckIn)
		writeHoursCell(&sheet, row, 6, 9, record.CheckOut)
		fmt.Fprintf(&sheet, `<c r="H%d" s="5"><v>%d.%d</v></c>`, row, record.HourTenths/10, record.HourTenths%10)
		writeHoursCell(&sheet, row, 8, 5, "")
		proofBy := record.ProofBy
		// Older frozen batches store their shared witness on the batch.
		if proofBy == "" {
			proofBy = batch.ProofBy
		}
		writeHoursCell(&sheet, row, 9, 10, proofBy)
		sheet.WriteString(`</row>`)
	}
	sheet.WriteString(`</sheetData><mergeCells count="1"><mergeCell ref="A1:J1"/></mergeCells></worksheet>`)
	return sheet.String()
}

func writeHoursCell(sheet *strings.Builder, row, column, style int, value string) {
	fmt.Fprintf(sheet, `<c r="%c%d" s="%d"`, 'A'+column, row, style)
	if value == "" {
		sheet.WriteString(`/>`)
		return
	}
	sheet.WriteString(` t="inlineStr"><is><t xml:space="preserve">`)
	_ = xml.EscapeText(sheet, []byte(value))
	sheet.WriteString(`</t></is></c>`)
}
