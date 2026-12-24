// 0c-zigen-table 把倉頡三代補完計劃的 cj3-30000.txt 轉成 tables/cangjie3.tsv。
//
//	go run ./cmd/0c-zigen-table cj3-30000.txt > tables/cangjie3.tsv
package main

import (
	"log"
	"os"

	"github.com/0c-biggo/0c-zigen/internal/table"
)

func main() {
	log.SetFlags(0)
	if len(os.Args) != 2 {
		log.Fatal("用法：0c-zigen-table <cj3-30000.txt>")
	}
	f, err := os.Open(os.Args[1])
	if err != nil {
		log.Fatal(err)
	}
	defer f.Close()
	t, err := table.ReadUpstream(f)
	if err != nil {
		log.Fatal(err)
	}
	if err := t.Write(os.Stdout); err != nil {
		log.Fatal(err)
	}
}
