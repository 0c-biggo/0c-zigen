package decode

import "testing"

type toy struct{ uni, bi map[string]float64 }

func (t toy) Uni(w string) float64 {
	if p, ok := t.uni[w]; ok {
		return p
	}
	return 1e-8
}
func (t toy) Bi(l, w string) float64 { return t.bi[l+" "+w] }

// 甲乙同碼 x，丙丁同碼 y：單字各自較常用的是甲、丙，但「乙丁」是詞。
func decoder() *Decoder {
	return New(toy{uni: map[string]float64{"甲": .1, "乙": .01, "丙": .1, "丁": .01, "乙丁": .05}},
		[]string{"甲", "乙", "丙", "丁", "乙丁"},
		map[rune][]string{'甲': {"x"}, '乙': {"x"}, '丙': {"y"}, '丁': {"y", "yy"}}, .7, 10)
}

func TestWordsBeatSingleCharacters(t *testing.T) {
	d := decoder()
	if got := string(d.Decode([]string{"x"}, nil)); got != "甲" {
		t.Errorf("單字 %q", got)
	}
	if got := string(d.Decode([]string{"x", "y"}, nil)); got != "乙丁" {
		t.Errorf("整句 %q", got)
	}
	if got := string(d.Decode([]string{"x", "yy"}, nil)); got != "乙丁" {
		t.Errorf("另一種碼 %q", got)
	}
}

func TestFixedCharacterIsKept(t *testing.T) {
	d := decoder()
	if got := string(d.Decode([]string{"x", "y"}, []rune{'甲'})); got != "甲丙" {
		t.Errorf("選定後 %q", got)
	}
	if got := string(d.Decode([]string{"x", "y"}, []rune{0, '丁'})); got != "乙丁" {
		t.Errorf("選定後 %q", got)
	}
}

func TestNoSolution(t *testing.T) {
	if got := decoder().Decode([]string{"q"}, nil); got != nil {
		t.Errorf("沒有這個碼卻得到 %q", string(got))
	}
}
