package server_http

// IdManagement のアカウント API に、ApiTokens が発行した API アクセストークンを提示したときの
// テナントと主体の束縛を確かめる。トークンの署名、`iss` と `aud`、保存した `user_id` の照合は
// ApiTokens と OAuth2 が持つので、IdManagement の経路だけを組み立てたテストでは観測できない。

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	rows "github.com/ambi/idmagic/idmagic/shared/storage/testing_rows"

	apitokendomain "github.com/ambi/idmagic/idmagic/apitoken/domain"
	userdomain "github.com/ambi/idmagic/idmagic/idmanagement/user/domain"
	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"
)

// accountProfileRequest は realm のアカウント API のプロフィールへ、bearer を提示して要求する。
func (s *apiTokenStack) accountProfileRequest(t *testing.T, method, realm, bearer string, body any) *httptest.ResponseRecorder {
	t.Helper()
	var payload []byte
	if body != nil {
		var err error
		if payload, err = json.Marshal(body); err != nil {
			t.Fatal(err)
		}
	}
	request := httptest.NewRequest(method, "/realms/"+realm+"/api/account/v1/profile", bytes.NewReader(payload))
	if len(payload) > 0 {
		request.Header.Set("Content-Type", "application/json")
	}
	request.Header.Set("Origin", apiTokenIssuer)
	request.Header.Set("Authorization", "Bearer "+bearer)
	return s.do(request)
}

// storedUser は保存層から利用者を読み直す。
func (s *apiTokenStack) storedUser(t *testing.T, sub string) userdomain.User {
	t.Helper()
	user, err := s.users.FindBySub(context.Background(), sub)
	if err != nil || user == nil {
		t.Fatalf("FindBySub(%s)=(%v,%v)", sub, user, err)
	}
	return *user
}

func sameName(left, right *string) bool {
	if left == nil || right == nil {
		return left == right
	}
	return *left == *right
}

// 要求は拒否され、対象ユーザーの属性は変更されない。
//
// テナント束縛は 6 重になっている。最も外側は署名鍵そのものがテナントごとに
// 分かれていることで、これは「1 本外すと落ちる」形の防護ではない。
// 内側の 5 本 (`iss` の照合、`aud` の照合、テナントで絞った `jti` 参照、
// `ResolveAuthentication` のテナント判定、`loadSelf` のテナント判定) をすべて外しても、
// 越境したトークンは acme の鍵では検証できないため拒否は残る。
// このテストが固定するのは境界が保たれていることであり、特定の 1 行の有無ではない。
// 取り外せる判定に対する変更耐性は、同じ具体例の `user_id` の側が持つ。
//
//spec:covers EX-IDMANAGEMENT-002-03: (テナントの側): トークンのテナントが操作対象と一致しない
func TestAccountTokenFromAnotherTenantChangesNothing(t *testing.T) {
	stack := newApiTokenStack(t)
	// default のテナントで target に固定したトークンを、acme のレルムへ持ち込む。
	foreignToken, _, err := stack.tokens.Issue(
		stack.realmContext(t, tenancydomain.DefaultRealm), tenancydomain.DefaultTenantID, apiTokenTargetSub,
		"account across tenants",
		apitokendomain.Scopes{apitokendomain.ScopeAccountRead, apitokendomain.ScopeAccountWrite}.Strings(), 7, "",
	)
	if err != nil {
		t.Fatal(err)
	}
	before := stack.storedUser(t, apiTokenTargetSub)

	for _, refusal := range []struct {
		name, method string
		body         any
	}{
		{"参照", http.MethodGet, nil},
		{"変更", http.MethodPatch, map[string]any{"name": "renamed-across-tenants"}},
	} {
		t.Run(refusal.name, func(t *testing.T) {
			refused := stack.accountProfileRequest(t, refusal.method, apiTokenOtherRealm, foreignToken, refusal.body)
			if refused.Code < http.StatusBadRequest {
				t.Fatalf("越境したトークンが status=%d body=%s で受理された", refused.Code, refused.Body.String())
			}
			// 拒否が対象の属性を返していないこと。
			if refusal.method == http.MethodGet && strings.Contains(refused.Body.String(), before.PreferredUsername) {
				t.Fatalf("越境した参照が対象の属性を返した: %s", refused.Body.String())
			}
		})
	}

	// 拒否が何も変えていないこと。default 側の target は表示名も更新時刻もそのまま。
	after := stack.storedUser(t, apiTokenTargetSub)
	if !sameName(after.Name, before.Name) || !after.UpdatedAt.Equal(before.UpdatedAt) {
		t.Fatalf("越境した変更が通った: name=%v updated_at=%s", after.Name, after.UpdatedAt)
	}

	// 対照: 発行元のレルムなら同じトークンで同じ変更が通る。
	accepted := stack.accountProfileRequest(t, http.MethodPatch, tenancydomain.DefaultRealm, foreignToken,
		map[string]any{"name": "renamed-in-home-realm"})
	if accepted.Code != http.StatusOK {
		t.Fatalf("前提が壊れている: 発行元レルムの変更が status=%d body=%s", accepted.Code, accepted.Body.String())
	}
	if name := stack.storedUser(t, apiTokenTargetSub).Name; name == nil || *name != "renamed-in-home-realm" {
		t.Fatalf("前提が壊れている: 発行元レルムでも表示名が変わらない: %v", name)
	}
}

// 一致しない要求は拒否され、どちらの利用者の属性も変更されない。
//
// アカウント API の操作対象はトークン自身の主体なので、この不一致は保存された
// トークンの `user_id` と JWT の `sub` が食い違ったときにだけ起こる。判定は
// フェイルクローズで二重にある。どちらが選ばれても操作が通ってはならないのは、
// 「トークンが名乗る主体」と「サーバが記録した主体」のどちらを信じるかを
// 決めきれていない状態だからである。
//
//spec:covers EX-IDMANAGEMENT-002-03: (`user_id` の側): トークンの `user_id` が操作対象と
func TestAccountTokenWithMismatchedUserIDChangesNothing(t *testing.T) {
	stack := newApiTokenStack(t)
	token, _, err := stack.tokens.Issue(
		stack.realmContext(t, tenancydomain.DefaultRealm), tenancydomain.DefaultTenantID, apiTokenTargetSub,
		"account with mismatched user",
		apitokendomain.Scopes{apitokendomain.ScopeAccountRead, apitokendomain.ScopeAccountWrite}.Strings(), 7, "",
	)
	if err != nil {
		t.Fatal(err)
	}
	// 保存されたトークンの主体だけを admin へ書き換える。JWT の `sub` は target のまま。
	stored, err := stack.repo.List(context.Background(), tenancydomain.DefaultTenantID)
	if err != nil {
		t.Fatal(err)
	}
	if len(stored) != 1 {
		t.Fatalf("前提が壊れている: 保存されたトークンが %d 件", len(stored))
	}
	stored[0].UserID = apiTokenAdminSub
	if _, err := rows.Isolated(t).Exec(t.Context(), "UPDATE api_tokens SET user_id = $1 WHERE id = $2", stored[0].UserID, stored[0].ID); err != nil {
		t.Fatal(err)
	}

	beforeTarget := stack.storedUser(t, apiTokenTargetSub)
	beforeAdmin := stack.storedUser(t, apiTokenAdminSub)

	refused := stack.accountProfileRequest(t, http.MethodPatch, tenancydomain.DefaultRealm, token,
		map[string]any{"name": "renamed-by-mismatched-token"})
	if refused.Code != http.StatusUnauthorized {
		t.Fatalf("status=%d body=%s, want 401", refused.Code, refused.Body.String())
	}
	if !strings.Contains(refused.Body.String(), "urn:idmagic:error:invalid_token") {
		t.Fatalf("body=%s, want invalid_token", refused.Body.String())
	}
	// 拒否がどちらの利用者も変えていないこと。どちらか一方でも動けば、
	// サーバは食い違いをどちらかへ丸めて操作を通したことになる。
	for _, expected := range []userdomain.User{beforeTarget, beforeAdmin} {
		after := stack.storedUser(t, expected.ID)
		if !sameName(after.Name, expected.Name) || !after.UpdatedAt.Equal(expected.UpdatedAt) {
			t.Fatalf("%s が変わった: name=%v updated_at=%s", expected.ID, after.Name, after.UpdatedAt)
		}
	}

	// 対照: 食い違いを戻すと同じトークンで同じ変更が通る。
	stored[0].UserID = apiTokenTargetSub
	if _, err := rows.Isolated(t).Exec(t.Context(), "UPDATE api_tokens SET user_id = $1 WHERE id = $2", stored[0].UserID, stored[0].ID); err != nil {
		t.Fatal(err)
	}
	accepted := stack.accountProfileRequest(t, http.MethodPatch, tenancydomain.DefaultRealm, token,
		map[string]any{"name": "renamed-by-consistent-token"})
	if accepted.Code != http.StatusOK {
		t.Fatalf("前提が壊れている: 一致したトークンの変更が status=%d body=%s", accepted.Code, accepted.Body.String())
	}
	if name := stack.storedUser(t, apiTokenTargetSub).Name; name == nil || *name != "renamed-by-consistent-token" {
		t.Fatalf("前提が壊れている: 一致したトークンでも表示名が変わらない: %v", name)
	}
}
