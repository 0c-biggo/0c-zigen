// Package decode 把一串字根碼解成整句。每個碼對一個字，界線已由按鍵決定（速成滿兩碼收字，一碼的字按空白）。
package decode

import (
	"math"
	"slices"
	"strings"
)

// LM 是詞的 unigram 與 bigram 機率，github.com/0c-biggo/0c-ime/core/lm 的 Compact 符合。
type LM interface {
	Uni(w string) float64
	Bi(left, w string) float64
}

const (
	bos     = "<s>"
	maxWord = 8 // 詞最長的字數
)

// Decoder 可以同時給多個 goroutine 使用。
type Decoder struct {
	lm     LM
	index  map[string][]string // 以空格相連的碼 → 詞
	lambda float64             // bigram 的權重，其餘給 unigram
	beam   int
}

// New 以 words 與每個字的碼建立索引。字有多個碼時每一種打法都收。
func New(lm LM, words []string, codes map[rune][]string, lambda float64, beam int) *Decoder {
	d := &Decoder{lm: lm, index: map[string][]string{}, lambda: lambda, beam: beam}
	for _, w := range words {
		rs := []rune(w)
		if len(rs) > maxWord {
			continue
		}
		keys := []string{""}
		for _, r := range rs {
			var next []string
			for _, k := range keys {
				for _, c := range codes[r] {
					next = append(next, k+c+" ")
				}
			}
			keys = next
		}
		for _, k := range keys {
			d.index[k] = append(d.index[k], w)
		}
	}
	return d
}

type node struct {
	score float64
	word  string
	at    int // 前一個節點的位置
	prev  int // 前一個節點在該位置的索引
}

func (d *Decoder) score(left, w string) float64 {
	return math.Log(d.lambda*d.lm.Bi(left, w) + (1-d.lambda)*d.lm.Uni(w))
}

// Decode 回傳最好的句子。fixed 是使用者選定的字，0 表示沒有選定，長度可以比 codes 短。沒有解時回傳 nil。
func (d *Decoder) Decode(codes []string, fixed []rune) []rune {
	lat := make([][]node, len(codes)+1)
	lat[0] = []node{{word: bos}}
	for end := 1; end <= len(codes); end++ {
		best := map[string]node{}
		for n := 1; n <= min(maxWord, end); n++ {
			start := end - n
			if len(lat[start]) == 0 {
				continue
			}
			for _, w := range d.index[strings.Join(codes[start:end], " ")+" "] {
				if !matches(w, fixed, start) {
					continue
				}
				for i, p := range lat[start] {
					s := p.score + d.score(p.word, w)
					if o, ok := best[w]; !ok || s > o.score {
						best[w] = node{s, w, start, i}
					}
				}
			}
		}
		row := make([]node, 0, len(best))
		for _, n := range best {
			row = append(row, n)
		}
		slices.SortFunc(row, func(a, b node) int {
			if a.score != b.score {
				if a.score > b.score {
					return -1
				}
				return 1
			}
			return strings.Compare(a.word, b.word)
		})
		lat[end] = row[:min(len(row), d.beam)]
	}
	if len(lat[len(codes)]) == 0 {
		return nil
	}
	var words []string
	for at, i := len(codes), 0; at > 0; {
		n := lat[at][i]
		words = append(words, n.word)
		at, i = n.at, n.prev
	}
	slices.Reverse(words)
	return []rune(strings.Join(words, ""))
}

func matches(w string, fixed []rune, start int) bool {
	i := start
	for _, r := range w {
		if i < len(fixed) && fixed[i] != 0 && fixed[i] != r {
			return false
		}
		i++
	}
	return true
}
