// Package testing_connector は、組み立て地点のテストが、実物の Connector の登録とパスワードの検証の
// 受信を動かすための部品である。
//
// 委任サインインは Connector、Sourcing、Authentication をまたぐので、結線は組み立て地点のテストが
// 確かめる。そのテストが Connector の内部のパッケージを import せずに済むよう、必要な操作だけを出す。
package testing_connector

import (
	"context"
	"crypto/tls"
	"net/http"
	"testing"
	"time"

	"github.com/ambi/idmagic/backend/directoryconnector/internal/api_http"
	directoryconnectordomain "github.com/ambi/idmagic/backend/directoryconnector/internal/domain"
	"github.com/ambi/idmagic/backend/directoryconnector/internal/ldap_goldap"
	"github.com/ambi/idmagic/backend/directoryconnector/internal/state_file"
	directoryconnectorusecases "github.com/ambi/idmagic/backend/directoryconnector/internal/usecases"
)

// sourceAnchorAttribute は、AD の不変 ID を持つ属性である。
const sourceAnchorAttribute = "mS-DS-ConsistencyGuid"

// Directory は、Connector がパスワードと不変 ID を検証する相手のディレクトリである。
type Directory struct {
	passwords directoryconnectorusecases.PasswordDirectory
	scope     directoryconnectordomain.Scope
}

// SingleEntry は、objectGUID が guid、不変 ID が anchor のただ一人の利用者を持ち、password だけを
// 受け付ける AD の代役を返す。
func SingleEntry(guid, anchor, password string) Directory {
	return Directory{passwords: singleEntry{guid: guid, anchor: anchor, password: password}}
}

// ActiveDirectory は、url の実物の AD を baseDN の範囲で検証するディレクトリを返す。
func ActiveDirectory(t *testing.T, url string, config *tls.Config, bindDN, bindPassword, baseDN string) Directory {
	t.Helper()
	directory, err := ldap_goldap.New(ldap_goldap.Config{
		URL: url, TLS: config, Dialect: directoryconnectordomain.ActiveDirectory,
		BindDN: bindDN, BindPassword: bindPassword, PageSize: 100, Timeout: 5 * time.Second,
	})
	if err != nil {
		t.Fatal(err)
	}
	return Directory{passwords: directory, scope: directoryconnectordomain.Scope{
		BaseDNs: []string{baseDN}, Filter: directoryconnectordomain.DefaultUserFilter(directoryconnectordomain.ActiveDirectory),
	}}
}

// Connector は、Connector API へ登録を済ませた Connector である。
type Connector struct {
	id     string
	client *api_http.Client
	store  *state_file.Store
	keyID  string
}

// Enroll は、realmURL の Connector API へ登録トークンで登録する。
func Enroll(t *testing.T, realmURL string, client *http.Client, enrollmentToken string) *Connector {
	t.Helper()
	store := state_file.New(t.TempDir())
	enrollment, err := directoryconnectorusecases.Enroll(t.Context(), api_http.NewEnrollmentClient(realmURL, client), store, enrollmentToken)
	if err != nil {
		t.Fatal(err)
	}
	key, _, err := store.LoadCredentials()
	if err != nil {
		t.Fatal(err)
	}
	return &Connector{
		id: enrollment.ConnectorID, client: api_http.NewClient(realmURL, client, key, enrollment, time.Now),
		store: store, keyID: enrollment.KeyID,
	}
}

// StartFullRun は、完全再同期の取り込みの開始を要求する。
func (c *Connector) StartFullRun(ctx context.Context) error {
	_, err := c.client.StartRun(ctx, directoryconnectordomain.ModeFull)
	return err
}

// ReceivePasswords は、パスワードの検証の要求を directory で答える受信を始め、テストの終わりに止める。
func (c *Connector) ReceivePasswords(t *testing.T, directory Directory) {
	t.Helper()
	encryption, err := c.store.LoadEncryptionKey(c.keyID)
	if err != nil {
		t.Fatal(err)
	}
	receiver := directoryconnectorusecases.PasswordReceiver{
		API: c.client, Directory: directory.passwords, Scope: directory.scope, Key: encryption, ConnectorID: c.id,
		Mapping: directoryconnectordomain.Mapping{"on_premises_immutable_id": sourceAnchorAttribute},
		Now:     time.Now, Sleep: sleep,
	}
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() {
		defer close(done)
		receiver.Run(ctx)
	}()
	t.Cleanup(func() { cancel(); <-done })
}

func sleep(ctx context.Context, delay time.Duration) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(delay):
		return nil
	}
}

type singleEntry struct{ guid, anchor, password string }

func (d singleEntry) VerifySourceAnchor(_ context.Context, _ directoryconnectordomain.Scope, guid, anchor, attribute string) string {
	if guid == d.guid && anchor == d.anchor && attribute == sourceAnchorAttribute {
		return "accepted"
	}
	return "invalid_credentials"
}

func (d singleEntry) VerifyPassword(_ context.Context, _ directoryconnectordomain.Scope, guid, password string) string {
	if guid == d.guid && password == d.password {
		return "accepted"
	}
	return "invalid_credentials"
}

func (singleEntry) VerifyIdentifierPassword(context.Context, directoryconnectordomain.Scope, string, string, string, string) string {
	return "invalid_credentials"
}
