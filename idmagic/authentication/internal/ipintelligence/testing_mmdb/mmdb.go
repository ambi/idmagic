// Package testing_mmdb は、テストが使う小さな MMDB 形式のファイルを作る。書式は MaxMind DB の仕様
// (https://maxmind.github.io/MaxMind-DB/) のバージョン 2.0 で、24 ビットのレコードだけを使う。
package testing_mmdb

import (
	"encoding/binary"
	"fmt"
	"maps"
	"math"
	"net/netip"
	"slices"
	"testing"
)

// Build は、databaseType の IPv6 のデータベースを作る。IPv4 の範囲は ::/96 の下に置く。
// レコードの値に使える型は、map[string]any、string、uint32、float64、bool である。
func Build(t *testing.T, databaseType string, records map[string]map[string]any) []byte {
	t.Helper()
	// 節は左右の子を持つ。0 は空、正は節の番号、負は -(データの位置+1) を表す。
	nodes := [][2]int{{}}
	var data []byte
	for _, cidr := range slices.Sorted(maps.Keys(records)) {
		prefix := netip.MustParsePrefix(cidr)
		address, bits := prefix.Addr().As16(), prefix.Bits()
		if prefix.Addr().Is4() {
			v4 := prefix.Addr().As4()
			address, bits = [16]byte{}, bits+96
			copy(address[12:], v4[:])
		}
		offset := len(data)
		data = encode(t, data, records[cidr])
		node := 0
		for i := range bits {
			side := int(address[i/8]>>(7-i%8)) & 1
			if i == bits-1 {
				nodes[node][side] = -(offset + 1)
				break
			}
			if nodes[node][side] == 0 {
				nodes = append(nodes, [2]int{})
				nodes[node][side] = len(nodes) - 1
			}
			node = nodes[node][side]
		}
	}
	var out []byte
	for _, node := range nodes {
		for _, child := range node {
			value := child
			switch {
			case child == 0:
				value = len(nodes)
			case child < 0:
				value = len(nodes) + 16 - child - 1
			}
			out = append(out, byte(value>>16), byte(value>>8), byte(value)) //nolint:gosec // 24 ビットへ分ける。
		}
	}
	out = append(out, make([]byte, 16)...)
	out = append(out, data...)
	out = append(out, "\xab\xcd\xefMaxMind.com"...)
	return encode(t, out, map[string]any{
		"binary_format_major_version": uint32(2), "binary_format_minor_version": uint32(0), "build_epoch": uint32(1),
		"database_type": databaseType, "ip_version": uint32(6), "record_size": uint32(24),
		"node_count": uint32(len(nodes)), //nolint:gosec // テストの小さな木である。
	})
}

func encode(t *testing.T, out []byte, value any) []byte {
	t.Helper()
	switch value := value.(type) {
	case map[string]any:
		out = control(t, out, 7, len(value))
		for _, key := range slices.Sorted(maps.Keys(value)) {
			out = encode(t, encode(t, out, key), value[key])
		}
		return out
	case string:
		return append(control(t, out, 2, len(value)), value...)
	case float64:
		return binary.BigEndian.AppendUint64(control(t, out, 3, 8), math.Float64bits(value))
	case uint32:
		return binary.BigEndian.AppendUint32(control(t, out, 6, 4), value)
	case bool:
		size := 0
		if value {
			size = 1
		}
		return control(t, out, 14, size)
	default:
		t.Fatal(fmt.Errorf("unsupported MMDB value %T", value))
		return nil
	}
}

// control は型と大きさのバイトを書く。8 以上の型は、次のバイトに 7 を引いた値を置く。
func control(t *testing.T, out []byte, kind, size int) []byte {
	t.Helper()
	extended := kind > 7
	first := kind << 5
	if extended {
		first = 0
	}
	switch {
	case size < 29:
		out = append(out, byte(first|size)) //nolint:gosec // 型は 3 ビット、大きさは 5 ビットである。
	case size < 29+256 && !extended:
		return append(out, byte(first|29), byte(size-29)) //nolint:gosec // 上の条件で 1 バイトに収まる。
	default:
		t.Fatalf("unsupported MMDB size %d", size)
	}
	if extended {
		out = append(out, byte(kind-7)) //nolint:gosec // 型の番号は 15 以下である。
	}
	return out
}
