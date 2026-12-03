// Package atlassian は ④ 共通の層のうち、製品（Confluence・Jira・Bitbucket）をまたぐ部分。
// サイト、ページなどの指定（URL）、認証（.netrc の行から探す）、HTTP、ページ送り、エラーを持つ。
//
// 製品ごとの URL と JSON の形は、internal/<製品>/api に置く。
package atlassian
