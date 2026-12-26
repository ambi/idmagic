package usecases

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	directoryconnectordomain "github.com/ambi/idmagic/idmagic/directoryconnector/internal/domain"
	directoryconnectorports "github.com/ambi/idmagic/idmagic/directoryconnector/internal/ports"
)

// fakeDirectory は検索の範囲のエントリを持ち、受けたフィルターを記録する。
// byBase があれば起点ごとのエントリを、なければどの起点にも entries を返す。
type fakeDirectory struct {
	entries    []directoryconnectordomain.Entry
	byBase     map[string][]directoryconnectordomain.Entry
	byFilter   map[string][]directoryconnectordomain.Entry // フィルターごとのエントリ。User の検索より優先する
	root       directoryconnectordomain.RootInfo
	connectErr error
	filters    []string
	bases      []string
}

func (d *fakeDirectory) Connect(context.Context) (directoryconnectorports.DirectorySession, error) {
	if d.connectErr != nil {
		return nil, d.connectErr
	}
	return d, nil
}

func (d *fakeDirectory) RootInfo(context.Context) (directoryconnectordomain.RootInfo, error) {
	return d.root, nil
}

func (d *fakeDirectory) Search(_ context.Context, baseDN, filter string, _ []string, page func([]directoryconnectordomain.Entry) error) error {
	d.filters = append(d.filters, filter)
	d.bases = append(d.bases, baseDN)
	entries := d.entries
	if d.byBase != nil {
		entries = d.byBase[baseDN]
	}
	if found, ok := d.byFilter[filter]; ok {
		entries = found
	}
	for chunk := range slices.Chunk(entries, 30) {
		if err := page(chunk); err != nil {
			return err
		}
	}
	return nil
}

func (d *fakeDirectory) Close() error { return nil }

// recordingAPI は Connector API へ出した要求を順に記録し、予定した失敗を返す。
type recordingAPI struct {
	calls    []string
	batches  map[string][]directoryconnectordomain.Item
	groups   map[string][]directoryconnectordomain.GroupItem
	failures map[string][]error // 要求の名前ごとに、先頭から一つずつ返す失敗
	runs     int
}

func (a *recordingAPI) fail(call string) error {
	a.calls = append(a.calls, call)
	if queue := a.failures[call]; len(queue) > 0 {
		a.failures[call] = queue[1:]
		return queue[0]
	}
	return nil
}

func (a *recordingAPI) Heartbeat(context.Context) error { return a.fail("heartbeat") }

func (a *recordingAPI) StartRun(_ context.Context, mode directoryconnectordomain.Mode) (string, error) {
	if err := a.fail("start " + string(mode)); err != nil {
		return "", err
	}
	a.runs++
	return fmt.Sprintf("run%d", a.runs), nil
}

func (a *recordingAPI) SendBatch(_ context.Context, runID, batchID string, items []directoryconnectordomain.Item) error {
	if err := a.fail("batch " + batchID); err != nil {
		return err
	}
	if a.batches == nil {
		a.batches = map[string][]directoryconnectordomain.Item{}
	}
	a.batches[batchID] = items
	return nil
}

func (a *recordingAPI) SendGroupBatch(_ context.Context, runID, batchID string, items []directoryconnectordomain.GroupItem) error {
	if err := a.fail("groups " + batchID); err != nil {
		return err
	}
	if a.groups == nil {
		a.groups = map[string][]directoryconnectordomain.GroupItem{}
	}
	a.groups[batchID] = items
	return nil
}

func (a *recordingAPI) CompleteRun(_ context.Context, runID string, itemCount int) error {
	return a.fail(fmt.Sprintf("complete %s %d", runID, itemCount))
}

type memoryCursors struct {
	cursor *directoryconnectordomain.Cursor
}

func (m *memoryCursors) Load(context.Context) (*directoryconnectordomain.Cursor, error) {
	return m.cursor, nil
}

func (m *memoryCursors) Save(_ context.Context, cursor directoryconnectordomain.Cursor) error {
	m.cursor = &cursor
	return nil
}

func people(n int) []directoryconnectordomain.Entry { return peopleFrom(0, n) }

func peopleFrom(start, n int) []directoryconnectordomain.Entry {
	entries := make([]directoryconnectordomain.Entry, n)
	for j := range entries {
		i := start + j
		entries[j] = directoryconnectordomain.Entry{DN: fmt.Sprintf("uid=u%d,ou=people", i), Attributes: []directoryconnectordomain.Attribute{
			{Name: "entryUUID", Values: [][]byte{fmt.Appendf(nil, "uuid-%d", i)}},
			{Name: "uid", Values: [][]byte{fmt.Appendf(nil, "u%d", i)}},
			{Name: "mail", Values: [][]byte{fmt.Appendf(nil, "secret-mail-%d@example.test", i)}},
		}}
	}
	return entries
}

type harness struct {
	syncer  Syncer
	dir     *fakeDirectory
	api     *recordingAPI
	cursors *memoryCursors
	sleeps  []time.Duration
	log     *bytes.Buffer
	now     time.Time
}

func newHarness(t *testing.T, entries []directoryconnectordomain.Entry) *harness {
	t.Helper()
	mapping, err := directoryconnectordomain.EffectiveMapping(directoryconnectordomain.OpenLDAP, nil)
	if err != nil {
		t.Fatal(err)
	}
	h := &harness{
		dir: &fakeDirectory{entries: entries}, api: &recordingAPI{failures: map[string][]error{}},
		cursors: &memoryCursors{}, log: &bytes.Buffer{}, now: time.Date(2026, 10, 24, 12, 0, 0, 0, time.UTC),
	}
	h.syncer = Syncer{
		Directory: h.dir, API: h.api, Cursors: h.cursors,
		Dialect: directoryconnectordomain.OpenLDAP, Scope: directoryconnectordomain.Scope{BaseDNs: []string{"ou=people"}, Filter: directoryconnectordomain.DefaultUserFilter(directoryconnectordomain.OpenLDAP)},
		Mapping: directoryconnectordomain.AttributeMapping{Attributes: mapping}, FullInterval: 24 * time.Hour,
		Now: func() time.Time { return h.now },
		Sleep: func(_ context.Context, d time.Duration) error {
			h.sleeps = append(h.sleeps, d)
			return nil
		},
		Log: slog.New(slog.NewJSONHandler(h.log, nil)),
	}
	return h
}

//spec:covers REQ-DIRECTORYCONNECTOR-003, REQ-DIRECTORYCONNECTOR-004: 接続を報告してから full の実行を始め、項目を読んだ順に 100 件ずつ連番のバッチで送り、送った数で完了し、欠けたエントリを属性値を出さずにログへ出して飛ばし、完了の後に位置を保存する。
func TestSyncSendsAFullRunInBatchesOf100(t *testing.T) {
	entries := people(250)
	entries = slices.Insert(entries, 120, directoryconnectordomain.Entry{DN: "uid=nouuid,ou=people", Attributes: []directoryconnectordomain.Attribute{{Name: "uid", Values: [][]byte{[]byte("nouuid")}}}})
	h := newHarness(t, entries)

	result, err := h.syncer.SyncOnce(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	wantCalls := []string{"heartbeat", "start full", "batch run1-1", "batch run1-2", "batch run1-3", "complete run1 250"}
	if !slices.Equal(h.api.calls, wantCalls) {
		t.Fatalf("calls = %v, want %v", h.api.calls, wantCalls)
	}
	if got := []int{len(h.api.batches["run1-1"]), len(h.api.batches["run1-2"]), len(h.api.batches["run1-3"])}; !slices.Equal(got, []int{100, 100, 50}) {
		t.Fatalf("batch sizes = %v", got)
	}
	if first, last := h.api.batches["run1-1"][0], h.api.batches["run1-3"][49]; first.ExternalID != "uuid-0" || last.ExternalID != "uuid-249" || !first.Enabled {
		t.Fatalf("first=%+v last=%+v, want the order read", first, last)
	}
	if result.Mode != directoryconnectordomain.ModeFull || result.Items != 250 || result.Skipped != 1 {
		t.Fatalf("result = %+v", result)
	}
	if h.cursors.cursor == nil || !h.cursors.cursor.LastFullAt.Equal(h.now) {
		t.Fatalf("cursor = %+v, want saved after the completion", h.cursors.cursor)
	}
	log := h.log.String()
	if !strings.Contains(log, "uid=nouuid,ou=people") || !strings.Contains(log, "entryUUID") {
		t.Fatalf("log does not name the skipped entry: %s", log)
	}
	if strings.Contains(log, "secret-mail") {
		t.Fatalf("log contains an attribute value: %s", log)
	}

	h.now = h.now.Add(time.Hour)
	if _, err := h.syncer.SyncOnce(context.Background()); err != nil {
		t.Fatal(err)
	}
	if want := "(&(objectClass=inetOrgPerson)(modifyTimestamp>=20261024115500Z))"; h.dir.filters[1] != want {
		t.Fatalf("second filter = %s, want %s", h.dir.filters[1], want)
	}
	if h.api.calls[7] != "start incremental" {
		t.Fatalf("second run = %s, want incremental", h.api.calls[7])
	}
}

//spec:covers REQ-DIRECTORYCONNECTOR-010: AD の選択した属性値に正規表現による置換を適用し、外部の不変 ID とほかの属性を保つ。規則の省略または不一致時は取得した値を使う。
func TestSyncTransformsTheSelectedADUsername(t *testing.T) {
	guid := []byte("0123456789abcdef")
	entry := directoryconnectordomain.Entry{DN: "CN=Yamada,OU=Staff", Attributes: []directoryconnectordomain.Attribute{
		{Name: "objectGUID", Values: [][]byte{guid}},
		{Name: "userAccountControl", Values: [][]byte{[]byte("512")}},
		{Name: "userPrincipalName", Values: [][]byte{[]byte("yamada@corp.local")}},
		{Name: "mail", Values: [][]byte{[]byte("other@corp.local")}},
		{Name: "displayName", Values: [][]byte{[]byte("Yamada")}},
	}}
	for _, tc := range []struct {
		name        string
		attribute   string
		pattern     string
		replacement string
		want        string
	}{
		{"UPN", "userPrincipalName", `([^@]+)@corp\.local$`, "${1}@example.com", "yamada@example.com"},
		{"selected attribute", "mail", `@corp\.local$`, "@example.com", "other@example.com"},
		{"case mismatch", "userPrincipalName", `@CORP\.LOCAL$`, "@example.com", "yamada@corp.local"},
		{"case insensitive", "userPrincipalName", `(?i)@CORP\.LOCAL$`, "@example.com", "yamada@example.com"},
		{"not at end", "userPrincipalName", `@corp$`, "@example", "yamada@corp.local"},
		{"remove suffix", "userPrincipalName", `@corp\.local$`, "", "yamada"},
		{"add prefix", "userPrincipalName", "^", "staff-", "staff-yamada@corp.local"},
		{"named capture", "userPrincipalName", `^(?P<account>[^@]+)@(?P<domain>.+)$`, "${domain}/${account}", "corp.local/yamada"},
		{"unmatched optional capture", "userPrincipalName", `^(yamada)(x)?@corp\.local$`, "${1}${2}@example.com", "yamada@example.com"},
		{"all matches", "userPrincipalName", "a", "_", "y_m_d_@corp.loc_l"},
		{"no recursive replacement", "userPrincipalName", `@corp\.local$`, "@example.com@corp.local", "yamada@example.com@corp.local"},
		{"literal dollar", "userPrincipalName", `([^@]+)@corp\.local$`, "$$${1}", "$yamada"},
		{"no rule", "userPrincipalName", "", "", "yamada@corp.local"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := newHarness(t, []directoryconnectordomain.Entry{entry})
			h.syncer.Dialect = directoryconnectordomain.ActiveDirectory
			mapping, err := directoryconnectordomain.EffectiveMapping(h.syncer.Dialect, map[string]string{"preferred_username": tc.attribute})
			if err != nil {
				t.Fatal(err)
			}
			h.syncer.Mapping.Attributes = mapping
			if tc.pattern != "" {
				transform, err := directoryconnectordomain.NewAttributeTransform(tc.pattern, tc.replacement)
				if err != nil {
					t.Fatal(err)
				}
				h.syncer.Mapping.Transforms = directoryconnectordomain.AttributeTransforms{"preferred_username": transform}
			}
			result, err := h.syncer.SyncOnce(t.Context())
			if err != nil || result.Mode != directoryconnectordomain.ModeFull || result.Items != 1 {
				t.Fatalf("sync = %+v, err=%v", result, err)
			}
			items := h.api.batches["run1-1"]
			if len(items) != 1 || items[0].PreferredUsername != tc.want ||
				items[0].ExternalID != "MDEyMzQ1Njc4OWFiY2RlZg==" ||
				items[0].OnPremisesImmutableID != "MDEyMzQ1Njc4OWFiY2RlZg==" ||
				items[0].Email != "other@corp.local" || items[0].Name != "Yamada" {
				t.Fatalf("items = %+v, want username %q and the original identity and attributes", items, tc.want)
			}
		})
	}
}

//spec:covers REQ-DIRECTORYCONNECTOR-010: 標準の文字列属性を独立に変換し、任意属性の欠落値を補わず、空への置換を許容する。
func TestSyncTransformsUserAttributesIndependently(t *testing.T) {
	h := newHarness(t, people(2))
	h.dir.entries[0].Attributes = append(h.dir.entries[0].Attributes,
		directoryconnectordomain.Attribute{Name: "cn", Values: [][]byte{[]byte("Yamada")}},
		directoryconnectordomain.Attribute{Name: "givenName", Values: [][]byte{[]byte("Taro")}},
		directoryconnectordomain.Attribute{Name: "sn", Values: [][]byte{[]byte("Yamada")}},
		directoryconnectordomain.Attribute{Name: "employeeNumber", Values: [][]byte{[]byte("0012")}},
		directoryconnectordomain.Attribute{Name: "departmentNumber", Values: [][]byte{[]byte("10")}},
	)
	h.syncer.Mapping.Transforms = make(directoryconnectordomain.AttributeTransforms)
	for _, rule := range []struct{ name, pattern, replacement string }{
		{"preferred_username", "^", "staff-"},
		{"name", "^", "Staff "},
		{"given_name", "^", "G-"},
		{"family_name", "^", "F-"},
		{"email", `@example\.test$`, "@example.com"},
		{"employee_number", "^.+$", ""},
		{"department", "^", "Dept-"},
	} {
		transform, err := directoryconnectordomain.NewAttributeTransform(rule.pattern, rule.replacement)
		if err != nil {
			t.Fatal(err)
		}
		h.syncer.Mapping.Transforms[rule.name] = transform
	}
	if _, err := h.syncer.SyncOnce(t.Context()); err != nil {
		t.Fatal(err)
	}
	items := h.api.batches["run1-1"]
	want := []directoryconnectordomain.Item{
		{
			ExternalID: "uuid-0", Enabled: true, PreferredUsername: "staff-u0", Name: "Staff Yamada", GivenName: "G-Taro", FamilyName: "F-Yamada",
			Email: "secret-mail-0@example.com", Department: "Dept-10",
		},
		{ExternalID: "uuid-1", Enabled: true, PreferredUsername: "staff-u1", Email: "secret-mail-1@example.com"},
	}
	if !reflect.DeepEqual(items, want) {
		t.Fatalf("items = %+v, want %+v", items, want)
	}
}

//spec:covers REQ-DIRECTORYCONNECTOR-010: 変換結果が空文字列か空白だけになると同期の完了を報告せず、既存の位置を維持する。設定の確認も同じエラーで中断する。
func TestEmptyTransformedUsernameAbortsSyncAndCheck(t *testing.T) {
	for _, replacement := range []string{"", "  "} {
		t.Run(fmt.Sprintf("replacement %q", replacement), func(t *testing.T) {
			h := newHarness(t, people(101))
			if _, err := h.syncer.SyncOnce(t.Context()); err != nil {
				t.Fatal(err)
			}
			committed := *h.cursors.cursor
			h.now = h.now.Add(h.syncer.FullInterval)
			h.api.calls = nil
			transform, err := directoryconnectordomain.NewAttributeTransform("^u100$", replacement)
			if err != nil {
				t.Fatal(err)
			}
			h.syncer.Mapping.Transforms = directoryconnectordomain.AttributeTransforms{"preferred_username": transform}
			result, err := h.syncer.SyncOnce(t.Context())
			if err == nil || !strings.Contains(err.Error(), "uid=u100,ou=people") || !strings.Contains(err.Error(), "empty username") ||
				result.Mode != directoryconnectordomain.ModeFull {
				t.Fatalf("sync = %+v, err=%v, want failed full sync", result, err)
			}
			if want := []string{"heartbeat", "start full", "batch run2-1"}; !slices.Equal(h.api.calls, want) {
				t.Fatalf("calls = %v, want %v", h.api.calls, want)
			}
			if !reflect.DeepEqual(*h.cursors.cursor, committed) {
				t.Fatalf("cursor = %+v, want %+v", h.cursors.cursor, committed)
			}
			h.api.calls = nil
			checked, err := Check(t.Context(), h.dir, h.syncer.Dialect, h.syncer.Scope, h.syncer.Mapping, h.syncer.GroupMapping)
			if err == nil || !strings.Contains(err.Error(), "empty username") || checked.Items != 100 || len(checked.Skipped) != 0 ||
				len(h.api.calls) != 0 || !reflect.DeepEqual(*h.cursors.cursor, committed) {
				t.Fatalf("check = %+v, err=%v, calls=%v cursor=%+v", checked, err, h.api.calls, h.cursors.cursor)
			}
		})
	}
}

//spec:covers REQ-DIRECTORYCONNECTOR-005: 一時的な失敗のバッチを同じバッチ ID で倍の間隔で送り直し、完了を受理されなければ位置を進めず、次の回が同じ位置から新しい実行を始める。
func TestSyncRetriesAndResumesFromTheCommittedCursor(t *testing.T) {
	h := newHarness(t, people(150))
	unavailable := &directoryconnectorports.APIError{Status: 503, Type: "temporarily_unavailable"}
	h.api.failures["batch run1-2"] = []error{unavailable, errors.New("connection reset")}
	if _, err := h.syncer.SyncOnce(context.Background()); err != nil {
		t.Fatal(err)
	}
	if want := []string{"heartbeat", "start full", "batch run1-1", "batch run1-2", "batch run1-2", "batch run1-2", "complete run1 150"}; !slices.Equal(h.api.calls, want) {
		t.Fatalf("calls = %v, want %v", h.api.calls, want)
	}
	if !slices.Equal(h.sleeps, []time.Duration{time.Second, 2 * time.Second}) {
		t.Fatalf("sleeps = %v", h.sleeps)
	}
	committed := *h.cursors.cursor

	h.now = h.now.Add(time.Hour)
	h.api.calls, h.sleeps = nil, nil
	h.api.failures["complete run2 150"] = []error{unavailable, unavailable, unavailable, unavailable, unavailable}
	if _, err := h.syncer.SyncOnce(context.Background()); !errors.Is(err, unavailable) {
		t.Fatalf("error = %v, want the last 503", err)
	}
	if len(h.api.calls) != 4+5 || !slices.Equal(h.sleeps, []time.Duration{time.Second, 2 * time.Second, 4 * time.Second, 8 * time.Second}) {
		t.Fatalf("calls=%v sleeps=%v, want five attempts", h.api.calls, h.sleeps)
	}
	if !reflect.DeepEqual(*h.cursors.cursor, committed) {
		t.Fatalf("cursor = %+v, want the committed %+v", *h.cursors.cursor, committed)
	}

	h.now = h.now.Add(time.Hour)
	if _, err := h.syncer.SyncOnce(context.Background()); err != nil {
		t.Fatal(err)
	}
	if h.dir.filters[1] != h.dir.filters[2] {
		t.Fatalf("resumed filter = %s, want the same position %s", h.dir.filters[2], h.dir.filters[1])
	}
	if !slices.Contains(h.api.calls, "start incremental") || h.api.runs != 3 {
		t.Fatalf("calls = %v, want a new run", h.api.calls)
	}
}

//spec:covers REQ-DIRECTORYCONNECTOR-005: 408 と 429 以外の 4xx は送り直さずに同期を中断し、位置を変えず、408、429、500 は送り直す。
func TestSyncAbortsOnAClientError(t *testing.T) {
	h := newHarness(t, people(10))
	closed := &directoryconnectorports.APIError{Status: 409, Type: "ingestion_run_closed"}
	h.api.failures["batch run1-1"] = []error{closed}
	if _, err := h.syncer.SyncOnce(context.Background()); !errors.Is(err, closed) {
		t.Fatalf("error = %v, want the 409", err)
	}
	if want := []string{"heartbeat", "start full", "batch run1-1"}; !slices.Equal(h.api.calls, want) || len(h.sleeps) != 0 {
		t.Fatalf("calls=%v sleeps=%v, want no retry", h.api.calls, h.sleeps)
	}
	if h.cursors.cursor != nil {
		t.Fatalf("cursor = %+v, want none", h.cursors.cursor)
	}

	for _, status := range []int{408, 429, 500} {
		h := newHarness(t, people(1))
		h.api.failures["start full"] = []error{&directoryconnectorports.APIError{Status: status}}
		if _, err := h.syncer.SyncOnce(context.Background()); err != nil {
			t.Fatalf("status %d: %v, want a retry", status, err)
		}
	}
}

//spec:covers REQ-DIRECTORYCONNECTOR-002, REQ-DIRECTORYCONNECTOR-003: LDAP を読む前に接続を報告し、LDAP への接続に失敗したら実行を始めず、位置を変えない。
func TestSyncReportsTheHeartbeatBeforeReadingLDAP(t *testing.T) {
	h := newHarness(t, people(1))
	h.dir.connectErr = errors.New("x509: certificate signed by unknown authority")
	if _, err := h.syncer.SyncOnce(context.Background()); !errors.Is(err, h.dir.connectErr) {
		t.Fatalf("error = %v", err)
	}
	if !slices.Equal(h.api.calls, []string{"heartbeat"}) || h.cursors.cursor != nil {
		t.Fatalf("calls=%v cursor=%+v", h.api.calls, h.cursors.cursor)
	}
}

//spec:covers REQ-DIRECTORYCONNECTOR-005: 常駐の間、失敗した回の後も間隔を待って次の回を始め、停止の合図で終わる。
func TestRunRepeatsAfterAFailedSyncUntilStopped(t *testing.T) {
	h := newHarness(t, people(1))
	h.api.failures["heartbeat"] = []error{&directoryconnectorports.APIError{Status: 401, Type: "invalid_token"}}
	ctx, stop := context.WithCancel(context.Background())
	waits := 0
	h.syncer.Sleep = func(_ context.Context, d time.Duration) error {
		if d != 5*time.Minute {
			t.Fatalf("wait = %s, want the interval", d)
		}
		waits++
		if waits == 2 {
			stop()
			return ctx.Err()
		}
		return nil
	}
	h.syncer.Run(ctx, 5*time.Minute)
	if want := []string{"heartbeat", "heartbeat", "start full", "batch run1-1", "complete run1 1"}; !slices.Equal(h.api.calls, want) {
		t.Fatalf("calls = %v, want %v", h.api.calls, want)
	}
	if !strings.Contains(h.log.String(), "sync failed") {
		t.Fatalf("log = %s, want the failed sync", h.log.String())
	}
}
