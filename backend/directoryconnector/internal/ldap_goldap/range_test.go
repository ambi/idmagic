package ldap_goldap_test

import (
	"context"
	"fmt"
	"slices"
	"testing"

	"github.com/go-ldap/ldap/v3"

	"github.com/ambi/idmagic/backend/directoryconnector/internal/ldap_goldap"
)

func values(from, to int) [][]byte {
	out := make([][]byte, 0, to-from)
	for i := from; i < to; i++ {
		out = append(out, fmt.Appendf(nil, "cn=m%d", i))
	}
	return out
}

// rangedDirectory は、AD と同じく 1,500 件ずつ `member;range=<始め>-<終わり>` で値を返す。
func rangedDirectory(total int, requests *[]string) func(string) ([]*ldap.EntryAttribute, error) {
	return func(request string) ([]*ldap.EntryAttribute, error) {
		*requests = append(*requests, request)
		var start int
		if _, err := fmt.Sscanf(request, "member;range=%d-*", &start); err != nil {
			return nil, err
		}
		end := min(start+1500, total)
		name := fmt.Sprintf("member;range=%d-%d", start, end-1)
		if end == total {
			name = fmt.Sprintf("member;range=%d-*", start)
		}
		return []*ldap.EntryAttribute{{Name: name, ByteValues: values(start, end)}}, nil
	}
}

//spec:covers REQ-DIRECTORYCONNECTOR-009: AD が範囲付きで返した member を、終わりが * の範囲まで読み足し、すべての値を範囲の付かない名前で返し、範囲の付かない属性はそのまま返す。
func TestCompleteRangeReadsEveryValue(t *testing.T) {
	var requests []string
	name, all, err := ldap_goldap.CompleteRange(context.Background(), "cn=g", "member;range=0-1499", values(0, 1500), rangedDirectory(3200, &requests))
	if err != nil {
		t.Fatal(err)
	}
	if name != "member" || !slices.EqualFunc(all, values(0, 3200), slices.Equal) {
		t.Fatalf("name = %s, values = %d, want member with 3200 values in order", name, len(all))
	}
	if want := []string{"member;range=1500-*", "member;range=3000-*"}; !slices.Equal(requests, want) {
		t.Fatalf("requests = %v, want %v", requests, want)
	}

	requests = nil
	name, all, err = ldap_goldap.CompleteRange(context.Background(), "cn=g", "cn", [][]byte{[]byte("Sales")}, rangedDirectory(0, &requests))
	if err != nil || name != "cn" || len(all) != 1 || len(requests) != 0 {
		t.Fatalf("plain attribute = %s %d %v, requests %v", name, len(all), err, requests)
	}
}

//spec:covers REQ-DIRECTORYCONNECTOR-009: 範囲の続きが返らない応答、範囲が進まない応答、読み取りの失敗を、同期の失敗にする。
func TestCompleteRangeRejectsAStalledRange(t *testing.T) {
	for name, read := range map[string]func(string) ([]*ldap.EntryAttribute, error){
		"no ranged values": func(string) ([]*ldap.EntryAttribute, error) {
			return []*ldap.EntryAttribute{{Name: "member", ByteValues: values(0, 1)}}, nil
		},
		"not advancing": func(string) ([]*ldap.EntryAttribute, error) {
			return []*ldap.EntryAttribute{{Name: "member;range=1500-1499", ByteValues: nil}}, nil
		},
		"read failure": func(string) ([]*ldap.EntryAttribute, error) {
			return nil, fmt.Errorf("busy")
		},
	} {
		if _, _, err := ldap_goldap.CompleteRange(context.Background(), "cn=g", "member;range=0-1499", values(0, 1500), read); err == nil {
			t.Errorf("%s: completed without an error", name)
		}
	}
}
