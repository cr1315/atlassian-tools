// Package page は ③ ページの層。ページのフォルダ（page.xhtml・page.json・図）と、
// Confluence のページ 1 枚を行き来させる。フォルダ（Confluence のフォルダ）の 1 件も、ここで扱う。
//
// 判定はしない。② bulk から渡された「ID X を更新」「親 P の下に作成」を、そのまま実行する。
// アーカイブ（zip）は知らない。展開済みのフォルダだけを見る。
package page
