// Package api は ④ Confluence の REST API を、型の付いたメソッドにしたもの。
// 上の層には API の JSON の形を見せない。
//
// ページもフォルダも v2（/wiki/api/v2）を使う。v1（/wiki/rest/api）は、v2 に代わりのない
// 添付を上げることと中身を取ることだけに使う。atc が使っていた v1 の content 系
// （content/{id} の GET・PUT・DELETE、POST content、GET child/attachment）は、本物で 410 Gone になった（2026-12-23）。
//
// v1 の子の一覧（content/{id}/child/page）にはフォルダが出てこなかったので、子をたどるときは
// v2 の pages/{id}/direct-children と folders/{id}/direct-children を使う。
package api
