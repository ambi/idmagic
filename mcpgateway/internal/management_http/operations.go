package management_http

import (
	"net/http"
	"reflect"
	"slices"
	"strconv"
	"time"

	"github.com/ambi/idmagic/mcpgateway/internal/upstreamoauth/selfhost"
)

// operation は管理 API の一つの操作である。契約 (spec/mcpgateway) と照合できるよう、経路、本文の型、
// 返し得る状態コードを値で持つ。
type operation struct {
	method, path string
	// request と response は JSON の本文の型で、本文がなければ nil である。
	request, response reflect.Type
	success           int
	// failures は、処理の結果として返し得る失敗である。要求の検査で返す失敗は statuses が足す。
	failures []int
	maxBytes int64
	// limited は、外へ接続するので、回数を管理者ごとに制限する操作である。
	limited bool
	serve   func(h handler, c call)
}

// call は一つの要求と、そのセッションである。
type call struct {
	*http.Request
	w         http.ResponseWriter
	session   selfhost.Session
	operation operation
}

// none は本文を持たない要求か応答である。
type none struct{}

func define[Req, Res any](method, path string, success int, handle func(handler, call, Req) (Res, error), failures ...int) operation {
	o := operation{method: method, path: path, success: success, failures: failures, maxBytes: maxRequestBytes, request: bodyType[Req](), response: bodyType[Res]()}
	o.serve = func(h handler, c call) {
		var in Req
		if c.operation.request != nil && !decode(c.w, c.Request, c.operation.maxBytes, &in) {
			return
		}
		out, err := handle(h, c, in)
		switch {
		case err != nil:
			h.fail(c, err)
		case c.operation.response == nil:
			c.w.WriteHeader(success)
		default:
			writeJSON(c.w, success, out)
		}
	}
	return o
}

func bodyType[T any]() reflect.Type {
	if t := reflect.TypeFor[T](); t != reflect.TypeFor[none]() {
		return t
	}
	return nil
}

func (o operation) withMaxBytes(limit int64) operation {
	o.maxBytes = limit
	return o
}

func (o operation) withLookupLimit() operation {
	o.limited = true
	return o
}

func (o operation) changes() bool { return o.method != http.MethodGet }

// statuses は操作が返し得るすべての状態コードである。
func (o operation) statuses() []int {
	all := append([]int{o.success, http.StatusUnauthorized}, o.failures...)
	if o.changes() {
		all = append(all, http.StatusForbidden)
	}
	if o.request != nil {
		all = append(all, http.StatusBadRequest, http.StatusRequestEntityTooLarge)
	}
	if o.limited {
		all = append(all, http.StatusTooManyRequests)
	}
	slices.Sort(all)
	return slices.Compact(all)
}

func operations() []operation {
	const (
		missing     = http.StatusNotFound
		conflict    = http.StatusConflict
		unavailable = http.StatusServiceUnavailable
	)
	return []operation{
		define(http.MethodGet, "session", http.StatusOK, handler.session),
		define(http.MethodPost, "logout", http.StatusNoContent, handler.logout),
		define(http.MethodGet, "settings", http.StatusOK, handler.settings, unavailable),
		define(http.MethodPut, "settings", http.StatusOK, handler.saveSettings, conflict, unavailable).withMaxBytes(maxSettingsBytes),
		define(http.MethodGet, "connectors", http.StatusOK, handler.connectors, unavailable),
		define(http.MethodPost, "connectors", http.StatusCreated, handler.createConnector, conflict, unavailable),
		define(http.MethodPost, "connectors/discovered", http.StatusCreated, handler.createDiscoveredConnector, conflict, unavailable),
		define(http.MethodPut, "connectors/{id}", http.StatusOK, handler.updateConnector, missing, conflict, unavailable),
		define(http.MethodDelete, "connectors/{id}", http.StatusNoContent, handler.deleteConnector, missing, conflict, unavailable),
		define(http.MethodPost, "discoveries", http.StatusOK, handler.discover, unavailable).withLookupLimit(),
		define(http.MethodPost, "tool-listings", http.StatusOK, handler.listTools, unavailable).withLookupLimit(),
		define(http.MethodGet, "connections", http.StatusOK, handler.connections, unavailable),
		define(http.MethodDelete, "connections/{user}", http.StatusNoContent, handler.deleteConnections, missing, unavailable),
	}
}

// endpoint は経路のテナントのセッションを求め、変更の要求には Origin と CSRF の値も求める (REQ-MCPGATEWAY-029)。
func (h handler) endpoint(o operation) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		session, err := h.Login.Session(r)
		if err != nil {
			writeError(w, http.StatusUnauthorized, "login_required", "log in to the gateway administration")
			return
		}
		if o.changes() && (r.Header.Get("Origin") != h.PublicURL || !session.AcceptsCSRF(r.Header.Get("X-Csrf-Token"))) {
			writeError(w, http.StatusForbidden, "forbidden", "the request did not come from the administration screen")
			return
		}
		if o.limited {
			if retryAfter, allowed := h.lookups.Allow(session.Subject, time.Now()); !allowed {
				w.Header().Set("Retry-After", strconv.Itoa(retryAfter))
				writeError(w, http.StatusTooManyRequests, "too_many_requests", "wait a minute before you try again")
				return
			}
		}
		o.serve(h, call{Request: r, w: w, session: session, operation: o})
	}
}
