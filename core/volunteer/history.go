package volunteer

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"io"
	"math"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	school "github.com/usememos/memos/store/volunteer"
)

type excelText struct {
	Text string `xml:"t"`
	Runs []struct {
		Text string `xml:"t"`
	} `xml:"r"`
}

func (x excelText) value() string {
	var v strings.Builder
	v.WriteString(x.Text)
	for _, r := range x.Runs {
		v.WriteString(r.Text)
	}
	return strings.TrimSpace(v.String())
}

func sheetPart(z *zip.Reader, name string, out any) error {
	for _, f := range z.File {
		if f.Name != name {
			continue
		}
		if f.UncompressedSize64 > 16<<20 {
			return school.InvalidInput("工作表过大")
		}
		stream, err := f.Open()
		if err != nil {
			return err
		}
		decodeErr := xml.NewDecoder(io.LimitReader(stream, 16<<20)).Decode(out)
		if err := stream.Close(); err != nil {
			return err
		}
		return decodeErr
	}
	if name == "xl/sharedStrings.xml" {
		return nil
	}
	return school.InvalidInput("缺少工时工作表")
}

// ReadHistory reads the first service sheet only. The export may include a duplicate text sheet.
func ReadHistory(data []byte) ([]school.HistoryRow, error) {
	bad := school.InvalidInput("请上传原始义工时统计表 XLSX，首张表应包含服务记录")
	z, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, bad
	}
	var shared struct {
		Items []excelText `xml:"si"`
	}
	var sheet struct {
		Rows []struct {
			ID    int `xml:"r,attr"`
			Cells []struct {
				Ref    string    `xml:"r,attr"`
				Type   string    `xml:"t,attr"`
				Value  string    `xml:"v"`
				Inline excelText `xml:"is"`
			} `xml:"c"`
		} `xml:"sheetData>row"`
	}
	if sheetPart(z, "xl/sharedStrings.xml", &shared) != nil || sheetPart(z, "xl/worksheets/sheet1.xml", &sheet) != nil {
		return nil, bad
	}
	var result []school.HistoryRow
	header := false
	for _, r := range sheet.Rows {
		var v [10]string
		for _, c := range r.Cells {
			if len(c.Ref) < 2 || c.Ref[0] < 'A' || c.Ref[0] > 'J' || c.Ref[1] > '9' {
				continue
			}
			var val string
			switch c.Type {
			case "s":
				i, e := strconv.Atoi(strings.TrimSpace(c.Value))
				if e != nil || i < 0 || i >= len(shared.Items) {
					return nil, bad
				}
				val = shared.Items[i].value()
			case "inlineStr":
				val = c.Inline.value()
			default:
				val = strings.TrimSpace(c.Value)
			}
			v[c.Ref[0]-'A'] = val
		}
		if r.ID == 2 {
			header = v[1] == "义工号" && v[2] == "姓名" && v[3] == "项目名称" && v[9] == "证明人"
			continue
		}
		if r.ID < 3 || strings.Join(v[1:8], "") == "" {
			continue
		}
		row, ok := parseService(v)
		if !ok {
			return nil, school.InvalidInput("第" + strconv.Itoa(r.ID) + "行人员、项目、证明人或服务时间与时长有误")
		}
		result = append(result, row)
	}
	if !header || len(result) == 0 || len(result) > 10000 {
		return nil, bad
	}
	groupProjects(result)
	return result, nil
}

func clockMinutes(v string) (int, bool) {
	if n, e := strconv.ParseFloat(v, 64); e == nil && n >= 0 && n < 1 {
		return int(math.Round(n * 1440)), true
	}
	t, e := time.Parse("15:04", v)
	return t.Hour()*60 + t.Minute(), e == nil
}
func parseService(v [10]string) (school.HistoryRow, bool) {
	r := school.HistoryRow{Name: v[2], Project: v[3], Witness: v[9], Title: v[3]}
	num, e := school.NormalizeVolunteerNumber(v[1])
	if e != nil || r.Name == "" || r.Project == "" || r.Witness == "" {
		return r, false
	}
	r.Number = num
	zone := time.FixedZone("CST", 8*3600)
	date, err := time.ParseInLocation("2006/1/2", strings.ReplaceAll(v[4], "-", "/"), zone)
	if err != nil {
		serial, e := strconv.Atoi(v[4])
		if e != nil || serial < 1 || serial > 100000 {
			return r, false
		}
		date = time.Date(1899, 12, 30, 0, 0, 0, 0, zone).AddDate(0, 0, serial)
	}
	a, ok := clockMinutes(v[5])
	if !ok {
		return r, false
	}
	b, ok := clockMinutes(v[6])
	if !ok {
		return r, false
	}
	if b < a {
		b += 1440
	}
	r.Start = date.Add(time.Duration(a) * time.Minute)
	r.End = date.Add(time.Duration(b) * time.Minute)
	hours, e := strconv.ParseFloat(v[7], 64)
	r.Minutes = b - a
	return r, e == nil && r.Minutes > 0 && math.Abs(hours*60-float64(r.Minutes)) < 0.01
}

func groupProjects(rows []school.HistoryRow) {
	stage := regexp.MustCompile(`^(.+?(?:第[一二三四五六七八九十0-9]+[场期轮]|半决赛|总决赛|初赛|复赛))(.+)$`)
	event := regexp.MustCompile(`^(.+?(?:运动会|志愿服务|活动|讲座|晚会|比赛|大赛|培训|迎新|宣讲会))(.+)$`)
	first := map[string]string{}
	multiple := map[string]bool{}
	for i := range rows {
		r := &rows[i]
		match := stage.FindStringSubmatch(r.Project)
		if match == nil {
			match = event.FindStringSubmatch(r.Project)
		}
		if match == nil || utf8.RuneCountInString(match[1]) < 3 {
			continue
		}
		r.Title, r.Position = match[1], match[2]
		key := r.Start.Format("2006-01") + r.Title
		if prev, ok := first[key]; ok && prev != r.Position {
			multiple[key] = true
		}
		first[key] = r.Position
	}
	for i := range rows {
		r := &rows[i]
		if !multiple[r.Start.Format("2006-01")+r.Title] {
			r.Title, r.Position = r.Project, ""
		}
	}
}
