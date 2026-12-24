package table

import (
	"bytes"
	"os"
	"slices"
	"strings"
	"testing"
)

func load(t *testing.T) *Table {
	t.Helper()
	f, err := os.Open("../../tables/cangjie3.tsv")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	tb, err := Read(f)
	if err != nil {
		t.Fatal(err)
	}
	return tb
}

func TestCangjie(t *testing.T) {
	tb := load(t)
	for code, want := range map[string]rune{"hqi": '我', "a": '日', "ab": '明'} {
		if !slices.Contains(tb.Chars[code], want) {
			t.Errorf("%s = %s，沒有 %c", code, string(tb.Chars[code]), want)
		}
	}
}

func TestQuickTakesFirstAndLast(t *testing.T) {
	q := load(t).Quick()
	if !slices.Contains(q.Chars["hi"], '我') || !slices.Contains(q.Chars["ab"], '明') || !slices.Contains(q.Chars["a"], '日') {
		t.Fatal("速成碼不是首尾碼")
	}
	for c := range q.Chars {
		if len(c) > 2 || c[0] == 'z' {
			t.Fatalf("不該有 %s", c)
		}
	}
}

func TestRoundTripAndUpstream(t *testing.T) {
	src := "\ufeffname=x\r\n[DATA]\r\na      日\r\na      曰\r\nhqi    我\r\nzxaa   　\r\n"
	tb, err := ReadUpstream(strings.NewReader(src))
	if err != nil {
		t.Fatal(err)
	}
	var b bytes.Buffer
	if err := tb.Write(&b); err != nil {
		t.Fatal(err)
	}
	back, err := Read(&b)
	if err != nil || string(back.Chars["a"]) != "日曰" || string(back.Chars["hqi"]) != "我" || string(back.Chars["zxaa"]) != "　" {
		t.Fatal(err, back)
	}
	for _, bad := range []string{"[DATA]\nabcdef 日\n", "[DATA]\na 日月\n", "a 日\n"} {
		if _, err := ReadUpstream(strings.NewReader(bad)); err == nil {
			t.Errorf("%q 應該失敗", bad)
		}
	}
}

func TestGuessFindsEveryKindOfTypo(t *testing.T) {
	tb := load(t)
	flat := func(rune) float64 { return 0 }
	// 我＝hqi：打錯、少打、多打、對調。
	for _, typo := range []string{"hqo", "hq", "hqii", "qhi"} {
		if !slices.Contains(tb.Guess(typo, flat), '我') {
			t.Errorf("%s 猜不到「我」", typo)
		}
	}
	if slices.Contains(tb.Guess("hqi", flat), '我') {
		t.Error("碼本身的字不該列入猜測")
	}
}
