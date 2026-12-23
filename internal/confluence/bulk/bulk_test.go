package bulk

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/cr1315/atlassian-tools/internal/atlassian"
	"github.com/cr1315/atlassian-tools/internal/confluence/api"
	"github.com/cr1315/atlassian-tools/internal/confluence/archive"
	"github.com/cr1315/atlassian-tools/internal/confluence/page"
	"github.com/cr1315/atlassian-tools/internal/testutil/fakeconfluence"
)

func newClient(t *testing.T) (*api.Client, *fakeconfluence.Server) {
	t.Helper()
	s := fakeconfluence.New(t)
	ac := atlassian.NewClient(atlassian.Site(s.Site()), atlassian.Credentials{Email: fakeconfluence.Email, Token: fakeconfluence.Token}, "atc/test")
	ac.HTTP = s.Client()
	return api.New(ac), s
}

func img(name string) string {
	return `<ac:image><ri:attachment ri:filename="` + name + `" /></ac:image>`
}

// tree はアーカイブの中を、入れ子のまま「パス」の行にする（中の子のアーカイブも開く）。
func tree(t *testing.T, zipPath string) []string {
	t.Helper()
	b, err := os.ReadFile(zipPath)
	if err != nil {
		t.Fatal(err)
	}
	return treeBytes(t, filepath.Base(zipPath), b)
}

func treeBytes(t *testing.T, name string, b []byte) []string {
	t.Helper()
	zr, err := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, f := range zr.File {
		out = append(out, name+"/"+f.Name)
		if strings.HasSuffix(f.Name, ".page.zip") || strings.HasSuffix(f.Name, ".folder.zip") {
			r, _ := f.Open()
			inner, _ := io.ReadAll(r)
			_ = r.Close()
			out = append(out, treeBytes(t, name+"/"+f.Name, inner)...)
		}
	}
	slices.Sort(out)
	return out
}

// readInZip は zip の中の 1 つのファイル（name）を読む。
func readInZip(t *testing.T, zipPath, name string) []byte {
	t.Helper()
	zr, err := zip.OpenReader(zipPath)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = zr.Close() }()
	for _, f := range zr.File {
		if f.Name == name {
			r, _ := f.Open()
			b, _ := io.ReadAll(r)
			_ = r.Close()
			return b
		}
	}
	t.Fatalf("%s に %s がない", zipPath, name)
	return nil
}

// sample は 親ページ → [子ページ（図あり）, フォルダ → [孫ページ, 孫フォルダ], ホワイトボード] の木を作る。
type sample struct {
	space, root, child, folder, grand, grandFolder, board string
}

func makeSample(s *fakeconfluence.Server) sample {
	var x sample
	x.space = s.AddPage("", "スペース", "")
	x.root = s.AddPage(x.space, "親", "<p>root</p>")
	x.child = s.AddPage(x.root, "子 A", "<p>a</p>"+img("図 1.png")+img("手.png"))
	s.AddAttachment(x.child, "図 1.png", []byte("one"), page.Mark([]byte("one")))
	s.AddAttachment(x.child, "手.png", []byte("hand"), "")
	x.folder = s.AddFolder(x.root, "資料")
	x.grand = s.AddPage(x.folder, "孫", "<p>g</p>")
	x.grandFolder = s.AddFolder(x.folder, "孫フォルダ")
	x.board = s.AddOther("whiteboard", x.root, "ボード")
	return x
}

func TestExportTree(t *testing.T) {
	c, s := newClient(t)
	ctx := context.Background()
	x := makeSample(s)
	out := t.TempDir()
	var log bytes.Buffer

	z, err := Export(ctx, c, x.root, out, ExportOptions{Recursive: true, Log: &log})
	if err != nil {
		t.Fatal(err)
	}
	r := x.root + "_親.page.zip"
	a := r + "/" + x.child + "_子_A.page.zip"
	f := r + "/" + x.folder + "_資料.folder.zip"
	g := f + "/" + x.grand + "_孫.page.zip"
	gf := f + "/" + x.grandFolder + "_孫フォルダ.folder.zip"
	want := []string{
		a, a + "/meta.json", a + "/page.xhtml", a + "/図 1.png", a + "/手.png",
		f, g, gf, f + "/meta.json", g + "/meta.json", g + "/page.xhtml", gf + "/meta.json",
		r + "/meta.json", r + "/page.xhtml",
	}
	slices.Sort(want)
	if got := tree(t, z); !slices.Equal(got, want) {
		t.Errorf("木 =\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	var m page.Meta
	if err := json.Unmarshal(readInZip(t, z, "meta.json"), &m); err != nil {
		t.Fatal(err)
	}
	wantChildren := []page.MetaChild{{ID: x.child, Title: "子 A", Type: "page"}, {ID: x.folder, Title: "資料", Type: "folder"}}
	if !slices.Equal(m.Children, wantChildren) {
		t.Errorf("children = %+v", m.Children)
	}
	if !strings.Contains(log.String(), "ボード") || !strings.Contains(log.String(), "whiteboard") {
		t.Errorf("ホワイトボードの警告がない: %s", log.String())
	}

	// -f がなければ止まる。-f で上書き
	if _, err := Export(ctx, c, x.root, out, ExportOptions{}); err == nil || !strings.Contains(err.Error(), "-f") {
		t.Errorf("同じ名前 = %v", err)
	}
	if _, err := Export(ctx, c, x.root, out, ExportOptions{Force: true}); err != nil {
		t.Fatal(err)
	}
	if got := tree(t, z); slices.ContainsFunc(got, func(p string) bool { return strings.Count(p, ".zip") > 1 }) {
		t.Errorf("-r なしで上書きしたのに子がある: %v", got)
	}
	var m2 page.Meta
	if err := json.Unmarshal(readInZip(t, z, "meta.json"), &m2); err != nil || m2.Children != nil {
		t.Errorf("-r なしの children = %+v", m2.Children)
	}
	if info, err := os.Stat(z); err != nil || runtime.GOOS != "windows" && info.Mode().Perm() != 0o644 {
		t.Errorf("出力の権限 = %v, %v, want 0644", info.Mode().Perm(), err)
	}
	entries, _ := os.ReadDir(out)
	if len(entries) != 1 {
		t.Errorf("出力フォルダに一時ファイルが残っている: %v", entries)
	}

	// フォルダだけ
	fz, err := Export(ctx, c, x.folder, out, ExportOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if got := tree(t, fz); !slices.Equal(got, []string{x.folder + "_資料.folder.zip/meta.json"}) {
		t.Errorf("フォルダ = %v", got)
	}
	if _, err := Export(ctx, c, x.board, out, ExportOptions{}); err == nil {
		t.Error("ホワイトボードを書き出した")
	}

	// 名前が .page.zip で終わる添付は、子と区別できないので止める（半端なアーカイブも残さない）
	odd := s.AddPage(x.root, "変な添付", "")
	s.AddAttachment(odd, "前の書き出し.page.zip", []byte("z"), "")
	before, _ := os.ReadDir(out)
	if _, err := Export(ctx, c, odd, out, ExportOptions{}); err == nil || !strings.Contains(err.Error(), "区別できない") {
		t.Errorf("名前が .page.zip で終わる添付 = %v", err)
	}
	if after, _ := os.ReadDir(out); len(after) != len(before) {
		t.Errorf("出力が増えた: %v", after)
	}
}

func TestExportChildren(t *testing.T) {
	c, s := newClient(t)
	ctx := context.Background()
	x := makeSample(s)

	out := t.TempDir()
	zs, err := ExportChildren(ctx, c, x.root, out, ExportOptions{})
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, z := range zs {
		names = append(names, filepath.Base(z))
	}
	if strings.Join(names, ",") != x.child+"_子_A.page.zip,"+x.folder+"_資料.folder.zip" {
		t.Errorf("-p = %v", names)
	}
	if got := tree(t, zs[1]); len(got) != 1 {
		t.Errorf("-p（-r なし）のフォルダ = %v", got)
	}

	out = t.TempDir()
	zs, err = ExportChildren(ctx, c, x.root, out, ExportOptions{Recursive: true})
	if err != nil {
		t.Fatal(err)
	}
	if got := tree(t, zs[1]); len(got) != 6 {
		t.Errorf("-p -r のフォルダ = %v", got)
	}
	if _, err := ExportChildren(ctx, c, x.root, out, ExportOptions{}); err == nil || !strings.Contains(err.Error(), "-f") {
		t.Errorf("同じ名前 = %v", err)
	}

	var log bytes.Buffer
	zs, err = ExportChildren(ctx, c, x.grand, t.TempDir(), ExportOptions{Log: &log})
	if err != nil || zs != nil || !strings.Contains(log.String(), "書き出す子がありません") {
		t.Errorf("子のないページ = %v, %v, %s", zs, err, log.String())
	}
}

// count はスペースの中のページとフォルダの数。
func count(s *fakeconfluence.Server, id string) int {
	n := 0
	for _, c := range s.Children(id) {
		n += 1 + count(s, c.ID)
	}
	return n
}

func TestRoundTrip(t *testing.T) {
	c, s := newClient(t)
	ctx := context.Background()
	x := makeSample(s)
	z, err := Export(ctx, c, x.root, t.TempDir(), ExportOptions{Recursive: true})
	if err != nil {
		t.Fatal(err)
	}
	before := count(s, x.space)
	uploads := func() int {
		n := 0
		for _, r := range s.Writes() {
			if r.Method == http.MethodPut && strings.HasSuffix(r.Path, "/child/attachment") {
				n++
			}
		}
		return n
	}

	// そのまま取り込む（-u）：新しいページもフォルダもできない。印のない添付は 1 回だけ上げ直す
	s.ResetRequests()
	if _, err := Import(ctx, c, z, Into{Kind: IntoPage, ID: x.root}, ImportOptions{Prune: true, Recursive: true}); err != nil {
		t.Fatal(err)
	}
	if n := count(s, x.space); n != before {
		t.Errorf("ページ・フォルダの数 = %d, want %d", n, before)
	}
	if c := s.Creates(); len(c) != 0 {
		t.Errorf("作った: %+v", c)
	}
	if n := uploads(); n != 1 {
		t.Errorf("1 回目に上げた数 = %d, want 1（手.png）", n)
	}
	for _, id := range []string{x.root, x.child, x.grand} {
		if got, _ := s.Get(id); got.Version != 2 {
			t.Errorf("%s の版 = %d, want 2", got.Title, got.Version)
		}
	}
	if got, _ := s.Get(x.child); got.Body != "<p>a</p>"+img("図 1.png")+img("手.png") {
		t.Errorf("本文が変わった: %q", got.Body)
	}
	if got, _ := s.Get(x.folder); got.Version != 1 {
		t.Errorf("タイトルが同じフォルダの版 = %d, want 1（何も送らない）", got.Version)
	}

	// 2 回目（-p で親の下に）：ID で当たる。何も上げない
	s.ResetRequests()
	if _, err := Import(ctx, c, z, Into{Kind: UnderParent, ID: x.space, ParentKind: api.KindPage}, ImportOptions{Prune: true, Recursive: true}); err != nil {
		t.Fatal(err)
	}
	if n := count(s, x.space); n != before || len(s.Creates()) != 0 || uploads() != 0 {
		t.Errorf("2 回目：数 %d（want %d）、作った %d、上げた %d", n, before, len(s.Creates()), uploads())
	}
}

func TestImportIntoAnotherParent(t *testing.T) {
	c, s := newClient(t)
	ctx := context.Background()
	x := makeSample(s)
	z, err := Export(ctx, c, x.root, t.TempDir(), ExportOptions{Recursive: true})
	if err != nil {
		t.Fatal(err)
	}
	// 別のスペースのように見せるため、元の木のタイトルを変えておく（同じスペースでは、ページのタイトルは重複できない）
	other := s.AddFolder(x.space, "移し先")
	for _, id := range []string{x.root, x.child, x.grand} {
		ct, _ := s.Get(id)
		if _, err := c.UpdatePage(ctx, id, ct.Title+"（元）", ct.Version+1, "", ct.Body); err != nil {
			t.Fatal(err)
		}
	}
	for _, id := range []string{x.folder, x.grandFolder} {
		ct, _ := s.Get(id)
		s.SetTitle(id, ct.Title+"（元）") // フォルダの名前を変える API はないので、人が画面で変えたことにする
	}

	id, err := Import(ctx, c, z, Into{Kind: UnderParent, ID: other, ParentKind: api.KindFolder}, ImportOptions{Prune: true, Recursive: true})
	if err != nil {
		t.Fatal(err)
	}
	if id == x.root {
		t.Fatal("別の親の下なのに、元のページに当たった")
	}
	var got []string
	var walk func(id, indent string)
	walk = func(id, indent string) {
		for _, ch := range s.Children(id) {
			got = append(got, indent+ch.Type+":"+ch.Title)
			walk(ch.ID, indent+"  ")
		}
	}
	walk(other, "")
	want := []string{"page:親", "  page:子 A", "  folder:資料", "    page:孫", "    folder:孫フォルダ"}
	if !slices.Equal(got, want) {
		t.Errorf("移し先の木 =\n%s", strings.Join(got, "\n"))
	}
	newChild := s.Children(id)[0]
	if n := len(s.Attachments(newChild.ID)); n != 2 {
		t.Errorf("子の図 = %d", n)
	}
}

// writeZip は、ページのアーカイブを作る。files は名前 → 中身。children は子のアーカイブ。
func writeZip(t *testing.T, dir, name string, files map[string]string, children ...string) string {
	t.Helper()
	src := t.TempDir()
	for n, d := range files {
		if err := os.WriteFile(filepath.Join(src, n), []byte(d), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	out := filepath.Join(dir, name)
	if err := archive.Pack(src, children, out); err != nil {
		t.Fatal(err)
	}
	return out
}

func TestImportMatching(t *testing.T) {
	c, s := newClient(t)
	ctx := context.Background()
	root := s.AddPage("", "ルート", "")
	under := Into{Kind: UnderParent, ID: root, ParentKind: api.KindPage}
	dir := t.TempDir()

	// -p で作る → もう一度流すとタイトルで当たる
	z := writeZip(t, dir, "01_手順.page.zip", map[string]string{"page.xhtml": "<p>1</p>"})
	id1, err := Import(ctx, c, z, under, ImportOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := s.Get(id1); got.Title != "手順" || got.ParentID != root {
		t.Errorf("作った = %+v（名前の先頭の番号を除いたものがタイトル）", got)
	}
	id2, err := Import(ctx, c, z, under, ImportOptions{})
	if err != nil || id2 != id1 {
		t.Errorf("2 回目 = %s, %v, want %s を更新", id2, err, id1)
	}

	// ページと同じタイトルのフォルダは、取り違えない
	fz := writeZip(t, dir, "手順.folder.zip", map[string]string{"meta.json": `{"type":"folder","title":"手順"}`})
	fid, err := Import(ctx, c, fz, under, ImportOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := s.Get(fid); fid == id1 || got.Type != "folder" {
		t.Errorf("フォルダ = %+v", got)
	}
	if fid2, _ := Import(ctx, c, fz, under, ImportOptions{}); fid2 != fid {
		t.Errorf("フォルダの 2 回目 = %s, want %s", fid2, fid)
	}

	// <title> で名前を変えたアーカイブを -p で → ID で当たって、同じページの名前が変わる
	meta := `{"id":"` + id1 + `","title":"手順","site":"` + s.Site() + `"}`
	rz := writeZip(t, dir, "x.page.zip", map[string]string{"page.xhtml": "<title>新しい手順</title>\n<p>2</p>", "meta.json": meta})
	if id, err := Import(ctx, c, rz, under, ImportOptions{}); err != nil || id != id1 {
		t.Errorf("名前を変えた = %s, %v", id, err)
	}
	if got, _ := s.Get(id1); got.Title != "新しい手順" {
		t.Errorf("タイトル = %s", got.Title)
	}

	// 名前の先頭の数字を ID として読まない（一番上も子も）
	other := s.AddPage(root, "関係ない", "<p>keep</p>")
	inner := writeZip(t, dir, other+"_子.page.zip", map[string]string{"page.xhtml": "<p>c</p>"})
	nz := writeZip(t, dir, other+"_番号.page.zip", map[string]string{"page.xhtml": "<p>n</p>"}, inner)
	nid, err := Import(ctx, c, nz, under, ImportOptions{Recursive: true})
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := s.Get(other); got.Version != 1 || nid == other {
		t.Errorf("名前の数字の ID のページが変わった: %+v", got)
	}
	if kids := s.Children(nid); len(kids) != 1 || kids[0].Title != "子" {
		t.Errorf("子 = %+v", kids)
	}

	// 別のサイトの meta.json の id では当てない（タイトルで探す）
	wz := writeZip(t, dir, "w.page.zip", map[string]string{"page.xhtml": "<p>w</p>", "meta.json": `{"id":"` + id1 + `","title":"別サイト","site":"https://other.atlassian.net"}`})
	if id, err := Import(ctx, c, wz, under, ImportOptions{}); err != nil || id == id1 {
		t.Errorf("別のサイト = %s, %v", id, err)
	}

	// meta.json の type が拡張子と違えば止める（何も書かない）
	s.ResetRequests()
	mz := writeZip(t, dir, "m.page.zip", map[string]string{"page.xhtml": "<p/>", "meta.json": `{"type":"folder","title":"取り違え"}`})
	if _, err := Import(ctx, c, mz, under, ImportOptions{}); err == nil || !strings.Contains(err.Error(), "種類の取り違え") {
		t.Errorf("type の食い違い = %v", err)
	}
	if w := s.Writes(); len(w) != 0 {
		t.Errorf("書き込んだ: %+v", w)
	}
}

func TestImportTitleAndOrder(t *testing.T) {
	c, s := newClient(t)
	ctx := context.Background()
	root := s.AddPage("", "ルート", "")
	dir := t.TempDir()

	b := writeZip(t, dir, "02_B.page.zip", map[string]string{"page.xhtml": "<p/>"})
	a := writeZip(t, dir, "01_A.page.zip", map[string]string{"page.xhtml": "<title>A の title</title>"})
	f := writeZip(t, dir, "500_F.folder.zip", map[string]string{"meta.json": `{"type":"folder","title":"F の json"}`})
	p300 := writeZip(t, dir, "300_P.page.zip", map[string]string{"page.xhtml": "<p/>", "meta.json": `{"type":"page","title":"P の json"}`})
	// children の順：500（フォルダ）、300（ページ）。書いていない 01_A・02_B は、その後ろに名前の順
	top := writeZip(t, dir, "親.page.zip", map[string]string{
		"page.xhtml": "<title></title><p/>",
		"meta.json":  `{"title":"親の json","children":[{"id":"500","title":"F","type":"folder"},{"id":"300","title":"P","type":"page"}]}`,
	}, b, a, f, p300)

	id, err := Import(ctx, c, top, Into{Kind: UnderParent, ID: root, ParentKind: api.KindPage}, ImportOptions{Title: "-t のタイトル", Recursive: true})
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := s.Get(id); got.Title != "-t のタイトル" {
		t.Errorf("-t = %s", got.Title)
	}
	var got []string
	for _, ch := range s.Children(id) {
		got = append(got, ch.Title)
	}
	if strings.Join(got, ",") != "F の json,P の json,A の title,B" {
		t.Errorf("子の順とタイトル = %v（-t は一番上だけ）", got)
	}
}

// フォルダのタイトルが違っても、名前は変えずに警告し、子の取り込みは続ける（フォルダの名前を変える API はない）。
func TestImportFolderTitleDiffers(t *testing.T) {
	c, s := newClient(t)
	ctx := context.Background()
	root := s.AddPage("", "ルート", "")
	f := s.AddFolder(root, "今の名前")
	dir := t.TempDir()
	kid := writeZip(t, dir, "01_子.page.zip", map[string]string{"page.xhtml": "<p>c</p>"})
	fz := writeZip(t, dir, f+"_今の名前.folder.zip", map[string]string{"meta.json": `{"type":"folder","title":"新しい名前"}`}, kid)

	var log bytes.Buffer
	id, err := Import(ctx, c, fz, Into{Kind: IntoPage, ID: f}, ImportOptions{Recursive: true, Log: &log})
	if err != nil {
		t.Fatal(err)
	}
	if id != f {
		t.Errorf("id = %s, want %s", id, f)
	}
	if got, _ := s.Get(f); got.Title != "今の名前" || got.Version != 1 {
		t.Errorf("フォルダ = %+v（変えない）", got)
	}
	if !strings.Contains(log.String(), "警告：フォルダ "+f+" のタイトルは「今の名前」のままです。「新しい名前」にするには") {
		t.Errorf("警告 = %q", log.String())
	}
	if kids := s.Children(f); len(kids) != 1 || kids[0].Title != "子" || kids[0].Body != "<p>c</p>" {
		t.Errorf("子 = %+v（取り込みは続ける）", kids)
	}
}

// -r がなければ、一番上だけを取り込み、中の子は取り込まずに数を知らせる。
func TestImportWithoutRecursive(t *testing.T) {
	c, s := newClient(t)
	ctx := context.Background()
	root := s.AddPage("", "ルート", "")
	dir := t.TempDir()
	a := writeZip(t, dir, "01_A.page.zip", map[string]string{"page.xhtml": "<p>a</p>"})
	f := writeZip(t, dir, "02_F.folder.zip", map[string]string{"meta.json": `{"type":"folder"}`})
	top := writeZip(t, dir, "親.page.zip", map[string]string{"page.xhtml": "<p>親</p>"}, a, f)

	var log bytes.Buffer
	id, err := Import(ctx, c, top, Into{Kind: UnderParent, ID: root, ParentKind: api.KindPage}, ImportOptions{Log: &log})
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := s.Get(id); got.Title != "親" || got.Body != "<p>親</p>" {
		t.Errorf("一番上 = %+v", got)
	}
	if kids := s.Children(id); len(kids) != 0 {
		t.Errorf("子を取り込んだ: %+v", kids)
	}
	if len(s.Creates()) != 1 {
		t.Errorf("作った数 = %d, want 1", len(s.Creates()))
	}
	if !strings.Contains(log.String(), "子のアーカイブ 2 個は取り込みませんでした（子まで取り込むなら -r）") {
		t.Errorf("知らせ = %q", log.String())
	}
}

func TestDecideTitle(t *testing.T) {
	mk := func(files map[string]string) *archive.Unpacked {
		d := t.TempDir()
		for n, v := range files {
			_ = os.WriteFile(filepath.Join(d, n), []byte(v), 0o644)
		}
		return &archive.Unpacked{Kind: archive.KindPage, Dir: d}
	}
	n, _ := archive.ParseName("12_名前.page.zip")
	tests := []struct {
		name     string
		override string
		files    map[string]string
		k        Kind
		want     string
	}{
		{"-t", " t ", map[string]string{"page.xhtml": "<title>x</title>"}, UnderParent, "t"},
		{"title", "", map[string]string{"page.xhtml": "<title> A &amp; B </title>"}, UnderParent, "A & B"},
		{"空の title は飛ばす", "", map[string]string{"page.xhtml": "<title></title>", "meta.json": `{"title":"json"}`}, UnderParent, "json"},
		{"h1 はタイトルではない", "", map[string]string{"page.xhtml": "<h1>見出し</h1>"}, UnderParent, "名前"},
		{"更新なら今のまま", "", map[string]string{"page.xhtml": "<p/>"}, IntoPage, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := DecideTitle(tt.override, mk(tt.files), n, tt.k)
			if err != nil || got != tt.want {
				t.Errorf("= %q, %v, want %q", got, err, tt.want)
			}
		})
	}
	empty, _ := archive.ParseName("12_.page.zip")
	if _, err := DecideTitle("", mk(map[string]string{"page.xhtml": "<p/>"}), empty, UnderParent); err == nil {
		t.Error("タイトルが決まらないのに通った")
	}
}
