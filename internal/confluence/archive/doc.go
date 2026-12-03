// Package archive は、アーカイブ（.page.zip / .folder.zip）の形の決まり（changelog/20261201_initial_commit/10_requirement.md の 4 章）。
// 名前の読み書き、中のファイルの配置、展開と作成を持つ。
//
// ② bulk の一部。これを import してよいのは internal/confluence/bulk だけ（③ page はアーカイブを知らない）。
//
//	<ページ ID>_<名前>.page.zip
//	├── page.xhtml          先頭の <title> がタイトルの場所
//	├── page.json
//	├── 図…
//	└── children/           子（.page.zip / .folder.zip）。孫は子のアーカイブの中の children/
//	    ├── 01_<名前>.page.zip
//	    └── 02_<名前>.folder.zip
//
//	<フォルダ ID>_<名前>.folder.zip
//	├── folder.json
//	└── children/
package archive
