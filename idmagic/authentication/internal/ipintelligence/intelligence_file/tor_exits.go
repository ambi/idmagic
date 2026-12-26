package intelligence_file

import (
	"bytes"
	"errors"
	"fmt"
	"net/netip"
)

// parseTorExits は一行に一つの IP を読む。取得に失敗したときのエラーのページや空のファイルを一覧として
// 受け入れると、匿名の IP の信号が気付かれずに止まるので、形式の誤りとして拒否する。
func parseTorExits(content []byte) (map[netip.Addr]struct{}, error) {
	exits := map[netip.Addr]struct{}{}
	line := 0
	for text := range bytes.Lines(content) {
		line++
		text = bytes.TrimSpace(text)
		if len(text) == 0 || text[0] == '#' {
			continue
		}
		addr, err := netip.ParseAddr(string(text))
		if err != nil {
			return nil, fmt.Errorf("line %d is not an IP address", line)
		}
		exits[addr.Unmap()] = struct{}{}
	}
	if len(exits) == 0 {
		return nil, errors.New("the list has no IP address")
	}
	return exits, nil
}
