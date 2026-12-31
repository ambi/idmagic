package ports

import (
	"github.com/ambi/idmagic/idmagic/shared/spec"
	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"
)

// HeldEvents は、呼び出し側のトランザクションで投入したジョブのイベントを、トランザクションが終わるまで保持する。
// 一つのトランザクションに一つ使う。
type HeldEvents struct{ events []spec.DomainEvent }

// Hold は event を保持する。トランザクションに結んだ投入器の発行先として渡す。
func (h *HeldEvents) Hold(event spec.DomainEvent) { h.events = append(h.events, event) }

// Release は、トランザクションが err で終わった後に、保持したイベントを emit へ渡す。
// 巻き戻した投入のイベントは捨てる。クォータの拒否は、巻き戻しても起きた事実なので渡す。
func (h *HeldEvents) Release(err error, emit func(spec.DomainEvent)) {
	for _, event := range h.events {
		if _, refused := event.(*tenancydomain.QuotaExceeded); err == nil || refused {
			emit(event)
		}
	}
	h.events = nil
}
