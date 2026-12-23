package bulk

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/cr1315/atlassian-tools/internal/confluence/archive"
)

// CollectArchives は import の位置引数を、取り込むアーカイブのパスの並びにする（docs/requirement.md の 3.3）。
// 引数ごとに、上から順に見る。
//
//  1. ファイルがある → そのファイル（名前がアーカイブでなければ誤り）
//  2. フォルダがある → 直下のアーカイブ（名前の順。下のフォルダはたどらない）
//  3. どちらもなく、* ? [ を含む → パターンに当たったアーカイブ（名前の順）
//
// 実在を先に見るのは、[1].page.zip のような名前をパターンとして読まないため。
// Windows の PowerShell と cmd はパターンを展開しないので、ここで展開する。
// フォルダとパターンでは、アーカイブの名前でないものは黙って飛ばす。1 つも残らなければ誤り。
// 同じファイルは 2 度並べない。Confluence には問い合わせない。中身は Import が展開するときに確かめる。
func CollectArchives(args []string) ([]string, error) {
	var out []string
	seen := map[string]bool{}
	for _, arg := range args {
		found, err := collect(arg)
		if err != nil {
			return nil, err
		}
		for _, p := range found {
			key := p
			if abs, err := filepath.Abs(p); err == nil {
				key = abs
			}
			if !seen[key] {
				seen[key] = true
				out = append(out, p)
			}
		}
	}
	return out, nil
}

func collect(arg string) ([]string, error) {
	info, err := os.Stat(arg)
	switch {
	case err == nil && info.IsDir():
		entries, err := os.ReadDir(arg) // 名前の順
		if err != nil {
			return nil, fmt.Errorf("フォルダを読めません: %w", err)
		}
		paths := make([]string, 0, len(entries))
		for _, e := range entries {
			paths = append(paths, filepath.Join(arg, e.Name()))
		}
		found := archivesIn(paths)
		if len(found) == 0 {
			return nil, fmt.Errorf("フォルダ %s の直下に、アーカイブ（*%s・*%s）がありません", arg, archive.ExtPage, archive.ExtFolder)
		}
		return found, nil
	case err == nil:
		if _, err := archive.ParseName(arg); err != nil {
			return nil, err
		}
		if !info.Mode().IsRegular() {
			return nil, fmt.Errorf("アーカイブがファイルではありません: %s", arg)
		}
		return []string{arg}, nil
	case errors.Is(err, fs.ErrNotExist) && strings.ContainsAny(arg, "*?["):
		matches, gerr := filepath.Glob(arg) // 名前の順
		if gerr != nil {
			return nil, fmt.Errorf("パターンを読めません: %q", arg)
		}
		found := archivesIn(matches)
		if len(found) == 0 {
			return nil, fmt.Errorf("パターン %s に当たるアーカイブ（*%s・*%s）がありません", arg, archive.ExtPage, archive.ExtFolder)
		}
		return found, nil
	default:
		return nil, fmt.Errorf("アーカイブを開けません: %w", err)
	}
}

// archivesIn は paths のうち、名前がアーカイブで、ファイルであるものを、並びを変えずに返す。
func archivesIn(paths []string) []string {
	var out []string
	for _, p := range paths {
		if _, err := archive.ParseName(p); err != nil {
			continue
		}
		if info, err := os.Stat(p); err != nil || !info.Mode().IsRegular() {
			continue
		}
		out = append(out, p)
	}
	return out
}
