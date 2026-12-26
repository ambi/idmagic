// Package frontend は、MCP Gateway の管理画面を実行ファイルに埋め込む。
// ゲートウェイを一つの実行ファイルで配置できるように、画面を別に配信しない。
package frontend

import "embed"

// Files は、ビルドした画面を dist の下に持つ。まだビルドしていなければ、画面のファイルを持たない。
//
//go:embed all:dist
var Files embed.FS
