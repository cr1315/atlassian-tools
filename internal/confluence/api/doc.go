// Package api は ④ Confluence の REST API を、型の付いたメソッドにしたもの。
// 上の層には API の JSON の形を見せない。
//
// ページは v1（/wiki/rest/api/content）、フォルダと「子の一覧」は v2（/wiki/api/v2）を使う。
// v1 の子の一覧（content/{id}/child/page）にはフォルダが出てこないので、子をたどるときは
// v2 の pages/{id}/direct-children と folders/{id}/direct-children を使う（changelog/20261201_initial_commit/20_design.md の 3.2）。
package api
