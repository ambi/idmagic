package audit

import (
	"fmt"
	"os"
	"testing"

	pgtest "github.com/ambi/idmagic/idmagic/shared/storage/testing_postgres"
	rows "github.com/ambi/idmagic/idmagic/shared/storage/testing_rows"
)

var tenantA, tenantB = rows.ID("tenant-a"), rows.ID("tenant-b")

func TestMain(m *testing.M) { os.Exit(pgtest.Main(m)) }

// exportEventID は、番号の順に並ぶ監査イベントの ID を返す。
func exportEventID(number int) string {
	return fmt.Sprintf("00000000-0000-4000-8000-%012d", number)
}
