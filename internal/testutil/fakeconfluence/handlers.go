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
	case match(seg, "wiki", "rest", "api", "content") && r.Method == http.MethodPost:
		s.v1Create(w, r)
	case match(seg, "wiki", "rest", "api", "content", "*") && r.Method == http.MethodGet:
		s.v1Get(w, r, seg[4])
	case match(seg, "wiki", "rest", "api", "content", "*") && r.Method == http.MethodPut:
		s.v1Update(w, r, seg[4])
	case match(seg, "wiki", "rest", "api", "content", "*") && r.Method == http.MethodDelete:
		s.v1Delete(w, seg[4])
	case match(seg, "wiki", "rest", "api", "content", "*", "child", "page") && r.Method == http.MethodGet:
		s.v1ChildPages(w, r, seg[4])
	case match(seg, "wiki", "rest", "api", "content", "*", "child", "attachment") && r.Method == http.MethodGet:
		s.v1Attachments(w, r, seg[4])
	case match(seg, "wiki", "rest", "api", "content", "*", "child", "attachment") && r.Method == http.MethodPut:
		req.Body = s.v1Upload(w, r, seg[4])
	case match(seg, "wiki", "rest", "api", "content", "*", "child", "attachment", "*", "download") && r.Method == http.MethodGet:
		s.v1Download(w, r, seg[4], seg[7])
	case match(seg, "media", "*") && r.Method == http.MethodGet:
		s.media(w, seg[1])
	case match(seg, "wiki", "api", "v2", "pages", "*") && r.Method == http.MethodGet:
		s.v2Get(w, r, "page", seg[4])
	case match(seg, "wiki", "api", "v2", "folders", "*") && r.Method == http.MethodGet:
		s.v2Get(w, r, "folder", seg[4])
	case match(seg, "wiki", "api", "v2", "folders") && r.Method == http.MethodPost:
		s.v2CreateFolder(w, r)
	case match(seg, "wiki", "api", "v2", "pages", "*", "direct-children") && r.Method == http.MethodGet:
		s.v2Children(w, r, "page", seg[4])
	case match(seg, "wiki", "api", "v2", "folders", "*", "direct-children") && r.Method == http.MethodGet:
		s.v2Children(w, r, "folder", seg[4])
	default:
		s.t.Errorf("fakeconfluence: 持っていない要求です: %s %s", r.Method, r.URL.RequestURI())
		v1Error(w, http.StatusNotImplemented, "fakeconfluence: not implemented")
	}
	s.reqs = append(s.reqs, req)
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

func (s *Server) base() string { return s.URL + "/wiki" }

func (s *Server) webui(c *Content) string {
	if c.Type == "folder" {
		return "/spaces/" + SpaceKey + "/folder/" + c.ID
	}
	return "/spaces/" + SpaceKey + "/pages/" + c.ID
}

// v1Content は v1 の content の形。expand にあるものだけを入れる（本物と同じ）。
func (s *Server) v1Content(c *Content, expand string) map[string]any {
	ex := map[string]bool{}
	for _, e := range strings.Split(expand, ",") {
		ex[strings.TrimSpace(e)] = true
	}
	m := map[string]any{
		"id": c.ID, "type": c.Type, "status": "current", "title": c.Title,
		"_links": map[string]any{"webui": s.webui(c), "base": s.base(), "context": "/wiki", "self": s.base() + "/rest/api/content/" + c.ID},
	}
	if ex["space"] {
		id, _ := strconv.Atoi(SpaceID)
		m["space"] = map[string]any{"id": id, "key": SpaceKey, "name": "テストのスペース", "type": "global"}
	}
	if ex["version"] {
		m["version"] = map[string]any{"number": c.Version, "message": c.Message, "minorEdit": false}
	}
	if ex["body.storage"] && c.Type == "page" {
		m["body"] = map[string]any{"storage": map[string]any{"value": c.Body, "representation": "storage"}}
	}
	if ex["ancestors"] {
		var anc []map[string]any
		for p := s.contents[c.ParentID]; p != nil; p = s.contents[p.ParentID] {
			anc = append([]map[string]any{{"id": p.ID, "type": p.Type, "title": p.Title}}, anc...)
		}
		m["ancestors"] = anc
	}
	return m
}

func (s *Server) v1Attachment(a *Attachment, expand string) map[string]any {
	m := map[string]any{
		"id": a.ID, "type": "attachment", "status": "current", "title": a.Title,
		"extensions": map[string]any{"mediaType": a.MediaType, "fileSize": len(a.Data), "comment": a.Comment},
		"_links": map[string]any{
			"download": "/rest/api/content/" + a.PageID + "/child/attachment/" + a.ID + "/download",
			"webui":    "/pages/viewpageattachments.action?pageId=" + a.PageID,
		},
	}
	if strings.Contains(expand, "metadata") {
		m["metadata"] = map[string]any{"mediaType": a.MediaType, "comment": a.Comment}
	}
	if strings.Contains(expand, "version") {
		m["version"] = map[string]any{"number": a.Version}
	}
	return m
}

func (s *Server) v2Content(c *Content) map[string]any {
	m := map[string]any{
		"id": c.ID, "type": c.Type, "status": "current", "title": c.Title, "spaceId": SpaceID,
		"position": c.Position, "version": map[string]any{"number": c.Version, "message": c.Message},
		"_links": map[string]any{"webui": s.webui(c), "base": s.base()},
	}
	if p := s.contents[c.ParentID]; p != nil {
		m["parentId"], m["parentType"] = p.ID, p.Type
	}
	return m
}

// v1List は v1 の一覧（start・limit）。limit は pageSize までに切る。next は base からの相対。
func v1List(r *http.Request, base string, results []any) map[string]any {
	q := r.URL.Query()
	start, _ := strconv.Atoi(q.Get("start"))
	limit, _ := strconv.Atoi(q.Get("limit"))
	if limit <= 0 || limit > pageSize {
		limit = pageSize
	}
	end := min(start+limit, len(results))
	start = min(start, end)
	links := map[string]any{"base": base, "context": "/wiki"}
	if end < len(results) {
		q.Set("start", strconv.Itoa(end))
		q.Set("limit", strconv.Itoa(limit))
		q.Set("next", "true")
		links["next"] = strings.TrimPrefix(r.URL.Path, "/wiki") + "?" + q.Encode()
	}
	return map[string]any{"results": results[start:end], "start": start, "limit": limit, "size": end - start, "_links": links}
}

// ---- v1 ----

type v1Body struct {
	Type  string `json:"type"`
	Title string `json:"title"`
	Space *struct {
		Key string `json:"key"`
	} `json:"space"`
	Ancestors []struct {
		ID string `json:"id"`
	} `json:"ancestors"`
	Version *struct {
		Number  int    `json:"number"`
		Message string `json:"message"`
	} `json:"version"`
	Body *struct {
		Storage *struct {
			Value          string `json:"value"`
			Representation string `json:"representation"`
		} `json:"storage"`
	} `json:"body"`
}

func (b *v1Body) storage() (string, bool) {
	if b.Body == nil || b.Body.Storage == nil {
		return "", false
	}
	return b.Body.Storage.Value, true
}

func decode(w http.ResponseWriter, r *http.Request, v any) bool {
	if err := json.NewDecoder(r.Body).Decode(v); err != nil {
		v1Error(w, http.StatusBadRequest, "fakeconfluence: JSON を読めません: "+err.Error())
		return false
	}
	return true
}

func (s *Server) v1Get(w http.ResponseWriter, r *http.Request, id string) {
	c := s.contents[id]
	if c == nil {
		v1Error(w, http.StatusNotFound, "No content found with id: ContentId{id="+id+"}")
		return
	}
	writeJSON(w, http.StatusOK, s.v1Content(c, r.URL.Query().Get("expand")))
}

func (s *Server) v1Create(w http.ResponseWriter, r *http.Request) {
	var b v1Body
	if !decode(w, r, &b) {
		return
	}
	if b.Type != "page" {
		s.t.Errorf("fakeconfluence: v1 で page 以外を作ろうとした: %q（フォルダは v2 で作る）", b.Type)
		v1Error(w, http.StatusBadRequest, "fakeconfluence: v1 で作れるのは page だけ")
		return
	}
	if b.Space == nil || b.Space.Key != SpaceKey {
		v1Error(w, http.StatusBadRequest, "Could not create content with type page: space not found")
		return
	}
	parent := ""
	if len(b.Ancestors) > 0 {
		p := s.contents[b.Ancestors[0].ID]
		if p == nil || (p.Type != "page" && p.Type != "folder") {
			v1Error(w, http.StatusBadRequest, "Could not find parent with id "+b.Ancestors[0].ID)
			return
		}
		parent = p.ID
	}
	body, ok := b.storage()
	if !ok {
		v1Error(w, http.StatusBadRequest, "fakeconfluence: body.storage がない")
		return
	}
	if strings.TrimSpace(b.Title) == "" {
		v1Error(w, http.StatusBadRequest, "Title cannot be empty")
		return
	}
	if s.sameTitle("page", b.Title, "") {
		v1Error(w, http.StatusBadRequest, "com.atlassian.confluence.api.service.exceptions.api.BadRequestException: A page with this title already exists: A page already exists with the same TITLE in this space")
		return
	}
	id := s.newID()
	s.lastPos++
	c := &Content{ID: id, Type: "page", Title: b.Title, ParentID: parent, Version: 1, Body: body, Position: s.lastPos}
	if b.Version != nil {
		c.Message = b.Version.Message
	}
	s.contents[id] = c
	writeJSON(w, http.StatusOK, s.v1Content(c, "space,version,body.storage,ancestors"))
}

func (s *Server) v1Update(w http.ResponseWriter, r *http.Request, id string) {
	c := s.contents[id]
	if c == nil {
		v1Error(w, http.StatusNotFound, "No content found with id: ContentId{id="+id+"}")
		return
	}
	var b v1Body
	if !decode(w, r, &b) {
		return
	}
	if b.Type != c.Type {
		v1Error(w, http.StatusBadRequest, fmt.Sprintf("fakeconfluence: type が違う（%q、今は %q）", b.Type, c.Type))
		return
	}
	if len(b.Ancestors) > 0 {
		s.t.Errorf("fakeconfluence: PUT に ancestors がある（ページを動かすことは扱わない）: %s", id)
	}
	if b.Version == nil || b.Version.Number != c.Version+1 {
		v1Error(w, http.StatusConflict, fmt.Sprintf("com.atlassian.confluence.api.service.exceptions.ecosystem.ConflictException: Version must be incremented on update. Current version is: %d", c.Version))
		return
	}
	body, hasBody := b.storage()
	switch c.Type {
	case "page":
		if !hasBody {
			v1Error(w, http.StatusBadRequest, "fakeconfluence: ページの PUT に body.storage がない")
			return
		}
		if s.sameTitle("page", b.Title, c.ID) {
			v1Error(w, http.StatusBadRequest, "com.atlassian.confluence.api.service.exceptions.api.BadRequestException: A page with this title already exists: A page already exists with the same TITLE in this space")
			return
		}
	case "folder":
		if b.Body != nil {
			s.t.Errorf("fakeconfluence: フォルダの PUT に本文がある: %s", id)
			v1Error(w, http.StatusBadRequest, "fakeconfluence: フォルダに本文はない")
			return
		}
		// 本物は、フォルダの名前の変更では重複を止めない
	default:
		v1Error(w, http.StatusBadRequest, "fakeconfluence: "+c.Type+" は変えられない")
		return
	}
	if strings.TrimSpace(b.Title) == "" {
		v1Error(w, http.StatusBadRequest, "Title cannot be empty")
		return
	}
	c.Title, c.Version, c.Message = b.Title, b.Version.Number, b.Version.Message
	if hasBody {
		c.Body = body
	}
	writeJSON(w, http.StatusOK, s.v1Content(c, "space,version,body.storage,ancestors"))
}

func (s *Server) v1Delete(w http.ResponseWriter, id string) {
	if a := s.atts[id]; a != nil {
		delete(s.atts, id)
		w.WriteHeader(http.StatusNoContent)
		return
	}
	if s.contents[id] != nil {
		s.t.Errorf("fakeconfluence: 添付ではないものを消そうとした: %s（ページの消去は扱わない）", id)
		v1Error(w, http.StatusBadRequest, "fakeconfluence: 消せるのは添付だけ")
		return
	}
	v1Error(w, http.StatusNotFound, "No content found with id: ContentId{id="+id+"}")
}

func (s *Server) v1ChildPages(w http.ResponseWriter, r *http.Request, id string) {
	if s.contents[id] == nil {
		v1Error(w, http.StatusNotFound, "No content found with id: ContentId{id="+id+"}")
		return
	}
	var results []any
	for _, c := range s.children(id) {
		if c.Type == "page" { // 本物と同じく、フォルダは出さない
			results = append(results, s.v1Content(c, r.URL.Query().Get("expand")))
		}
	}
	writeJSON(w, http.StatusOK, v1List(r, s.base(), results))
}

func (s *Server) v1Attachments(w http.ResponseWriter, r *http.Request, pageID string) {
	if c := s.contents[pageID]; c == nil || c.Type != "page" {
		v1Error(w, http.StatusNotFound, "No content found with id: ContentId{id="+pageID+"}")
		return
	}
	var results []any
	for _, a := range s.attachments(pageID) {
		results = append(results, s.v1Attachment(a, r.URL.Query().Get("expand")))
	}
	writeJSON(w, http.StatusOK, v1List(r, s.base(), results))
}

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
		v1Error(w, http.StatusBadRequest, "fakeconfluence: file がない")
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
		results = append(results, s.v1Attachment(a, "metadata,version"))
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

func (s *Server) v2Get(w http.ResponseWriter, r *http.Request, typ, id string) {
	c := s.contents[id]
	if c == nil || c.Type != typ || (typ == "folder" && r.URL.Query().Has("body-format")) {
		v2Error(w, http.StatusNotFound, "NOT_FOUND", "Not Found")
		return
	}
	writeJSON(w, http.StatusOK, s.v2Content(c))
}

func (s *Server) v2CreateFolder(w http.ResponseWriter, r *http.Request) {
	var b struct {
		SpaceID  string `json:"spaceId"`
		ParentID string `json:"parentId"`
		Title    string `json:"title"`
	}
	if err := json.NewDecoder(r.Body).Decode(&b); err != nil {
		v2Error(w, http.StatusBadRequest, "INVALID_REQUEST_BODY", err.Error())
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
	writeJSON(w, http.StatusOK, s.v2Content(c))
}

// v2Children は direct-children。カーソルは、ここでは位置の数字。next はホストからの相対（本物と同じ）。
func (s *Server) v2Children(w http.ResponseWriter, r *http.Request, typ, id string) {
	c := s.contents[id]
	if c == nil || c.Type != typ {
		v2Error(w, http.StatusNotFound, "NOT_FOUND", "Not Found")
		return
	}
	q := r.URL.Query()
	start, _ := strconv.Atoi(q.Get("cursor"))
	limit, _ := strconv.Atoi(q.Get("limit"))
	if limit <= 0 || limit > pageSize {
		limit = pageSize
	}
	kids := s.children(id)
	end := min(start+limit, len(kids))
	start = min(start, end)
	results := []any{}
	for _, k := range kids[start:end] {
		results = append(results, map[string]any{"id": k.ID, "status": "current", "title": k.Title, "type": k.Type, "childPosition": k.Position})
	}
	links := map[string]any{"base": s.base()}
	if end < len(kids) {
		q.Set("cursor", strconv.Itoa(end))
		links["next"] = r.URL.Path + "?" + q.Encode()
	}
	writeJSON(w, http.StatusOK, map[string]any{"results": results, "_links": links})
}
