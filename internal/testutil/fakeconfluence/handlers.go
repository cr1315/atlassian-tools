package fakeconfluence

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
)

func (s *Server) serve(w http.ResponseWriter, r *http.Request) {
	req := Request{Method: r.Method, Path: r.URL.Path, Query: r.URL.RawQuery}
	if strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") {
		b, _ := io.ReadAll(r.Body)
		req.Body = string(b)
		r.Body = io.NopCloser(bytes.NewReader(b))
	}

	if !strings.HasPrefix(r.URL.Path, "/media/") { // 本物のメディアのホストは、URL のトークンで認証する
		if u, p, ok := r.BasicAuth(); !ok || u != Email || p != Token {
			s.record(req)
			v1Error(w, http.StatusUnauthorized, "Basic authentication with passwords is deprecated")
			return
		}
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	for _, f := range s.fails {
		if f.method == r.Method && matchPath(f.path, r.URL.Path) {
			s.reqs = append(s.reqs, req)
			v1Error(w, f.status, fmt.Sprintf("fakeconfluence: Fail(%s %s)", f.method, f.path))
			return
		}
	}

	seg := strings.Split(strings.Trim(r.URL.Path, "/"), "/")
	switch {
	case v1Gone(seg, r.Method):
		v1Error(w, http.StatusGone, GoneMessage)

	// ---- v1：残っているもの（v2 に代わりがない）----
	case match(seg, "wiki", "rest", "api", "content", "*", "child", "attachment") && r.Method == http.MethodPut:
		req.Body = s.v1Upload(w, r, seg[4])
	case match(seg, "wiki", "rest", "api", "content", "*", "child", "attachment", "*", "download") && r.Method == http.MethodGet:
		s.v1Download(w, r, seg[4], seg[7])
	case match(seg, "media", "*") && r.Method == http.MethodGet:
		s.media(w, seg[1])

	// ---- v2 ----
	case match(seg, "wiki", "api", "v2", "pages") && r.Method == http.MethodPost:
		s.v2CreatePage(w, r)
	case match(seg, "wiki", "api", "v2", "pages", "*") && r.Method == http.MethodGet:
		s.v2Get(w, r, "page", seg[4])
	case match(seg, "wiki", "api", "v2", "pages", "*") && r.Method == http.MethodPut:
		s.v2UpdatePage(w, r, seg[4])
	case match(seg, "wiki", "api", "v2", "folders", "*") && r.Method == http.MethodGet:
		s.v2Get(w, r, "folder", seg[4])
	case match(seg, "wiki", "api", "v2", "folders") && r.Method == http.MethodPost:
		s.v2CreateFolder(w, r)
	case match(seg, "wiki", "api", "v2", "pages", "*", "direct-children") && r.Method == http.MethodGet:
		s.v2Children(w, r, "page", seg[4])
	case match(seg, "wiki", "api", "v2", "folders", "*", "direct-children") && r.Method == http.MethodGet:
		s.v2Children(w, r, "folder", seg[4])
	case match(seg, "wiki", "api", "v2", "pages", "*", "attachments") && r.Method == http.MethodGet:
		s.v2Attachments(w, r, seg[4])
	case match(seg, "wiki", "api", "v2", "attachments", "*") && r.Method == http.MethodDelete:
		s.v2DeleteAttachment(w, seg[4])
	case match(seg, "wiki", "api", "v2", "content", "convert-ids-to-types") && r.Method == http.MethodPost:
		s.v2ConvertIDs(w, r)
	case match(seg, "wiki", "api", "v2", "spaces", "*") && r.Method == http.MethodGet:
		s.v2Space(w, seg[4])
	default:
		s.t.Errorf("fakeconfluence: 持っていない要求です: %s %s", r.Method, r.URL.RequestURI())
		v1Error(w, http.StatusNotImplemented, "fakeconfluence: not implemented")
	}
	s.reqs = append(s.reqs, req)
}

// GoneMessage は、消えた v1 の API に本物が返す message（2026-12-23 に確かめた）。
const GoneMessage = "com.atlassian.confluence.api.service.exceptions.pagesmodes.GoneException: This deprecated endpoint has been removed."

// v1Gone は、本物で 410 になった v1 の API か。
func v1Gone(seg []string, method string) bool {
	switch {
	case match(seg, "wiki", "rest", "api", "content"):
		return method == http.MethodPost
	case match(seg, "wiki", "rest", "api", "content", "*"):
		return method == http.MethodGet || method == http.MethodPut || method == http.MethodDelete
	case match(seg, "wiki", "rest", "api", "content", "*", "child", "page"),
		match(seg, "wiki", "rest", "api", "content", "*", "child", "attachment"):
		return method == http.MethodGet
	}
	return false
}

func (s *Server) record(req Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.reqs = append(s.reqs, req)
}

// match は、パスの部分が pattern と同じか（"*" は何でもよい）。
func match(seg []string, pattern ...string) bool {
	if len(seg) != len(pattern) {
		return false
	}
	for i, p := range pattern {
		if p != "*" && p != seg[i] {
			return false
		}
	}
	return true
}

// ---- JSON の形 ----

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

// v1 のエラーの形。
func v1Error(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]any{"statusCode": status, "message": message})
}

// v2 のエラーの形。
func v2Error(w http.ResponseWriter, status int, code, title string) {
	writeJSON(w, status, map[string]any{"errors": []map[string]any{{"status": status, "code": code, "title": title, "detail": nil}}})
}

// 本物の v1 の文言（v2 での文言は本物でまだ確かめていない）。
const pageTitleClash = "A page with this title already exists: A page already exists with the same TITLE in this space"

func (s *Server) base() string { return s.URL + "/wiki" }

func (s *Server) webui(c *Content) string {
	if c.Type == "folder" {
		return "/spaces/" + SpaceKey + "/folder/" + c.ID
	}
	return "/spaces/" + SpaceKey + "/pages/" + c.ID
}

// downloadPath は添付の取得先（/wiki からの相対）。v2 の downloadLink も、v1 の _links.download と同じ形（本物と同じ）。
func downloadPath(a *Attachment) string {
	return "/rest/api/content/" + a.PageID + "/child/attachment/" + a.ID + "/download"
}

func (s *Server) v1Attachment(a *Attachment) map[string]any {
	return map[string]any{
		"id": a.ID, "type": "attachment", "status": "current", "title": a.Title,
		"metadata": map[string]any{"mediaType": a.MediaType, "comment": a.Comment},
		"version":  map[string]any{"number": a.Version},
		"_links":   map[string]any{"download": downloadPath(a), "webui": "/pages/viewpageattachments.action?pageId=" + a.PageID},
	}
}

func (s *Server) v2Content(c *Content, withBody bool) map[string]any {
	m := map[string]any{
		"id": c.ID, "status": "current", "title": c.Title, "spaceId": SpaceID,
		"position": c.Position, "version": map[string]any{"number": c.Version, "message": c.Message},
		"_links": map[string]any{"webui": s.webui(c), "base": s.base()},
	}
	if c.Type == "folder" {
		m["type"] = "folder" // 本物も、フォルダには type があり、ページにはない
	}
	if p := s.contents[c.ParentID]; p != nil {
		m["parentId"], m["parentType"] = p.ID, p.Type
	}
	if withBody {
		m["body"] = map[string]any{"storage": map[string]any{"value": c.Body, "representation": "storage"}}
	}
	return m
}

// v2List は v2 の一覧。カーソルは、ここでは位置の数字。limit は pageSize までに切る。next はホストからの相対（本物と同じ）。
func (s *Server) v2List(r *http.Request, all []any) map[string]any {
	q := r.URL.Query()
	start, _ := strconv.Atoi(q.Get("cursor"))
	limit, _ := strconv.Atoi(q.Get("limit"))
	if limit <= 0 || limit > pageSize {
		limit = pageSize
	}
	end := min(start+limit, len(all))
	start = min(start, end)
	links := map[string]any{"base": s.base()}
	if end < len(all) {
		q.Set("cursor", strconv.Itoa(end))
		links["next"] = r.URL.Path + "?" + q.Encode()
	}
	results := all[start:end]
	if results == nil {
		results = []any{}
	}
	return map[string]any{"results": results, "_links": links}
}

// decodeV2 は v2 の本文を読む。本物の資料にない項目（作るときの version など）を送ってきたら、テストを落とす。
func (s *Server) decodeV2(w http.ResponseWriter, r *http.Request, v any) bool {
	d := json.NewDecoder(r.Body)
	d.DisallowUnknownFields()
	if err := d.Decode(v); err != nil {
		s.t.Errorf("fakeconfluence: %s %s の本文を読めません: %v", r.Method, r.URL.Path, err)
		v2Error(w, http.StatusBadRequest, "INVALID_REQUEST_BODY", err.Error())
		return false
	}
	return true
}

type v2PageBody struct {
	ID       string `json:"id"`
	SpaceID  string `json:"spaceId"`
	Status   string `json:"status"`
	Title    string `json:"title"`
	ParentID string `json:"parentId"`
	Body     *struct {
		Representation string `json:"representation"`
		Value          string `json:"value"`
	} `json:"body"`
	Version *struct {
		Number  int    `json:"number"`
		Message string `json:"message"`
	} `json:"version"`
}

// check は、作る・更新するときに共通の決まり。通らなければ 400 を書いて false。
func (b *v2PageBody) check(w http.ResponseWriter) bool {
	switch {
	case b.Status != "current":
		v2Error(w, http.StatusBadRequest, "INVALID_REQUEST_PARAMETER", "status: fakeconfluence は current だけを扱う")
	case strings.TrimSpace(b.Title) == "":
		v2Error(w, http.StatusBadRequest, "INVALID_REQUEST_PARAMETER", "title: Title cannot be empty")
	case b.Body == nil || b.Body.Representation != "storage":
		v2Error(w, http.StatusBadRequest, "INVALID_REQUEST_PARAMETER", "body: fakeconfluence は storage だけを扱う")
	default:
		return true
	}
	return false
}

// ---- v1 ----

// v1Upload は添付を上げる（同じ名前があれば新しい版）。記録に残す文字列を返す。
func (s *Server) v1Upload(w http.ResponseWriter, r *http.Request, pageID string) string {
	if c := s.contents[pageID]; c == nil || c.Type != "page" {
		v1Error(w, http.StatusNotFound, "No content found with id: ContentId{id="+pageID+"}")
		return ""
	}
	if r.Header.Get("X-Atlassian-Token") != "no-check" {
		v1Error(w, http.StatusForbidden, "XSRF check failed")
		return ""
	}
	if err := r.ParseMultipartForm(32 << 20); err != nil {
		v1Error(w, http.StatusBadRequest, "fakeconfluence: multipart を読めません: "+err.Error())
		return ""
	}
	files := r.MultipartForm.File["file"]
	if len(files) == 0 {
		// 本物は 500（2026-12-23 に確かめた）
		v1Error(w, http.StatusInternalServerError, "org.springframework.web.multipart.support.MissingServletRequestPartException: Required request part 'file' is not present")
		return ""
	}
	comment := ""
	if v := r.MultipartForm.Value["comment"]; len(v) > 0 {
		comment = v[0]
	}
	var results []any
	var names []string
	for _, fh := range files {
		f, err := fh.Open()
		if err != nil {
			v1Error(w, http.StatusBadRequest, err.Error())
			return ""
		}
		data, _ := io.ReadAll(f)
		_ = f.Close()
		var a *Attachment
		for _, x := range s.attachments(pageID) {
			if x.Title == fh.Filename { // 大文字・小文字を区別する
				a = x
			}
		}
		if a == nil {
			id := "att" + s.newID()
			a = &Attachment{ID: id, PageID: pageID, Title: fh.Filename, MediaType: mediaType(fh.Filename)}
			s.atts[id] = a
		}
		a.Data, a.Comment = data, comment
		a.Version++
		results = append(results, s.v1Attachment(a))
		names = append(names, fh.Filename)
	}
	writeJSON(w, http.StatusOK, map[string]any{"results": results, "size": len(results), "_links": map[string]any{"base": s.base(), "context": "/wiki"}})
	return "file=" + strings.Join(names, ",") + " comment=" + comment
}

// v1Download は本物と同じく、メディアの URL に 302 で飛ばす。
func (s *Server) v1Download(w http.ResponseWriter, r *http.Request, pageID, attID string) {
	a := s.atts[attID]
	if a == nil || a.PageID != pageID {
		v1Error(w, http.StatusNotFound, "No attachment found")
		return
	}
	http.Redirect(w, r, s.URL+"/media/"+attID+"?token=fake", http.StatusFound)
}

func (s *Server) media(w http.ResponseWriter, attID string) {
	a := s.atts[attID]
	if a == nil {
		http.NotFound(w, nil)
		return
	}
	w.Header().Set("Content-Type", a.MediaType)
	_, _ = w.Write(a.Data)
}

// ---- v2 ----

// v2Get は pages/{id} か folders/{id}。ページは body-format=storage のときだけ本文を返す。
// フォルダに body-format を付けると 404、種類の取り違えも 404（本物と同じ）。
func (s *Server) v2Get(w http.ResponseWriter, r *http.Request, typ, id string) {
	c := s.contents[id]
	bodyFormat := r.URL.Query().Get("body-format")
	if c == nil || c.Type != typ || (typ == "folder" && bodyFormat != "") {
		v2Error(w, http.StatusNotFound, "NOT_FOUND", "Not Found")
		return
	}
	writeJSON(w, http.StatusOK, s.v2Content(c, bodyFormat == "storage"))
}

func (s *Server) v2CreatePage(w http.ResponseWriter, r *http.Request) {
	var b v2PageBody
	if !s.decodeV2(w, r, &b) {
		return
	}
	if b.ID != "" || b.Version != nil {
		s.t.Errorf("fakeconfluence: POST pages に id か version がある（本物の資料にない項目）: %+v", b)
		v2Error(w, http.StatusBadRequest, "INVALID_REQUEST_BODY", "fakeconfluence: id・version は送らない")
		return
	}
	if b.SpaceID != SpaceID {
		v2Error(w, http.StatusBadRequest, "INVALID_REQUEST_PARAMETER", "spaceId: space not found")
		return
	}
	p := s.contents[b.ParentID]
	if p == nil || (p.Type != "page" && p.Type != "folder") {
		v2Error(w, http.StatusBadRequest, "INVALID_REQUEST_PARAMETER", "parentId: parent not found")
		return
	}
	if !b.check(w) {
		return
	}
	if s.sameTitle("page", b.Title, "") {
		v2Error(w, http.StatusBadRequest, "BAD_REQUEST", pageTitleClash)
		return
	}
	id := s.newID()
	s.lastPos++
	c := &Content{ID: id, Type: "page", Title: b.Title, ParentID: p.ID, Version: 1, Body: b.Body.Value, Position: s.lastPos}
	s.contents[id] = c
	writeJSON(w, http.StatusOK, s.v2Content(c, true))
}

func (s *Server) v2UpdatePage(w http.ResponseWriter, r *http.Request, id string) {
	c := s.contents[id]
	if c == nil || c.Type != "page" {
		v2Error(w, http.StatusNotFound, "NOT_FOUND", "Cannot find a page with id ["+id+"]")
		return
	}
	var b v2PageBody
	if !s.decodeV2(w, r, &b) {
		return
	}
	if b.ID != id {
		v2Error(w, http.StatusBadRequest, "INVALID_REQUEST_PARAMETER", "id: must match the path")
		return
	}
	if b.ParentID != "" || b.SpaceID != "" {
		s.t.Errorf("fakeconfluence: PUT pages に parentId か spaceId がある（ページを動かすことは扱わない）: %s", id)
	}
	if !b.check(w) {
		return
	}
	if b.Version == nil || b.Version.Number != c.Version+1 {
		n := 0
		if b.Version != nil {
			n = b.Version.Number
		}
		v2Error(w, http.StatusConflict, "CONFLICT", fmt.Sprintf("Version must be incremented when updating a page. Current Version: [%d]. Provided version: [%d]", c.Version, n))
		return
	}
	if s.sameTitle("page", b.Title, c.ID) {
		v2Error(w, http.StatusBadRequest, "BAD_REQUEST", pageTitleClash)
		return
	}
	c.Title, c.Body, c.Version, c.Message = b.Title, b.Body.Value, b.Version.Number, b.Version.Message
	writeJSON(w, http.StatusOK, s.v2Content(c, true))
}

func (s *Server) v2CreateFolder(w http.ResponseWriter, r *http.Request) {
	var b struct {
		SpaceID  string `json:"spaceId"`
		ParentID string `json:"parentId"`
		Title    string `json:"title"`
	}
	if !s.decodeV2(w, r, &b) {
		return
	}
	if b.SpaceID != SpaceID {
		v2Error(w, http.StatusBadRequest, "INVALID_REQUEST_PARAMETER", "spaceId: space not found")
		return
	}
	parent := ""
	if b.ParentID != "" {
		p := s.contents[b.ParentID]
		if p == nil || (p.Type != "page" && p.Type != "folder") {
			v2Error(w, http.StatusBadRequest, "INVALID_REQUEST_PARAMETER", "parentId: parent not found")
			return
		}
		parent = p.ID
	}
	if strings.TrimSpace(b.Title) == "" {
		v2Error(w, http.StatusBadRequest, "INVALID_REQUEST_PARAMETER", "title: must not be blank")
		return
	}
	if s.sameTitle("folder", b.Title, "") {
		v2Error(w, http.StatusBadRequest, "BAD_REQUEST", "A folder exists with the same title in this space")
		return
	}
	id := s.newID()
	s.lastPos++
	c := &Content{ID: id, Type: "folder", Title: b.Title, ParentID: parent, Version: 1, Position: s.lastPos}
	s.contents[id] = c
	writeJSON(w, http.StatusOK, s.v2Content(c, false))
}

// v2Children は direct-children。
func (s *Server) v2Children(w http.ResponseWriter, r *http.Request, typ, id string) {
	c := s.contents[id]
	if c == nil || c.Type != typ {
		v2Error(w, http.StatusNotFound, "NOT_FOUND", "Not Found")
		return
	}
	var all []any
	for _, k := range s.children(id) {
		all = append(all, map[string]any{"id": k.ID, "status": "current", "title": k.Title, "type": k.Type, "childPosition": k.Position})
	}
	writeJSON(w, http.StatusOK, s.v2List(r, all))
}

// v2Attachments は pages/{id}/attachments（名前の順）。
func (s *Server) v2Attachments(w http.ResponseWriter, r *http.Request, pageID string) {
	if c := s.contents[pageID]; c == nil || c.Type != "page" {
		v2Error(w, http.StatusNotFound, "NOT_FOUND", "Cannot find a page with id ["+pageID+"]")
		return
	}
	var all []any
	for _, a := range s.attachments(pageID) {
		all = append(all, map[string]any{
			"id": a.ID, "status": "current", "title": a.Title, "pageId": a.PageID,
			"mediaType": a.MediaType, "comment": a.Comment, "fileSize": len(a.Data),
			"version": map[string]any{"number": a.Version}, "downloadLink": downloadPath(a),
			"_links": map[string]any{"download": downloadPath(a), "webui": "/pages/viewpageattachments.action?pageId=" + a.PageID},
		})
	}
	writeJSON(w, http.StatusOK, s.v2List(r, all))
}

func (s *Server) v2DeleteAttachment(w http.ResponseWriter, id string) {
	if s.atts[id] == nil {
		v2Error(w, http.StatusNotFound, "NOT_FOUND", "Can't find attachment with id: "+id)
		return
	}
	delete(s.atts, id)
	w.WriteHeader(http.StatusNoContent)
}

// v2ConvertIDs は content/convert-ids-to-types。ない ID は results に入れない。
func (s *Server) v2ConvertIDs(w http.ResponseWriter, r *http.Request) {
	var b struct {
		ContentIDs []any `json:"contentIds"`
	}
	if !s.decodeV2(w, r, &b) {
		return
	}
	results := map[string]string{}
	for _, v := range b.ContentIDs {
		id := fmt.Sprint(v)
		if c := s.contents[id]; c != nil {
			results[id] = c.Type
		} else if s.atts[id] != nil {
			results[id] = "attachment"
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"results": results})
}

func (s *Server) v2Space(w http.ResponseWriter, id string) {
	if id != SpaceID {
		v2Error(w, http.StatusNotFound, "NOT_FOUND", "Not Found")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"id": SpaceID, "key": SpaceKey, "name": "テストのスペース", "type": "global", "status": "current"})
}
