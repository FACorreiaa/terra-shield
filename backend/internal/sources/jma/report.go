package jma

import (
	"encoding/xml"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// report is one "台風解析・予報情報（５日予報）（Ｈ３０）" product (VPTW60–65):
// one storm's analysis and its forecasts out to 120 hours. Values are
// JMA's, verbatim, in the units JMA gives (ADR 37: no forecast value is
// recomputed).
type report struct {
	EventID  string    // TC1725: the storm's key from depression to its end
	Serial   int       // the report's number within the storm
	InfoType string    // 発表 (issued), 訂正 (correction), 取消 (cancellation)
	Issued   time.Time // ReportDateTime
	Sent     time.Time // Control/DateTime: when this version was sent (a correction is sent later)
	Name     string    // English name (TALIM); empty for a depression
	Number   string    // typhoon number (1718); empty for a depression
	Remark   string    // 台風発生, 台風消滅（温帯低気圧化）, ...
	Fixes    []fix     // [0] the analysis (実況), then the forecasts by time
}

// fix is one position: the analysis, an estimate or a forecast. Zero numbers are
// unknown (JMA writes "なし" or leaves them out).
type fix struct {
	Tau       int // hours after the analysis
	At        time.Time
	Estimate  bool // 推定: an estimated position after the analysis (hourly reports), no circle
	Lon, Lat  float64
	Class     string // TY, STS, TS, TD or LOW, from 熱帯擾乱種類
	Intensity string // 強い, 非常に強い, 猛烈な; empty below typhoon
	Size      string // 大型, 超大型; empty when ordinary
	Location  string // JMA's place text, Japanese
	Direction string // movement, 16-point kanji (北北西)
	SpeedKt   float64
	Pressure  float64 // hPa
	WindKt    float64 // maximum sustained, 10-minute mean
	GustKt    float64
	Circle    []axis // 70% forecast circle (予報円); none at the analysis
	Storm     []axis // 50 kt and over: 暴風域 (analysis) or 暴風警戒域 (forecast)
	Gale      []axis // 30 kt and over: 強風域 (analysis only)
}

// axis is one radius of a circle, by direction ("" for the whole circle).
type axis struct {
	Direction string
	Km        float64
}

// maxKm is the circle's largest radius; 0 when it has none.
func maxKm(axes []axis) float64 {
	var m float64
	for _, a := range axes {
		m = max(m, a.Km)
	}
	return m
}

// ended says whether the report closes the storm: it dissipated (to a
// depression or an extratropical low), or a depression is no longer
// expected to become a typhoon.
func (r *report) ended() bool {
	return strings.Contains(r.Remark, "台風消滅") || strings.Contains(r.Remark, "台風発生の可能性が小さくなった")
}

// later says whether r supersedes o for the same storm: a later report,
// or a later-sent version of the same one (a correction, or a second
// correction).
func (r *report) later(o *report) bool {
	if r.Serial != o.Serial {
		return r.Serial > o.Serial
	}
	if !r.Issued.Equal(o.Issued) {
		return r.Issued.After(o.Issued)
	}
	if !r.Sent.Equal(o.Sent) {
		return r.Sent.After(o.Sent)
	}
	return r.InfoType == infoCorrection && o.InfoType != infoCorrection
}

const (
	infoIssued     = "発表"
	infoCorrection = "訂正"
	infoCancel     = "取消"
	statusNormal   = "通常" // the others are training (訓練) and test (試験)
)

// errNotLive marks a training or test product, which is never stored.
var errNotLive = errors.New("not a live product")

// errNoCenter: an info with no center at all.
var errNoCenter = errors.New("no center")

// The XML, matched by local name (the jmx_eb namespace is ignored).
type xmlReport struct {
	Control struct {
		Status   string `xml:"Status"`
		DateTime string `xml:"DateTime"`
	} `xml:"Control"`
	Head struct {
		ReportDateTime string `xml:"ReportDateTime"`
		EventID        string `xml:"EventID"`
		InfoType       string `xml:"InfoType"`
		Serial         string `xml:"Serial"`
		InfoKind       string `xml:"InfoKind"`
	} `xml:"Head"`
	Infos []xmlInfo `xml:"Body>MeteorologicalInfos>MeteorologicalInfo"`
}

type xmlInfo struct {
	DateTime xmlVal    `xml:"DateTime"`
	Props    []xmlProp `xml:"Item>Kind>Property"`
}

type xmlProp struct {
	Type  string    `xml:"Type"`
	Name  *namePart `xml:"TyphoonNamePart"`
	Class *struct {
		TyphoonClass   string `xml:"TyphoonClass"`
		AreaClass      string `xml:"AreaClass"`
		IntensityClass string `xml:"IntensityClass"`
	} `xml:"ClassPart"`
	Center *struct {
		Coordinates []xmlVal   `xml:"Coordinate"`
		Probability *xmlCircle `xml:"ProbabilityCircle"`
		Location    string     `xml:"Location"`
		Direction   xmlVal     `xml:"Direction"`
		Speeds      []xmlVal   `xml:"Speed"`
		Pressure    xmlVal     `xml:"Pressure"`
	} `xml:"CenterPart"`
	Wind *struct {
		Speeds []xmlVal `xml:"WindSpeed"`
	} `xml:"WindPart"`
	Areas []struct {
		Type   string     `xml:"type,attr"`
		Circle *xmlCircle `xml:"Circle"`
	} `xml:"WarningAreaPart"`
}

type xmlCircle struct {
	BasePoints []xmlVal `xml:"BasePoint"`
	Axes       []struct {
		Direction xmlVal   `xml:"Direction"`
		Radii     []xmlVal `xml:"Radius"`
	} `xml:"Axes>Axis"`
}

type xmlVal struct {
	Type      string `xml:"type,attr"`
	Unit      string `xml:"unit,attr"`
	Condition string `xml:"condition,attr"`
	Value     string `xml:",chardata"`
}

// coordinate reads "+25.5+125.5/" (degrees: latitude, then longitude).
var coordinate = regexp.MustCompile(`^([+-]\d+(?:\.\d+)?)([+-]\d+(?:\.\d+)?)`)

func parseReport(b []byte) (*report, error) {
	var x xmlReport
	if err := xml.Unmarshal(b, &x); err != nil {
		return nil, fmt.Errorf("jma report: %w", err)
	}
	if x.Control.Status != statusNormal {
		return nil, fmt.Errorf("jma report: status %q: %w", x.Control.Status, errNotLive)
	}
	r := &report{EventID: strings.TrimSpace(x.Head.EventID), InfoType: strings.TrimSpace(x.Head.InfoType)}
	if r.EventID == "" {
		return nil, errors.New("jma report: no EventID")
	}
	var err error
	if r.Serial, err = strconv.Atoi(strings.TrimSpace(x.Head.Serial)); err != nil {
		return nil, fmt.Errorf("jma report: serial %q", x.Head.Serial)
	}
	if r.Issued, err = time.Parse(time.RFC3339, strings.TrimSpace(x.Head.ReportDateTime)); err != nil {
		return nil, fmt.Errorf("jma report: ReportDateTime: %w", err)
	}
	r.Sent, _ = time.Parse(time.RFC3339, strings.TrimSpace(x.Control.DateTime)) // zero when absent: Issued decides
	if r.InfoType == infoCancel {
		return r, nil // a cancellation carries no body to read
	}
	for i, info := range x.Infos {
		f, name, err := parseFix(info)
		if name != nil {
			r.Name = strings.TrimSpace(name.Name)
			r.Number = strings.TrimSpace(name.Number)
			r.Remark = strings.TrimSpace(name.Remark)
		}
		if errors.Is(err, errNoCenter) && i == 0 && r.ended() {
			// JMA leaves out the class, center and winds of a storm that
			// dissipated (manual, 台風解析・予報情報（延長予報）): the report
			// only ends it.
			return r, nil
		}
		if err != nil {
			return nil, fmt.Errorf("jma report %s: info %d: %w", r.EventID, i+1, err)
		}
		if i > 0 {
			f.Estimate = strings.Contains(info.DateTime.Type, "推定")
			f.Tau = int(f.At.Sub(r.Fixes[0].At).Round(time.Hour) / time.Hour)
			if f.Tau <= 0 || f.Tau > 240 {
				return nil, fmt.Errorf("jma report %s: forecast %d at %v, %d h after the analysis", r.EventID, i, f.At, f.Tau)
			}
		} else if !strings.Contains(info.DateTime.Type, "実況") {
			return nil, fmt.Errorf("jma report %s: first info is %q, not the analysis", r.EventID, info.DateTime.Type)
		}
		r.Fixes = append(r.Fixes, f)
	}
	if len(r.Fixes) == 0 {
		return nil, fmt.Errorf("jma report %s: no analysis", r.EventID)
	}
	return r, nil
}

type namePart struct {
	Name   string `xml:"Name"`
	Number string `xml:"Number"`
	Remark string `xml:"Remark"`
}

func parseFix(info xmlInfo) (fix, *namePart, error) {
	var f fix
	var err error
	if f.At, err = time.Parse(time.RFC3339, strings.TrimSpace(info.DateTime.Value)); err != nil {
		return f, nil, fmt.Errorf("DateTime: %w", err)
	}
	f.At = f.At.UTC()
	var name *namePart
	located := false
	for _, p := range info.Props {
		switch {
		case p.Name != nil:
			name = p.Name
		case p.Class != nil:
			f.Class = classCode(p.Class.TyphoonClass)
			f.Intensity = strings.TrimSpace(p.Class.IntensityClass)
			f.Size = strings.TrimSpace(p.Class.AreaClass)
		case p.Center != nil:
			c := p.Center
			points := c.Coordinates
			if c.Probability != nil {
				points = c.Probability.BasePoints
				f.Circle = radii(c.Probability)
			}
			if f.Lat, f.Lon, located = degrees(points); !located {
				return f, name, errors.New("no position in degrees")
			}
			f.Location = strings.TrimSpace(c.Location)
			f.Direction = strings.TrimSpace(c.Direction.Value)
			for _, s := range c.Speeds {
				if s.Unit == "ノット" {
					f.SpeedKt = number(s)
				}
			}
			f.Pressure = number(c.Pressure)
		case p.Wind != nil:
			for _, s := range p.Wind.Speeds {
				if s.Unit != "ノット" {
					continue
				}
				switch s.Type {
				case "最大風速":
					f.WindKt = number(s)
				case "最大瞬間風速":
					f.GustKt = number(s)
				}
			}
			for _, a := range p.Areas {
				if a.Circle == nil {
					continue
				}
				switch a.Type {
				case "暴風域", "暴風警戒域":
					f.Storm = radii(a.Circle)
				case "強風域":
					f.Gale = radii(a.Circle)
				}
			}
		}
	}
	if !located {
		return f, name, errNoCenter
	}
	return f, name, nil
}

// degrees reads the first "中心位置（度）" point.
func degrees(points []xmlVal) (lat, lon float64, ok bool) {
	for _, p := range points {
		if p.Type != "中心位置（度）" {
			continue
		}
		m := coordinate.FindStringSubmatch(strings.TrimSpace(p.Value))
		if m == nil {
			return 0, 0, false
		}
		lat, err1 := strconv.ParseFloat(m[1], 64)
		lon, err2 := strconv.ParseFloat(m[2], 64)
		if err1 != nil || err2 != nil || lat < -90 || lat > 90 || lon < -180 || lon > 180 {
			return 0, 0, false
		}
		return lat, lon, true
	}
	return 0, 0, false
}

// radii is a circle's radii in km, by direction; none when JMA says なし.
func radii(c *xmlCircle) []axis {
	var out []axis
	for _, a := range c.Axes {
		dir := strings.TrimSpace(a.Direction.Value)
		if a.Direction.Condition == "全域" {
			dir = ""
		}
		for _, r := range a.Radii {
			if r.Unit == "km" {
				if km := number(r); km > 0 {
					out = append(out, axis{Direction: dir, Km: km})
				}
			}
		}
	}
	return out
}

// number is an element's value; 0 when JMA gives none (なし, blank).
func number(v xmlVal) float64 {
	if v.Condition == "なし" {
		return 0
	}
	x, err := strconv.ParseFloat(strings.TrimSpace(v.Value), 64)
	if err != nil || x < 0 {
		return 0
	}
	return x
}

// classCode is the code in "台風(TY)": TY, STS, TS, TD, LOW, or for a
// storm from the central Pacific Hurricane or Tropical Storm. The manual
// writes the brackets full-width, the samples half-width; both are read.
func classCode(s string) string {
	s = strings.NewReplacer("（", "(", "）", ")").Replace(strings.TrimSpace(s))
	if i := strings.Index(s, "("); i >= 0 {
		if j := strings.Index(s[i:], ")"); j > 0 {
			return s[i+1 : i+j]
		}
	}
	return s
}
