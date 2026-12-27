// 0c-zigen-completion-eval 以相同的按鍵紀錄重播兩遍。第二遍只在提示能完成整個目標且真的省鍵時接受。
package main

import (
	"bufio"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

type config struct {
	server, data, tables, words, train string
	learn                              bool
}

type trace struct {
	Kind   string   `json:"kind"`
	Target string   `json:"target"`
	Keys   []string `json:"keys"`
}

func (t *trace) expand() error {
	switch t.Kind {
	case "quick", "cangjie", "dayi", "array", "lingmi", "table":
	default:
		return fmt.Errorf("未知的輸入法 %q", t.Kind)
	}
	if t.Target == "" || len(t.Keys) == 0 {
		return errors.New("缺少 target 或 keys")
	}
	var keys []string
	for _, part := range t.Keys {
		switch part {
		case "Space":
			keys = append(keys, " ")
		case "Enter", "Up", "Down", "Left", "Right", "PageUp", "PageDown", "Backspace":
			keys = append(keys, part)
		default:
			if part == "" {
				return errors.New("空按鍵")
			}
			for _, c := range part {
				if c < ' ' || c > '~' || (c >= 'A' && c <= 'Z') {
					return fmt.Errorf("無法辨認按鍵 %q", part)
				}
				keys = append(keys, string(c))
			}
		}
	}
	t.Keys = keys
	return nil
}

type counts struct {
	Cases    int `json:"cases"`
	Hints    int `json:"hints"`
	Hits     int `json:"hits"`
	Accepted int `json:"accepted"`
	Base     int `json:"baseline_keys"`
	Used     int `json:"actual_keys"`
}

func (c *counts) add(m counts) {
	c.Cases += m.Cases
	c.Hints += m.Hints
	c.Hits += m.Hits
	c.Accepted += m.Accepted
	c.Base += m.Base
	c.Used += m.Used
}

func ratio(n, d int) float64 {
	if d == 0 {
		return 0
	}
	return float64(n) / float64(d)
}

func (c counts) report() message {
	return message{"counts": c, "hint_accuracy": ratio(c.Hits, c.Hints), "case_coverage": ratio(c.Accepted, c.Cases), "saved_keys": c.Base - c.Used, "saved_fraction": ratio(c.Base-c.Used, c.Base)}
}

func replay(t trace, accept bool, key func(string) (snapshot, error)) (counts, error) {
	m := counts{Cases: 1, Base: len(t.Keys)}
	var sent string
	var last snapshot
	press := func(k string) error {
		s, err := key(k)
		if err != nil {
			return err
		}
		last = s
		m.Used++
		sent += s.Commit
		return nil
	}
	for _, k := range t.Keys {
		if err := press(k); err != nil {
			return m, err
		}
		if !accept || last.Suggestion == "" || last.SuggestionKey == "Right" {
			continue
		}
		m.Hints++
		predicted := sent
		cost := 1
		if t.Kind == "quick" {
			predicted += last.text()
			cost++
		}
		if predicted+last.Suggestion != t.Target {
			continue
		}
		m.Hits++
		if m.Used+cost >= m.Base {
			continue
		}
		if err := press("Tab"); err != nil {
			return m, err
		}
		if t.Kind == "quick" {
			if sent+last.text() != t.Target || last.Commit != "" {
				return m, errors.New("速成 Tab 未保留預期組字")
			}
			if err := press("Enter"); err != nil {
				return m, err
			}
		}
		m.Accepted++
		break
	}
	if sent != t.Target || last.text() != "" {
		return m, fmt.Errorf("預期 %q，送出 %q，還在組字 %q", t.Target, sent, last.text())
	}
	return m, nil
}

func readLines(path string, visit func(int, string) error) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	scanner := bufio.NewScanner(f)
	for line := 1; scanner.Scan(); line++ {
		raw := strings.TrimSpace(scanner.Text())
		if raw == "" || strings.HasPrefix(raw, "#") {
			continue
		}
		if !utf8.ValidString(raw) {
			return fmt.Errorf("%s 第 %d 行不是 UTF-8", path, line)
		}
		if err := visit(line, raw); err != nil {
			return fmt.Errorf("%s 第 %d 行 %w", path, line, err)
		}
	}
	return scanner.Err()
}

func run(cfg config, paths []string, out io.Writer) error {
	if runtime.GOOS == "windows" {
		return errors.New("重播使用 Unix socket，請在 Linux 或 macOS 執行")
	}
	if len(paths) == 0 || cfg.server == "" || cfg.data == "" {
		return errors.New("請指定 -server、-data 和案例 JSONL 檔")
	}
	var words []string
	if cfg.words != "" {
		if err := readLines(cfg.words, func(_ int, w string) error {
			n := utf8.RuneCountInString(w)
			if n < 2 || n > 32 || strings.IndexFunc(w, func(r rune) bool { return !unicode.Is(unicode.Han, r) }) >= 0 {
				return errors.New("自訂詞須為 2 到 32 個漢字")
			}
			if !slices.Contains(words, w) {
				words = append(words, w)
			}
			if len(words) > 200 {
				return errors.New("自訂詞超過 200 個")
			}
			return nil
		}); err != nil {
			return err
		}
	}
	root, err := os.MkdirTemp("", "zc-eval-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(root)
	if cfg.train != "" {
		cfg.learn = true
	}
	totals := map[string]*counts{}
	pass := func(enabled bool) (err error) {
		e, err := start(cfg, filepath.Join(root, fmt.Sprint(enabled)), enabled)
		if err != nil {
			return err
		}
		defer func() { err = errors.Join(err, e.stop()) }()
		if enabled {
			if err = e.add(words); err != nil {
				return err
			}
		}
		playFile := func(path string, training bool) error {
			return readLines(path, func(_ int, line string) error {
				var t trace
				if err := json.Unmarshal([]byte(line), &t); err != nil {
					return err
				}
				if err := t.expand(); err != nil {
					return err
				}
				m, err := e.play(t, enabled && !training)
				if err != nil {
					return err
				}
				if enabled && !training {
					if totals[t.Kind] == nil {
						totals[t.Kind] = new(counts)
					}
					totals[t.Kind].add(m)
				}
				return nil
			})
		}
		if enabled && cfg.train != "" {
			if err = playFile(cfg.train, true); err != nil {
				return fmt.Errorf("預先學習 %w", err)
			}
		}
		for _, path := range paths {
			if err = playFile(path, false); err != nil {
				return err
			}
		}
		return nil
	}
	if err = pass(false); err != nil {
		return fmt.Errorf("基準 %w", err)
	}
	if err = pass(true); err != nil {
		return fmt.Errorf("補全 %w", err)
	}
	var total counts
	byKind := message{}
	for kind, c := range totals {
		byKind[kind] = c.report()
		total.add(*c)
	}
	if total.Cases == 0 {
		return errors.New("沒有可評測的案例")
	}
	enc := json.NewEncoder(out)
	enc.SetIndent("", "  ")
	return enc.Encode(message{"learning": cfg.learn, "custom_words": len(words), "total": total.report(), "by_kind": byKind})
}

func main() {
	var c config
	flag.StringVar(&c.server, "server", "", "靈犀字根的 0c-zigen-server")
	flag.StringVar(&c.data, "data", "", "安裝包裡的 data 目錄")
	flag.StringVar(&c.tables, "tables", "", "選用，放置 lingmi.bin、table.bin 的目錄")
	flag.StringVar(&c.words, "words", "", "選用，自訂詞，一行一個")
	flag.StringVar(&c.train, "train", "", "選用，先正常輸入這份 JSONL 學習，並開啟 -learn")
	flag.BoolVar(&c.learn, "learn", false, "依案例順序累積習慣，每次執行從空白紀錄開始")
	flag.Parse()
	if err := run(c, flag.Args(), os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
