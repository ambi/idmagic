package db_memory

import (
	appdomain "github.com/ambi/idmagic/backend/application/domain"
	"github.com/ambi/idmagic/backend/shared/kernel"
	sharedmem "github.com/ambi/idmagic/backend/shared/storage/db_memory"
)

// CreateWithAssignments はアプリの公開前に初期割り当てを保存する。呼び出し側が Entra ID の RP を固定する。
func (r *ApplicationRepository) CreateWithAssignments(app *appdomain.Application, assignments *ApplicationAssignmentRepository, initial []*appdomain.ApplicationAssignment) {
	r.mu.Lock()
	defer r.mu.Unlock()
	assignments.mu.Lock()
	defer assignments.mu.Unlock()
	for _, assignment := range initial {
		cloned := *assignment
		assignments.assignments[assignmentKey(cloned.TenantID, cloned.ApplicationID, cloned.SubjectType, cloned.SubjectID)] = &cloned
	}
	r.applications[sharedmem.ScopedKey(app.TenantID, app.ID, kernel.DefaultTenantID)] = cloneApplication(app)
}
