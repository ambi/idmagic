package handlers_http_test

import (
	"os"
	"testing"

	pgtest "github.com/ambi/idmagic/idmagic/shared/storage/testing_postgres"
)

func TestMain(m *testing.M) { os.Exit(pgtest.Main(m)) }

// 一覧は主体の ID の辞書順で返るので、順序の分かる ID を使う。
const (
	agentA1 = "00000000-0000-4000-8000-0000000000a1"
	agentA2 = "00000000-0000-4000-8000-0000000000a2"
	agentA3 = "00000000-0000-4000-8000-0000000000a3"
)
