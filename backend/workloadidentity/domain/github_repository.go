package domain

// GitHubRepository は、GitHub Actions の主体を組み立てる公開リポジトリの名前と ID である。
type GitHubRepository struct {
	// FullName は "<所有者>/<リポジトリ>" で、大文字と小文字は GitHub の表記に従う。
	FullName string
	ID       int64
	OwnerID  int64
}
