package fakeconfluence

import (
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
)

// 偽の Confluence が受け付ける認証。テストの .netrc にはこれを書く。
const (
	Email = "me@example.com"
	Token = "fake-token"
)

// スペース。1 つだけ持つ。
const (
	SpaceKey = "TEST"
	SpaceID  = "100"
)

// 一覧の 1 ページの件数。ページ送りをたどることを確かめるため、どの一覧も 2 件ずつ返す。
const pageSize = 2

// Content はページ・フォルダ・ほかの種類（ホワイトボードなど）。テストで見るときの写し。
type Content struct {
	ID       string
	Type     string // page / folder / whiteboard / database / embed
	Title    string
	ParentID string // スペースの直下なら ""
	Version  int
	Message  string // 最後の版のメッセージ
	Body     string // ページの本文（ストレージ形式）
	Position int    // 兄弟の中での並び（direct-children の childPosition）
}

// Attachment は添付。テストで見るときの写し。
type Attachment struct {
	ID        string
	PageID    string
	Title     string
	MediaType string
	Comment   string
	Data      []byte
	Version   int
}

// Request は受けた要求の記録。
type Request struct {
	Method string
	Path   string // URL のパス（クエリを含まない）
	Query  string
	Body   string // JSON の本文。multipart は「添付の名前」だけを残す
}

// Server は偽の Confluence。New で作る。
type Server struct {
	*httptest.Server

	t        testing.TB
	mu       sync.Mutex
	lastID   int
	lastPos  int
	contents map[string]*Content
	atts     map[string]*Attachment
	reqs     []Request
	fails    []failure
}

type failure struct {
	method, path string
	status       int
}

// New は偽の Confluence を TLS で立てる（Site は https://127.0.0.1:<port>）。テストの終わりに止める。
// 要求を送るときは s.Client()（偽の証明書を信じる http.Client）を使う。
func New(t testing.TB) *Server {
	t.Helper()
	s := &Server{t: t, lastID: 1000, contents: map[string]*Content{}, atts: map[string]*Attachment{}}
	s.Server = httptest.NewTLSServer(http.HandlerFunc(s.serve))
	t.Cleanup(s.Close)
	return s
}

// Site は https://127.0.0.1:<port>。
func (s *Server) Site() string { return s.URL }

// URL のための便利な関数。ページとフォルダの、ブラウザーのアドレス欄の形。
func (s *Server) PageURL(id string) string {
	return s.URL + "/wiki/spaces/" + SpaceKey + "/pages/" + id
}

func (s *Server) FolderURL(id string) string {
	return s.URL + "/wiki/spaces/" + SpaceKey + "/folder/" + id
}

func (s *Server) newID() string {
	s.lastID++
	return strconv.Itoa(s.lastID)
}

func (s *Server) add(typ, parentID, title, body string) string {
	s.t.Helper()
	s.mu.Lock()
	defer s.mu.Unlock()
	if parentID != "" && s.contents[parentID] == nil {
		s.t.Fatalf("fakeconfluence: 親 %s がない", parentID)
	}
	id := s.newID()
	s.lastPos++
	s.contents[id] = &Content{ID: id, Type: typ, Title: title, ParentID: parentID, Version: 1, Body: body, Position: s.lastPos}
	return id
}

// AddPage は parentID（"" ならスペースの直下）の下の最後にページを作り、ID を返す。
// テストで木を組み立てるための関数で、タイトルの重複は調べない。
func (s *Server) AddPage(parentID, title, body string) string {
	s.t.Helper()
	return s.add("page", parentID, title, body)
}

// AddFolder は parentID の下の最後にフォルダを作り、ID を返す。
func (s *Server) AddFolder(parentID, title string) string {
	s.t.Helper()
	return s.add("folder", parentID, title, "")
}

// AddOther は、ページとフォルダ以外の種類（whiteboard・database・embed）の子を作る。
func (s *Server) AddOther(typ, parentID, title string) string {
	s.t.Helper()
	return s.add(typ, parentID, title, "")
}

// AddAttachment はページに添付を足し、ID を返す。comment が印（sha256:...）なら、atc が上げたものに見える。
func (s *Server) AddAttachment(pageID, name string, data []byte, comment string) string {
	s.t.Helper()
	s.mu.Lock()
	defer s.mu.Unlock()
	if c := s.contents[pageID]; c == nil || c.Type != "page" {
		s.t.Fatalf("fakeconfluence: ページ %s がない", pageID)
	}
	id := "att" + s.newID()
	s.atts[id] = &Attachment{ID: id, PageID: pageID, Title: name, MediaType: mediaType(name), Comment: comment, Data: slices.Clone(data), Version: 1}
	return id
}

// SetTitle は id のタイトルを、版を変えずに替える。人が画面で名前を変えたことにするための関数
// （フォルダの名前を変える API はない）。タイトルの重複は調べない。
func (s *Server) SetTitle(id, title string) {
	s.t.Helper()
	s.mu.Lock()
	defer s.mu.Unlock()
	c := s.contents[id]
	if c == nil {
		s.t.Fatalf("fakeconfluence: %s がない", id)
	}
	c.Title = title
}

// Fail は、method と path（URL のパス。末尾の * は前方一致）の要求に、status を返すようにする。
// 消すときは ClearFailures。
func (s *Server) Fail(method, path string, status int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.fails = append(s.fails, failure{method, path, status})
}

// ClearFailures は Fail を消す。
func (s *Server) ClearFailures() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.fails = nil
}

// Get は id の写し。なければ ok=false。
func (s *Server) Get(id string) (Content, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	c := s.contents[id]
	if c == nil {
		return Content{}, false
	}
	return *c, true
}

// Children は id（"" ならスペースの直下）の直下の子の写し。並びは Position の順。
func (s *Server) Children(id string) []Content {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []Content
	for _, c := range s.children(id) {
		out = append(out, *c)
	}
	return out
}

// Attachments は pageID の添付の写し。並びは名前の順。
func (s *Server) Attachments(pageID string) []Attachment {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []Attachment
	for _, a := range s.attachments(pageID) {
		b := *a
		b.Data = slices.Clone(a.Data)
		out = append(out, b)
	}
	return out
}

// Count は、受けた要求のうち、method と path（末尾の * は前方一致）に合うものの数。
func (s *Server) Count(method, path string) int {
	n := 0
	for _, r := range s.Requests() {
		if r.Method == method && matchPath(path, r.Path) {
			n++
		}
	}
	return n
}

// Writes は、受けた要求のうち、書き込み（GET と、読むだけの POST を除いたもの）。
func (s *Server) Writes() []Request {
	var out []Request
	for _, r := range s.Requests() {
		if !isRead(r) {
			out = append(out, r)
		}
	}
	return out
}

// Creates は、書き込みのうち POST（ページ・フォルダを作ったもの）。
func (s *Server) Creates() []Request {
	var out []Request
	for _, r := range s.Writes() {
		if r.Method == http.MethodPost {
			out = append(out, r)
		}
	}
	return out
}

// isRead は、何も変えない要求か。convert-ids-to-types は POST だが、種類を読むだけ。
func isRead(r Request) bool {
	return r.Method == http.MethodGet || r.Method == http.MethodPost && r.Path == "/wiki/api/v2/content/convert-ids-to-types"
}

// Requests は受けた要求の写し。
func (s *Server) Requests() []Request {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.reqs)
}

// ResetRequests は記録を消す（木と添付は残す）。
func (s *Server) ResetRequests() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.reqs = nil
}

func matchPath(pattern, path string) bool {
	if p, ok := strings.CutSuffix(pattern, "*"); ok {
		return strings.HasPrefix(path, p)
	}
	return pattern == path
}

// children は id の直下（Position の順）。mu を持って呼ぶ。
func (s *Server) children(id string) []*Content {
	var out []*Content
	for _, c := range s.contents {
		if c.ParentID == id {
			out = append(out, c)
		}
	}
	slices.SortFunc(out, func(a, b *Content) int { return a.Position - b.Position })
	return out
}

// attachments は pageID の添付（名前の順）。mu を持って呼ぶ。
func (s *Server) attachments(pageID string) []*Attachment {
	var out []*Attachment
	for _, a := range s.atts {
		if a.PageID == pageID {
			out = append(out, a)
		}
	}
	slices.SortFunc(out, func(a, b *Attachment) int { return strings.Compare(a.Title, b.Title) })
	return out
}

// sameTitle は、スペースの中に typ で title のもの（except を除く）があるか。mu を持って呼ぶ。
func (s *Server) sameTitle(typ, title, except string) bool {
	for _, c := range s.contents {
		if c.ID != except && c.Type == typ && c.Title == title {
			return true
		}
	}
	return false
}

func mediaType(name string) string {
	switch ext := strings.ToLower(name[strings.LastIndex(name, ".")+1:]); ext {
	case "png":
		return "image/png"
	case "jpg", "jpeg":
		return "image/jpeg"
	case "svg":
		return "image/svg+xml"
	case "drawio":
		return "application/vnd.jgraph.mxfile"
	default:
		return "application/octet-stream"
	}
}
