package usecases_test

// 信頼設定と関連付けのライフサイクルを状態遷移表から予測し、管理操作とトークンの交換の結果と比べる。

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/ambi/idmagic/idmagic/shared/spec"
	rows "github.com/ambi/idmagic/idmagic/shared/storage/testing_rows"
	"github.com/ambi/idmagic/idmagic/shared/testing_statematrix"
	workloaddomain "github.com/ambi/idmagic/idmagic/workloadidentity/domain"
	workloadusecases "github.com/ambi/idmagic/idmagic/workloadidentity/internal/usecases"
)

// lifecycleDeletedState は、行が残らない終端の状態の表での名前である。
const lifecycleDeletedState = "deleted"

//spec:covers REQ-WORKLOADIDENTITY-008: WorkloadTrustBundleLifecycle の表のすべてのセルと乱数の操作列で、管理操作と交換の結果、状態、イベントが表の予測と一致すること。
func TestWorkloadTrustBundleLifecycleFollowsTheStateMatrix(t *testing.T) {
	testing_statematrix.Model{
		Source: "../../testdata/WorkloadTrustBundleLifecycle.statemachine.json", Seed: 11203,
		New: func(t *testing.T) testing_statematrix.Subject {
			t.Helper()
			return &trustBundleSubject{newWorkloadLifecycle(t)}
		},
	}.Check(t)
}

//spec:covers REQ-WORKLOADIDENTITY-013: AgentWorkloadBindingLifecycle の表のすべてのセルと乱数の操作列で、管理操作と交換の結果、状態、イベントが表の予測と一致すること。
func TestAgentWorkloadBindingLifecycleFollowsTheStateMatrix(t *testing.T) {
	testing_statematrix.Model{
		Source: "../../testdata/AgentWorkloadBindingLifecycle.statemachine.json", Seed: 11204,
		New: func(t *testing.T) testing_statematrix.Subject {
			t.Helper()
			return &bindingSubject{workloadLifecycle: newWorkloadLifecycle(t)}
		},
	}.Check(t)
}

// workloadLifecycle は、一つの信頼設定、それを使う対象の関連付け、既定で無効なもう一つの関連付けを持つ。
type workloadLifecycle struct {
	*fixture
	admin    workloadusecases.AdminAgentWorkloadBindingDeps
	bundleID string
	target   string
	other    string
	events   []string
}

func newWorkloadLifecycle(t *testing.T) *workloadLifecycle {
	t.Helper()
	s := &workloadLifecycle{fixture: newFixture(t)}
	s.admin = workloadusecases.AdminAgentWorkloadBindingDeps{
		TrustBundleRepo: s.deps.TrustBundleRepo, BindingRepo: s.deps.BindingRepo, AgentRepo: s.deps.AgentRepo,
		Emit: func(event spec.DomainEvent) { s.events = append(s.events, event.EventType()) },
	}
	s.bundleID = s.registerBundle(t, testTenant, nil).ID
	s.registerAgent(t, rows.ID("agent_1"), true)
	s.registerBinding(t, s.bundleID, "spiffe://example.org/ns/*/sa/worker-1", rows.ID("agent_1"))
	s.registerBinding(t, s.bundleID, testSubject, rows.ID("agent_1"))
	bindings, err := s.deps.BindingRepo.ListByTrustBundle(t.Context(), testTenant, s.bundleID)
	if err != nil || len(bindings) != 2 {
		t.Fatalf("bindings = %v, err = %v", bindings, err)
	}
	for _, binding := range bindings {
		if binding.SubjectPattern == testSubject {
			s.other = binding.ID
		} else {
			s.target = binding.ID
		}
	}
	s.enableOther(t, false)
	return s
}

func (s *workloadLifecycle) enableOther(t *testing.T, enabled bool) {
	t.Helper()
	change := workloadusecases.DisableAgentWorkloadBinding
	if enabled {
		change = workloadusecases.EnableAgentWorkloadBinding
	}
	if _, err := change(withTenant(testTenant), s.admin, s.other, s.now); err != nil {
		t.Fatal(err)
	}
}

// exchange はトークンの交換を一度試す。拒否では、表の条件が示す理由を記録したことも確かめる。
// 要求元への応答は、どの理由でも OAuth2 が invalid_grant にする。
func (s *workloadLifecycle) exchange(t *testing.T, condition string) string {
	t.Helper()
	s.rejects = nil
	_, err := workloadusecases.VerifyWorkloadAttestation(t.Context(), s.deps, testTenant, workloadusecases.VerifyWorkloadAttestationInput{
		ClientID: "agent_1-client", SubjectToken: signSVID(t, s.key, s.kid, testIssuer, s.now, s.now.Add(10*time.Minute)),
	}, s.now)
	if err == nil {
		return ""
	}
	if len(s.rejects) != 1 || !strings.Contains(condition, "理由 `"+s.rejects[0].Reason+"`") {
		t.Fatalf("拒否の理由 = %+v（%v）、表の条件は %q", s.rejects, err, condition)
	}
	return "invalid_grant"
}

func workloadRefusal(t *testing.T, err error) string {
	t.Helper()
	switch {
	case err == nil:
		return ""
	case errors.Is(err, workloadusecases.ErrTrustBundleNotFound):
		return "404 workload_trust_bundle_not_found"
	case errors.Is(err, workloadusecases.ErrBindingNotFound):
		return "404 agent_workload_binding_not_found"
	}
	t.Fatal(err)
	return ""
}

type trustBundleSubject struct{ *workloadLifecycle }

func (s *trustBundleSubject) Seed(t *testing.T, state string) {
	t.Helper()
	var err error
	switch state {
	case string(workloaddomain.WorkloadTrustBundleStatusEnabled):
	case string(workloaddomain.WorkloadTrustBundleStatusDisabled):
		_, err = workloadusecases.DisableWorkloadTrustBundle(withTenant(testTenant), s.admin.AdminWorkloadIdentityDeps, s.bundleID, s.now)
	case lifecycleDeletedState:
		err = workloadusecases.DeleteWorkloadTrustBundle(withTenant(testTenant), s.admin.AdminWorkloadIdentityDeps, s.bundleID, s.now)
	default:
		t.Fatalf("表の状態 %q を置く方法をテストが知らない", state)
	}
	if err != nil {
		t.Fatal(err)
	}
}

func (s *trustBundleSubject) Apply(t *testing.T, cell testing_statematrix.Cell) testing_statematrix.Observation {
	t.Helper()
	ctx, deps := withTenant(testTenant), s.admin.AdminWorkloadIdentityDeps
	s.events = nil
	refusal := ""
	var err error
	switch cell.Operation {
	case "無効化":
		_, err = workloadusecases.DisableWorkloadTrustBundle(ctx, deps, s.bundleID, s.now)
	case "再有効化":
		_, err = workloadusecases.EnableWorkloadTrustBundle(ctx, deps, s.bundleID, s.now)
	case "削除":
		err = workloadusecases.DeleteWorkloadTrustBundle(ctx, deps, s.bundleID, s.now)
	case "トークンの交換":
		refusal = s.exchange(t, cell.Outcome.Condition)
	default:
		t.Fatalf("表の操作 %q を起こす方法をテストが知らない", cell.Operation)
	}
	if err != nil {
		refusal = workloadRefusal(t, err)
	}
	bundle, err := s.deps.TrustBundleRepo.FindByID(ctx, testTenant, s.bundleID)
	if err != nil {
		t.Fatal(err)
	}
	state := lifecycleDeletedState
	if bundle != nil {
		state = string(bundle.Status)
	}
	return testing_statematrix.Observation{State: state, Refusal: refusal, Events: s.events}
}

type bindingSubject struct {
	*workloadLifecycle
	updates int
}

func (s *bindingSubject) Seed(t *testing.T, state string) {
	t.Helper()
	var err error
	switch state {
	case string(workloaddomain.AgentWorkloadBindingStatusEnabled):
	case string(workloaddomain.AgentWorkloadBindingStatusDisabled):
		_, err = workloadusecases.DisableAgentWorkloadBinding(withTenant(testTenant), s.admin, s.target, s.now)
	case lifecycleDeletedState:
		err = workloadusecases.DeleteAgentWorkloadBinding(withTenant(testTenant), s.admin, s.target, s.now)
	default:
		t.Fatalf("表の状態 %q を置く方法をテストが知らない", state)
	}
	if err != nil {
		t.Fatal(err)
	}
}

func (s *bindingSubject) Apply(t *testing.T, cell testing_statematrix.Cell) testing_statematrix.Observation {
	t.Helper()
	ctx, condition := withTenant(testTenant), cell.Outcome.Condition
	specified := true
	switch condition {
	case "", "項目を指定", "ほかの有効な関連付けに一致しない", "理由 `no_binding_match`、ほかの有効な関連付けに一致しない":
		s.enableOther(t, false)
	case "項目を省略":
		specified = false
	case "ほかの有効な関連付けの一つだけに一致する", "理由 `ambiguous_match`、ほかの有効な関連付けにも一致する":
		s.enableOther(t, true)
	default:
		t.Fatalf("表の条件 %q を作る方法をテストが知らない", condition)
	}
	s.events = nil
	refusal := ""
	var err error
	switch cell.Operation {
	case "更新":
		in := workloadusecases.UpdateAgentWorkloadBindingInput{}
		if specified {
			// どちらのパターンも交換に使う主体に一致する。
			pattern := []string{"spiffe://example.org/ns/prod/sa/*", "spiffe://example.org/ns/*/sa/worker-1"}[s.updates%2]
			in.SubjectPattern = &pattern
			s.updates++
		}
		_, err = workloadusecases.UpdateAgentWorkloadBinding(ctx, s.admin, s.target, in, s.now)
	case "無効化":
		_, err = workloadusecases.DisableAgentWorkloadBinding(ctx, s.admin, s.target, s.now)
	case "再有効化":
		_, err = workloadusecases.EnableAgentWorkloadBinding(ctx, s.admin, s.target, s.now)
	case "削除":
		err = workloadusecases.DeleteAgentWorkloadBinding(ctx, s.admin, s.target, s.now)
	case "トークンの交換":
		refusal = s.exchange(t, condition)
	default:
		t.Fatalf("表の操作 %q を起こす方法をテストが知らない", cell.Operation)
	}
	if err != nil {
		refusal = workloadRefusal(t, err)
	}
	binding, err := s.deps.BindingRepo.FindByID(ctx, testTenant, s.target)
	if err != nil {
		t.Fatal(err)
	}
	state := lifecycleDeletedState
	if binding != nil {
		state = string(binding.Status)
	}
	return testing_statematrix.Observation{State: state, Refusal: refusal, Events: s.events}
}
