package main

import (
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"time"
)

// 直接用本次評測指定的引擎與資料包。測試資料一律放在獨立目錄，絕不連到桌面服務。
type engine struct {
	net.Conn
	cmd  *exec.Cmd
	done chan error
}

type snapshot struct {
	Commit        string `json:"commit"`
	Suggestion    string `json:"suggestion"`
	SuggestionKey string `json:"suggestion_key"`
	Preedit       []struct {
		Text string `json:"text"`
	} `json:"preedit"`
	Context uint64 `json:"context_id"`
}

func (s snapshot) text() string {
	var v string
	for _, p := range s.Preedit {
		v += p.Text
	}
	return v
}

type reply struct {
	OK       bool     `json:"ok"`
	Error    string   `json:"error"`
	Session  uint64   `json:"session"`
	Snapshot snapshot `json:"snapshot"`
	Vocab    *struct {
		OK    bool `json:"ok"`
		Error *struct {
			Message string `json:"message"`
		} `json:"error"`
	} `json:"vocab"`
}

type message = map[string]any

func (e *engine) call(m message) (reply, error) {
	var r reply
	if err := e.SetDeadline(time.Now().Add(15 * time.Second)); err != nil {
		return r, err
	}
	b, err := json.Marshal(m)
	if err != nil {
		return r, err
	}
	if err = binary.Write(e.Conn, binary.LittleEndian, uint32(len(b))); err != nil {
		return r, err
	}
	if _, err = e.Write(b); err != nil {
		return r, err
	}
	var n uint32
	if err = binary.Read(e.Conn, binary.LittleEndian, &n); err != nil {
		return r, err
	}
	if n == 0 || n > 8<<20 {
		return r, fmt.Errorf("引擎回覆長度異常 %d", n)
	}
	b = make([]byte, n)
	if _, err = io.ReadFull(e, b); err != nil {
		return r, err
	}
	if err = json.Unmarshal(b, &r); err != nil {
		return r, err
	}
	if !r.OK {
		return r, fmt.Errorf("引擎拒絕 %v 操作 %s", m["op"], r.Error)
	}
	return r, nil
}

func start(cfg config, dir string, enabled bool) (*engine, error) {
	if err := os.Mkdir(dir, 0700); err != nil {
		return nil, err
	}
	// 只複製明確指定的匯入碼表，不讀桌面使用者的詞庫或紀錄。
	if cfg.tables != "" {
		if err := os.Mkdir(filepath.Join(dir, "tables"), 0700); err != nil {
			return nil, err
		}
		for _, file := range []string{"lingmi.bin", "table.bin"} {
			b, err := os.ReadFile(filepath.Join(cfg.tables, file))
			if errors.Is(err, os.ErrNotExist) {
				continue
			}
			if err != nil {
				return nil, err
			}
			if err = os.WriteFile(filepath.Join(dir, "tables", file), b, 0600); err != nil {
				return nil, err
			}
		}
	}
	settings, _ := json.Marshal(message{"personal_learning": enabled && cfg.learn, "chinese_completion": enabled, "selection": "statistical"})
	if err := os.WriteFile(filepath.Join(dir, "settings.json"), settings, 0600); err != nil {
		return nil, err
	}
	socket := filepath.Join(dir, "engine.sock")
	cmd := exec.Command(cfg.server, "-data", cfg.data, "-socket", socket, "-user", filepath.Join(dir, "user.json"), "-install-watch", "off")
	cmd.Env = append(os.Environ(), "HOME="+dir, "XDG_DATA_HOME="+dir, "XDG_CONFIG_HOME="+dir, "XDG_RUNTIME_DIR="+dir)
	cmd.Stderr = os.Stderr
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	e := &engine{cmd: cmd, done: make(chan error, 1)}
	go func() { e.done <- cmd.Wait() }()
	deadline := time.After(30 * time.Second)
	for {
		c, err := net.DialTimeout("unix", socket, time.Second)
		if err == nil {
			e.Conn = c
			return e, nil
		}
		select {
		case exit := <-e.done:
			return nil, fmt.Errorf("引擎已結束 %v (%w)", exit, err)
		case <-deadline:
			_ = cmd.Process.Kill()
			<-e.done
			return nil, fmt.Errorf("等待引擎逾時 %w", err)
		case <-time.After(20 * time.Millisecond):
		}
	}
}

func (e *engine) stop() error {
	_, err := e.call(message{"op": "drain"})
	e.Close()
	select {
	case exit := <-e.done:
		return errors.Join(err, exit)
	case <-time.After(5 * time.Second):
		_ = e.cmd.Process.Kill()
		<-e.done
		return errors.New("引擎未正常結束")
	}
}

func (e *engine) add(words []string) error {
	if len(words) == 0 {
		return nil
	}
	r, err := e.call(message{"op": "vocab", "vocab": message{"op": "phrase-add", "texts": words}})
	if err != nil {
		return err
	}
	if r.Vocab == nil || !r.Vocab.OK {
		if r.Vocab != nil && r.Vocab.Error != nil {
			return errors.New(r.Vocab.Error.Message)
		}
		return errors.New("引擎不支援自訂詞")
	}
	return nil
}

func (e *engine) play(t trace, accept bool) (m counts, err error) {
	r, err := e.call(message{"op": "open", "kind": t.Kind})
	if err != nil {
		return m, err
	}
	id := r.Session
	defer func() { _, closeErr := e.call(message{"op": "close", "session": id}); err = errors.Join(err, closeErr) }()
	send := func(req message) (snapshot, error) {
		r, err := e.call(message{"op": "handle", "session": id, "req": req})
		return r.Snapshot, err
	}
	if _, err = send(message{"type": "context", "context_enabled": true}); err != nil {
		return m, err
	}
	key := func(k string) (snapshot, error) {
		s, err := send(message{"type": "key", "key": k})
		if err == nil && s.Context != 0 {
			_, err = send(message{"type": "context", "on": true, "context_id": s.Context})
		}
		return s, err
	}
	return replay(t, accept, key)
}
