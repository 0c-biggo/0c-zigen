package main

import (
	"bytes"
	"encoding/json"
	"os"
	"slices"
	"testing"
)

func shown(word, hint string) snapshot {
	s := snapshot{Suggestion: hint}
	s.Preedit = append(s.Preedit, struct {
		Text string `json:"text"`
	}{word})
	return s
}

func TestReplay(t *testing.T) {
	cases := []struct {
		name    string
		input   trace
		outputs map[string]snapshot
		want    []string
		scores  counts
	}{
		{"速成保留 Enter", trace{"quick", "目前", []string{"butn", "Enter"}}, map[string]snapshot{
			"u": shown("目", "前"), "Tab": shown("目前", ""), "Enter": {Commit: "目前"}},
			[]string{"b", "u", "Tab", "Enter"}, counts{1, 1, 1, 1, 5, 4}},
		{"不重送前文", trace{"table", "明天見", []string{"aa", "Space", "bb", "Space", "cc", "Space"}}, map[string]snapshot{
			"Space": {Commit: "明"}, "b": {Suggestion: "天見"}, "Tab": {Commit: "天見"}},
			[]string{"a", "a", " ", "b", "Tab"}, counts{1, 1, 1, 1, 9, 5}},
		{"錯誤提示仍計入分母", trace{"cangjie", "你好", []string{"ab", "Space", "c", "Space"}}, map[string]snapshot{
			"a": {Suggestion: "你們"}, "b": {Suggestion: "你好"}, "Tab": {Commit: "你好"}},
			[]string{"a", "b", "Tab"}, counts{1, 2, 1, 1, 5, 3}},
		{"沒有省鍵不接受", trace{"dayi", "你好", []string{"ab", "Space"}}, map[string]snapshot{
			"b": {Suggestion: "你好"}, "Space": {Commit: "你好"}},
			[]string{"a", "b", " "}, counts{1, 1, 1, 0, 3, 3}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if err := tc.input.expand(); err != nil {
				t.Fatal(err)
			}
			var got []string
			report, err := replay(tc.input, true, func(key string) (snapshot, error) {
				got = append(got, key)
				if key == " " {
					key = "Space"
				}
				return tc.outputs[key], nil
			})
			if err != nil || !slices.Equal(got, tc.want) || report != tc.scores {
				t.Fatalf("%q %+v %v", got, report, err)
			}
		})
	}
}

func TestRejectWrongCommit(t *testing.T) {
	for _, enable := range []bool{true, false} {
		tc := trace{"array", "現在", []string{"a", "b", "c"}}
		_, err := replay(tc, enable, func(key string) (snapshot, error) {
			if key == "a" {
				return snapshot{Suggestion: "現在"}, nil
			}
			return snapshot{Commit: "現"}, nil
		})
		if err == nil {
			t.Fatal("沒有驗證實際送出的字")
		}
	}
	for _, tc := range []trace{{"unknown", "目", []string{"a"}}, {"quick", "目", []string{"Tab"}}, {"quick", "目", nil}} {
		if err := tc.expand(); err == nil {
			t.Fatal(tc)
		}
	}
	if ratio(1, 0) != 0 {
		t.Fatal("無提示時分母為零")
	}
}

// 指向有中文補全的字根版引擎和 0.9.10 測試資料包才跑整合測試。
func TestEngine(t *testing.T) {
	cfg := config{server: os.Getenv("ZIGEN_SERVER"), data: os.Getenv("ZIGEN_DATA")}
	if cfg.server == "" || cfg.data == "" {
		t.Skip("需設定 ZIGEN_SERVER 和 ZIGEN_DATA")
	}
	words := t.TempDir() + "/words.txt"
	if err := os.WriteFile(words, []byte("明日\n"), 0600); err != nil {
		t.Fatal(err)
	}
	var baseline int
	for _, mode := range []string{"plain", "words", "train"} {
		t.Run(mode, func(t *testing.T) {
			c := cfg
			if mode == "words" {
				c.words = words
			}
			if mode == "train" {
				c.train = "testdata/train.jsonl"
			}
			var b bytes.Buffer
			if err := run(c, []string{"testdata/builtin.jsonl"}, &b); err != nil {
				t.Fatal(err)
			}
			var result struct{ Total struct{ Counts counts } }
			if err := json.Unmarshal(b.Bytes(), &result); err != nil {
				t.Fatal(err)
			}
			m := result.Total.Counts
			if m.Cases != 9 || m.Base != 74 || m.Used >= m.Base || m.Hits < m.Accepted || m.Accepted == 0 {
				t.Fatalf("%+v", m)
			}
			if mode == "plain" {
				baseline = m.Used
			} else if m.Used >= baseline {
				t.Fatalf("未補上明日 %+v", m)
			}
		})
	}
}

func TestCangjieCases(t *testing.T) {
	var total, keys int
	seen := map[string]bool{}
	err := readLines("testdata/cangjie.jsonl", func(_ int, line string) error {
		var c trace
		if err := json.Unmarshal([]byte(line), &c); err != nil {
			return err
		}
		if err := c.expand(); err != nil {
			return err
		}
		if c.Kind != "cangjie" || seen[c.Target] || len([]rune(c.Target)) != 2 {
			t.Errorf("不符雙字詞案例格式 %+v", c)
		}
		seen[c.Target] = true
		keys += len(c.Keys)
		total++
		return nil
	})
	if err != nil || total != 102 || keys != 926 {
		t.Fatalf("%v, %d 詞，%d 鍵", err, total, keys)
	}
}
