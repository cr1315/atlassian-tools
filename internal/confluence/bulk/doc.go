// Package bulk は ② 一括の層。アーカイブの木（.page.zip / .folder.zip と、その中の children/）をたどり、
// 1 件ずつ ③ page に渡す。
//
// 「何が正か」を決めるのは、この層の 2 つの関数だけ（changelog/20261201_initial_commit/10_requirement.md の 3.3）。
//
//	DecideTitle   -t → 先頭の <title> → page.json / folder.json の title → 名前
//	DecideTarget  ID で当てる → 親の直下で同じ種類・同じタイトル → 作る
//
// アーカイブを扱うのはこの層だけ（internal/confluence/archive を import してよいのはここだけ）。
package bulk
