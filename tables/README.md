# 碼表

| 檔案 | 內容 |
|---|---|
| `cangjie3.tsv` | 倉頡三代，30,364 個碼。每行是碼、Tab、這個碼的字，字的順序同來源 |
| `cangjie3-plus.LICENSE` | 來源附的 LICENSE 原文 |

來源是[倉頡三代補完計劃](https://github.com/Arthurmcarthur/Cangjie3-Plus)的 `cj3-30000.txt`，commit `26a3e71f6328ab3aa0505304803bb8d8092ee785`，SHA-256 `0473363b09e1e58d686ef07bb5e3d3bd204fe85e7c200250d0af87032095fcec`。

速成碼表由程式取倉頡碼的第一碼與最後一碼產生，不另外存檔。候選順序在使用時依字頻排，也不寫進碼表。

更新：

```sh
go run ./cmd/0c-zigen-table cj3-30000.txt > tables/cangjie3.tsv
go test ./...
```
