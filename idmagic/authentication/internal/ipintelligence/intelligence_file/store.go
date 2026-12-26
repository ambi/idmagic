// Package intelligence_file は、MMDB 形式のデータベースと Tor の出口の一覧のファイルから IP の情報を引く。
package intelligence_file

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"net/netip"
	"os"
	"slices"
	"strings"
	"sync/atomic"
	"time"

	authdomain "github.com/ambi/idmagic/idmagic/authentication/domain"
	ipintelligenceports "github.com/ambi/idmagic/idmagic/authentication/internal/ipintelligence/ports"
	"github.com/ambi/idmagic/idmagic/shared/logging"
)

// Store は、読み込んだファイルの一組を持ち、変わったファイルを読み直す。
type Store struct {
	files atomic.Pointer[files]
}

var _ ipintelligenceports.Intelligence = (*Store)(nil)

// files は、一回の検索が見る一組のデータである。作った後は変えない。
type files struct {
	databases []loaded[*database]
	// torExits は、一覧を設定しなければ path が空である。
	torExits loaded[map[netip.Addr]struct{}]
}

// loaded は、読み込んだファイルと、変化を見分けるための読み込んだ時点の属性である。
type loaded[T any] struct {
	path    string
	modTime time.Time
	size    int64
	value   T
}

// Open はすべてのファイルを読み込む。一つでも読めなければ、失敗したすべてのファイルをエラーで示す。
func Open(databasePaths []string, torExitListPath string) (*Store, error) {
	next := &files{databases: make([]loaded[*database], len(databasePaths))}
	var failures []error
	for i, path := range databasePaths {
		var err error
		next.databases[i], _, err = refresh(loaded[*database]{path: path}, parseDatabase)
		failures = append(failures, err)
	}
	if torExitListPath != "" {
		var err error
		next.torExits, _, err = refresh(loaded[map[netip.Addr]struct{}]{path: torExitListPath}, parseTorExits)
		failures = append(failures, err)
	}
	if err := errors.Join(failures...); err != nil {
		return nil, err
	}
	store := &Store{}
	store.files.Store(next)
	return store, nil
}

// refresh は、current を読み込んだ後にファイルが変わっていれば読み直す。失敗したら current を返す。
func refresh[T any](current loaded[T], parse func([]byte) (T, error)) (loaded[T], bool, error) {
	info, err := os.Stat(current.path)
	if err != nil {
		return current, false, err
	}
	if info.ModTime().Equal(current.modTime) && info.Size() == current.size {
		return current, false, nil
	}
	if !info.Mode().IsRegular() {
		return current, false, &fs.PathError{Op: "read", Path: current.path, Err: errors.New("not a regular file")}
	}
	// mmap で開くと、運用者がファイルを上書きして縮めたときの参照が SIGBUS でプロセスを落とす。
	content, err := os.ReadFile(current.path)
	if err != nil {
		return current, false, err
	}
	value, err := parse(content)
	if err != nil {
		return current, false, fmt.Errorf("%s: %w", current.path, err)
	}
	return loaded[T]{path: current.path, modTime: info.ModTime(), size: info.Size(), value: value}, true, nil
}

// Reload は変わったファイルを読み直す。失敗したファイルは直前のデータを使い続け、次の呼び出しで
// 再び読み直す。
func (s *Store) Reload(ctx context.Context) {
	current := s.files.Load()
	next := &files{databases: slices.Clone(current.databases), torExits: current.torExits}
	reloaded := []string{}
	note := func(path string, changed bool, err error) {
		if err != nil {
			logging.Error(ctx, "IP intelligence reload failed; keeping the previous data", "path", path, "error", err)
		} else if changed {
			reloaded = append(reloaded, path)
		}
	}
	for i := range next.databases {
		var changed bool
		var err error
		next.databases[i], changed, err = refresh(next.databases[i], parseDatabase)
		note(next.databases[i].path, changed, err)
	}
	if next.torExits.path != "" {
		var changed bool
		var err error
		next.torExits, changed, err = refresh(next.torExits, parseTorExits)
		note(next.torExits.path, changed, err)
	}
	if len(reloaded) > 0 {
		s.files.Store(next)
		logging.Info(ctx, "IP intelligence reloaded", "paths", reloaded)
	}
}

// Watch は、ctx が終わるまで interval ごとに Reload する。
func (s *Store) Watch(ctx context.Context, interval time.Duration) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			s.Reload(ctx)
		}
	}
}

func (s *Store) Lookup(ctx context.Context, ip string) authdomain.IPIntelligence {
	addr, err := netip.ParseAddr(strings.TrimSpace(ip))
	if err != nil {
		return authdomain.IPIntelligence{}
	}
	addr = addr.Unmap().WithZone("")
	current := s.files.Load()
	var out authdomain.IPIntelligence
	for _, file := range current.databases {
		found, err := file.value.lookup(addr)
		if err != nil {
			logging.Error(ctx, "IP intelligence lookup failed", "path", file.path, "error", err)
			continue
		}
		out.CountryCode = cmp.Or(out.CountryCode, found.CountryCode)
		out.ASN = cmp.Or(out.ASN, found.ASN)
		out.Location = cmp.Or(out.Location, found.Location)
		out.Anonymous = out.Anonymous || found.Anonymous
	}
	if _, exit := current.torExits.value[addr]; exit {
		out.Anonymous = true
	}
	return out
}

func (s *Store) Sources() []ipintelligenceports.Source {
	sources := []ipintelligenceports.Source{}
	for _, file := range s.files.Load().databases {
		if source, known := file.value.source(); known && !slices.Contains(sources, source) {
			sources = append(sources, source)
		}
	}
	slices.SortFunc(sources, func(a, b ipintelligenceports.Source) int { return cmp.Compare(a.Name, b.Name) })
	return sources
}
