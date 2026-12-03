package page

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"time"
)

// ファイルの名前（changelog/20261201_initial_commit/10_requirement.md の 4.1）。
const (
	BodyFile       = "page.xhtml"
	MetaFile       = "page.json"
	FolderMetaFile = "folder.json"
	ChildrenDir    = "children"
)

// Meta は page.json。取り込むときに読むのは Title・Site・ID・Children だけで、ほかは知らせるための情報。
type Meta struct {
	ID          string           `json:"id"`
	Title       string           `json:"title"`
	Version     int              `json:"version"`
	Space       string           `json:"space"`
	Site        string           `json:"site"`
	ExportedAt  string           `json:"exportedAt"`
	Attachments []MetaAttachment `json:"attachments"`
	Children    []MetaChild      `json:"children,omitempty"`
}

// MetaAttachment は page.json の attachments の 1 件。
type MetaAttachment struct {
	Title     string `json:"title"`
	MediaType string `json:"mediaType"`
	Comment   string `json:"comment"`
}

// MetaChild は children の 1 件（Confluence での並び）。Type は page か folder。
type MetaChild struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	Type  string `json:"type"`
}

// FolderMeta は folder.json。
type FolderMeta struct {
	Type       string      `json:"type"` // いつも folder
	ID         string      `json:"id"`
	Title      string      `json:"title"`
	Space      string      `json:"space"`
	Site       string      `json:"site"`
	ExportedAt string      `json:"exportedAt"`
	Children   []MetaChild `json:"children,omitempty"`
}

// ReadMeta は dir の page.json を読む。なければ nil, nil。
func ReadMeta(dir string) (*Meta, error) {
	var m Meta
	ok, err := readJSON(filepath.Join(dir, MetaFile), &m)
	if !ok {
		return nil, err
	}
	return &m, nil
}

// ReadFolderMeta は dir の folder.json を読む。なければ nil, nil。
func ReadFolderMeta(dir string) (*FolderMeta, error) {
	var m FolderMeta
	ok, err := readJSON(filepath.Join(dir, FolderMetaFile), &m)
	if !ok {
		return nil, err
	}
	return &m, nil
}

func readJSON(path string, v any) (bool, error) {
	b, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if err := json.Unmarshal(b, v); err != nil {
		return false, fmt.Errorf("%s を JSON として読めません: %w", filepath.Base(path), err)
	}
	return true, nil
}

func writeJSON(path string, v any) error {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(b, '\n'), 0o644)
}

// now は書き出した日時（手元の時刻）。テストで差し替える。
var now = time.Now

func exportedAt() string { return now().Format("2006-01-02T15:04:05") }
