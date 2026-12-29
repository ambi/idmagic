package handlers_http_test

import (
	"os"
	"testing"

	pgtest "github.com/ambi/idmagic/idmagic/shared/storage/testing_postgres"
	rows "github.com/ambi/idmagic/idmagic/shared/storage/testing_rows"
)

// acmeID は、rows.Isolated が置くテナントの ID である。
var acmeID = rows.ID("acme")

func TestMain(m *testing.M) { os.Exit(pgtest.Main(m)) }
