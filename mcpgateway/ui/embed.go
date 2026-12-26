// Package ui は、MCP Gateway の管理画面のファイルを実行ファイルに埋め込む。
// ゲートウェイを一つの実行ファイルで配置できるように、画面を別に配信しない。
package ui

import "embed"

// Files は、管理画面が配る HTML、CSS、JavaScript である。
//
//go:embed index.html *.css *.js
var Files embed.FS
