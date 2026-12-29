// Package ports は authentication ユースケースが外界に求める境界を定義する。
//
// Password storage の境界。実装は Argon2id 等の OWASP 推奨アルゴリズムを用い、
// 戻り値の encoded 文字列にアルゴリズム・パラメータ・salt を内包する PHC 形式
// を期待する。
package ports

type PasswordHasher interface {
	Hash(password string) (string, error)
	Verify(password, encoded string) (bool, error)
	// HashWithSaltOf は、encoded と同じ salt とパラメータで password の encoded 文字列を作る。
	// 同じ値からは同じ文字列ができるので、salt を共有する一式から一度の計算で一致を探せる。
	HashWithSaltOf(password, encoded string) (string, error)
}
